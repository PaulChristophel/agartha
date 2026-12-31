"""

.. versionadded:: 3006

Minion data cache plugin for postgres database.

:codeauthor: Paul Christophel <https://github.com/PaulChristophel>

It is up to the system administrator to set up and configure the postgres
infrastructure. All is needed for this plugin is a working postgres server.

The module requires that the (user defined) `salt_cache` database and table exist.
The keys are indexed using the `bank` and `psql_key` columns.

To enable this cache plugin, the master will need the python client for
postgres installed. This can be easily installed with pip:

.. code-block:: bash

    pip install psycopg2

psycopg 3 (``pip install psycopg``) works too.

Optionally, depending on the postgres agent configuration, the following values
could be set in the master config. These are the defaults:

.. code-block:: yaml

    cache.pgjsonb.host: 127.0.0.1
    cache.pgjsonb.port: 5432
    cache.pgjsonb.user: None
    cache.pgjsonb.password: None
    cache.pgjsonb.dbname: salt_cache
    cache.pgjsonb.table_name: salt_cache

Without ``cache.pgjsonb.host``, but with ``pg_pool.host``, the module uses the connection pool of
the ``pg_pool`` utility module, if the master has it.

To use the pgjsonb module as a minion data cache backend, set the master ``cache`` config
value to ``pgjsonb``:

.. code-block:: yaml

    cache: pgjsonb

To use the plugin with the default table_name, use the following table structure:

.. code-block:: sql

    --
    -- Table structure for table 'salt_cache'
    --
    CREATE TABLE salt_cache (
        bank varchar(255) NOT NULL,
        psql_key varchar(255) NOT NULL,
        data jsonb,
        id uuid DEFAULT gen_random_uuid(),
        alter_time timestamp with time zone default now(),
        PRIMARY KEY(bank, psql_key)
    );
    CREATE INDEX idx_salt_cache_bank ON salt_cache(bank);
    CREATE INDEX idx_salt_cache_psql_key ON salt_cache(psql_key);
    CREATE INDEX idx_salt_cache_data ON salt_cache USING gin(data) WITH (fastupdate=on);

    CREATE FUNCTION alter_time() RETURNS trigger
        LANGUAGE plpgsql
        AS $$
    BEGIN
    NEW.alter_time := current_timestamp;
    RETURN NEW;
    END;
    $$;

    CREATE TRIGGER trigger_alter_time
    BEFORE UPDATE ON salt_cache
    FOR EACH ROW
    WHEN (OLD.data IS DISTINCT FROM NEW.data)
    EXECUTE PROCEDURE alter_time();
"""

import copy
import importlib
import logging
import uuid
from contextlib import closing, contextmanager
from typing import Any, Union, Tuple, Dict, Generator, Optional

import salt.exceptions
import salt.utils.json

# Pylint takes the tuples of exceptions below for something else.
# pylint: disable=catching-non-exception,bad-exception-cause,no-member

# psycopg2 or psycopg 3, whichever the master has.
DRIVERS = []
for _name in ("psycopg2", "psycopg"):
    try:
        DRIVERS.append(importlib.import_module(_name))
    except ImportError:
        pass

try:
    import pg_pool
except ImportError:
    pg_pool = None

# The pool uses psycopg 3, even if the module itself would use psycopg2.
ERRORS = tuple(driver.Error for driver in DRIVERS)
OPERATIONAL_ERRORS = tuple(driver.OperationalError for driver in DRIVERS)

_DEFAULT_DATABASE_NAME = "salt_cache"
_DEFAULT_TABLE_NAME = "salt_cache"


# Module properties

__virtualname__ = "pgjsonb"
__func_alias__ = {"list_": "list", "id_": "id"}

log = logging.getLogger(__name__)


def __virtual__() -> Union[str, Tuple[bool, str]]:
    """
    Confirm that a python postgres client is installed.
    """
    return (
        "pgjsonb" if DRIVERS else (False, "Neither psycopg2 nor psycopg is installed.")
    )


def _get_options() -> Dict[str, Union[int, str]]:
    """
    Get the pgjsonb options from salt.
    """
    opts = copy.deepcopy(__opts__)  # type: ignore
    return {
        "host": opts.pop("cache.pgjsonb.host", "127.0.0.1"),
        "user": opts.pop("cache.pgjsonb.user", None),
        "password": opts.pop(
            "cache.pgjsonb.password", opts.pop("cache.pgjsonb.passwd", None)
        ),
        "dbname": opts.pop(
            "cache.pgjsonb.dbname",
            opts.pop("cache.pgjsonb.database", _DEFAULT_DATABASE_NAME),
        ),
        "table": opts.pop("cache.pgjsonb.table_name", _DEFAULT_TABLE_NAME),
        "port": int(opts.pop("cache.pgjsonb.port", 5432)),
    }


def _uses_pool() -> bool:
    """
    Tell whether to use the connection pool of the pg_pool utility module.
    """
    return (
        pg_pool is not None
        and "pg_pool.host" in __opts__  # type: ignore
        and "cache.pgjsonb.host" not in __opts__  # type: ignore
    )


@contextmanager
def _get_serv(
    commit: bool = False,
) -> Generator[Tuple[Any, Union[int, str]], Any, Any]:
    """
    Return a psql cursor.
    """
    _options = _get_options()
    if _uses_pool():
        try:
            name = pg_pool.init_pool_from_master(application_name="salt-cache-pgjsonb")
            # The pool commits each statement by itself.
            with pg_pool.get_cursor(pool_name=name) as cursor:
                yield cursor, _options["table"]
        except ERRORS as exc:
            if isinstance(exc, OPERATIONAL_ERRORS) and not exc.sqlstate:
                raise salt.exceptions.SaltMasterError(
                    f"pgjsonb cache could not connect to database: {exc}"
                ) from exc
            raise
        return

    try:
        conn = DRIVERS[0].connect(
            host=_options.get("host"),
            user=_options.get("user"),
            password=_options.get("password"),
            dbname=_options.get("dbname"),
            port=_options.get("port"),
        )
    except OPERATIONAL_ERRORS as exc:
        raise salt.exceptions.SaltMasterError(
            f"pgjsonb cache could not connect to database: {exc}"
        ) from exc

    # Closing the connection without a commit undoes the changes.
    with closing(conn):
        with conn.cursor() as cursor:
            try:
                yield cursor, _options["table"]
            except ERRORS as err:
                log.error(err.args)
                raise
        if commit:
            conn.commit()


# The agartha ext_pillar hands credentials for playbook runs to minions. Salt keeps the pillar of
# each minion in this cache, which Agartha shows, so they stay out of it.
CREDENTIALS = "agartha_credentials"


def _without_credentials(bank: str, key: str, data: Any) -> Any:
    """Returns a copy of cached pillar without the credentials, or the data as it is."""
    if not isinstance(data, dict):
        return data
    if bank == "pillar":
        # Salt 3008 and later: the pillar of a minion, by "<minion>" or "<minion>:<pillarenv>".
        if CREDENTIALS not in data:
            return data
        return {k: v for k, v in data.items() if k != CREDENTIALS}
    if bank.startswith("minions/") and key == "data":
        # Earlier Salt: the grains and pillar of a minion.
        pillar = data.get("pillar")
        if not isinstance(pillar, dict) or CREDENTIALS not in pillar:
            return data
        return {**data, "pillar": {k: v for k, v in pillar.items() if k != CREDENTIALS}}
    return data


def store(bank: str, key: str, data: Any) -> None:
    """
    Store a key value.
    """
    data = _without_credentials(bank, key, data)
    with _get_serv(commit=True) as cursor:
        cur, table = cursor
        query = f"""INSERT INTO {table} (bank, psql_key, data)
                    VALUES (%s, %s, %s)
                    ON CONFLICT (bank, psql_key) DO UPDATE
                      SET data = EXCLUDED.data"""
        log.debug(query)
        try:
            cur.execute(query, (bank, key, salt.utils.json.dumps(data)))
            log.debug(query)
        except (TypeError, *ERRORS) as err:
            # https://github.com/saltstack/salt/issues/22171
            log.error(err)
            log.error("table: %s", table)
            log.error("bank: %s", bank)
            log.error("psql_key: %s", key)
            log.error("data: %s", data)


def fetch(bank: str, key: str) -> Any:
    """
    Fetch a key value.
    """
    with _get_serv(commit=True) as cursor:
        cur, table = cursor
        query = f"""SELECT data FROM {table}
                    WHERE bank = %s AND psql_key = %s"""
        log.debug(query)
        cur.execute(query, (bank, key))
        data = cur.fetchall()
        log.debug(data)
        if data is None:
            return None
        try:
            return_data = data[0][0]
            log.debug(return_data)
            return return_data
        except IndexError as err:
            log.error(err)
            log.error("table: %s", table)
            log.error("bank: %s", bank)
            log.error("psql_key: %s", key)
            log.error("data: %s", data)
        return None


def flush(bank: str, key: Union[str, None] = None) -> bool:
    """
    Remove a key from the cache bank with all the key content.
    """
    with _get_serv(commit=True) as cursor:
        cur, table = cursor
        query = f"DELETE FROM {table} WHERE bank = %s"
        params = [bank]
        if key:
            query += " AND psql_key = %s"
            params.append(key)
        log.debug("%s: %s", __name__, query)
        try:
            cur.execute(query, tuple(params))
            return True
        except ERRORS as err:
            log.error(err)
            log.error("table: %s", table)
            log.error("bank: %s", bank)
            log.error("psql_key: %s", key)
        return False


def list_(bank: str) -> Tuple[str, ...]:
    """
    Return an iterable object containing all entries stored in the specified
    bank.
    """
    with _get_serv(commit=True) as cursor:
        cur, table = cursor
        query = f"SELECT psql_key FROM {table} WHERE bank = %s"
        log.debug(query)
        cur.execute(query, (bank,))
        data = cur.fetchall()
        return tuple(_[0] for _ in data if len(_) == 1) if data else ()


def contains(bank: str, key: str) -> bool:
    """
    Checks if the specified bank contains the specified key.
    """
    with _get_serv(commit=True) as cursor:
        cur, table = cursor
        query = (
            f"SELECT EXISTS(SELECT 1 FROM {table} WHERE bank = %s AND psql_key = %s)"
        )
        log.debug(query)
        cur.execute(query, (bank, key))
        return cur.fetchone()[0]


def updated(bank: str, key: str) -> int:
    """
    Return the integer Unix epoch update timestamp of the specified bank and
    key.
    """
    with _get_serv(commit=True) as cursor:
        cur, table = cursor
        query = f"""SELECT extract(epoch FROM alter_time)::int FROM {table}
                    WHERE bank = %s AND psql_key = %s"""
        log.debug(query)
        cur.execute(query, (bank, key))
        data = cur.fetchall()
        log.debug(data)
        if data is None:
            return 0
        try:
            return_data = data[0][0]
            log.debug(return_data)
            return return_data
        except IndexError as err:
            log.error(err)
            log.error("table: %s", table)
            log.error("bank: %s", bank)
            log.error("psql_key: %s", key)
            log.error("data: %s", data)
        return 0


def id_(bank: str, key: str) -> Optional[uuid.UUID]:
    """
    Return the uuid of the specified bank and key.
    """
    with _get_serv(commit=True) as cursor:
        cur, table = cursor
        query = f"SELECT id FROM {table} WHERE bank = %s AND psql_key = %s"
        log.debug(query)
        cur.execute(query, (bank, key))
        data = cur.fetchall()
        log.debug(data)
        if data is None:
            return uuid.UUID("00000000-0000-0000-0000-000000000000")
        try:
            return_data = data[0][0]
            log.debug(return_data)
            # psycopg 3 returns a UUID, and psycopg2 its text.
            return uuid.UUID(str(return_data))
        except IndexError as err:
            log.error(err)
            log.error("table: %s", table)
            log.error("bank: %s", bank)
            log.error("psql_key: %s", key)
            log.error("data: %s", data)
        return uuid.UUID("00000000-0000-0000-0000-000000000000")
