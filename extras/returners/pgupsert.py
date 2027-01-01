"""
Return data to a postgresql server

.. note::
    There are three PostgreSQL returners.  Any can function as an external
    :ref:`master job cache <external-job-cache>`. but each has different
    features.  SaltStack recommends
    :mod:`returners.pgjsonb <salt.returners.pgjsonb>` if you are working with
    a version of PostgreSQL that has the appropriate native binary JSON types.
    Otherwise, review
    :mod:`returners.postgres <salt.returners.postgres>` and
    :mod:`returners.postgres_local_cache <salt.returners.postgres_local_cache>`
    to see which module best suits your particular needs.

:maintainer:    Paul Christophel <https://github.com/PaulChristophel>
:maturity:      New
:depends:       psycopg2 or psycopg
:platform:      all

To enable this returner the minion will need psycopg2 or psycopg installed and
the following values configured in the minion or master config:

.. code-block:: yaml

    returner.pgupsert.host: 'salt'
    returner.pgupsert.user: 'salt'
    returner.pgupsert.passwd: 'salt'
    returner.pgupsert.db: 'salt'
    returner.pgupsert.port: 5432

Alternative configuration values can be used by prefacing the configuration.
Any values not found in the alternative configuration will be pulled from
the default location:

.. code-block:: yaml

    alternative.returner.pgupsert.host: 'salt'
    alternative.returner.pgupsert.user: 'salt'
    alternative.returner.pgupsert.passwd: 'salt'
    alternative.returner.pgupsert.db: 'salt'
    alternative.returner.pgupsert.port: 5432

Running the following commands as the postgres user should create the database
correctly:

.. code-block:: sql

    psql << EOF
    CREATE ROLE salt WITH PASSWORD 'salt';
    CREATE DATABASE salt WITH OWNER salt;
    EOF

    psql -h localhost -U salt << EOF
    --
    -- Table structure for table 'jids'
    --

    DROP TABLE IF EXISTS jids;
    CREATE TABLE jids (
      jid   varchar(20) PRIMARY KEY,
      load  text NOT NULL,
      alter_time timestamp with time zone NOT NULL DEFAULT now(),
    );

    --
    -- Table structure for table 'salt_returns'
    --

    DROP TABLE IF EXISTS salt_returns;
    CREATE TABLE salt_returns (
      fun       varchar(50) NOT NULL,
      jid       varchar(255) NOT NULL,
      return    text NOT NULL,
      full_ret  text,
      id        varchar(255) NOT NULL,
      success   varchar(10) NOT NULL,
      alter_time   TIMESTAMP WITH TIME ZONE DEFAULT now()
      CONSTRAINT salt_returns_pkey PRIMARY KEY (jid, id)
    );

    CREATE INDEX idx_salt_returns_id ON salt_returns (id);
    CREATE INDEX idx_salt_returns_jid ON salt_returns (jid);
    CREATE INDEX idx_salt_returns_fun ON salt_returns (fun);
    CREATE INDEX idx_salt_returns_updated ON salt_returns (alter_time);

    --
    -- Table structure for table `salt_events`
    --

    DROP TABLE IF EXISTS salt_events;
    DROP SEQUENCE IF EXISTS seq_salt_events_id;
    CREATE SEQUENCE seq_salt_events_id;
    CREATE TABLE salt_events (
        id BIGINT NOT NULL UNIQUE DEFAULT nextval('seq_salt_events_id'),
        tag varchar(255) NOT NULL,
        data text NOT NULL,
        alter_time TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
        master_id varchar(255) NOT NULL
    );

    CREATE INDEX idx_salt_events_tag on salt_events (tag);

    EOF

Required python modules: psycopg2 or psycopg

On a master with ``pg_pool.host``, but without ``returner.pgupsert.host``, the returner uses the
connection pool of the ``pg_pool`` utility module, if the master has it.

To use the pgupsert returner, append '--return pgupsert' to the salt command.

.. code-block:: bash

    salt '*' test.ping --return pgupsert

To use the alternative configuration, append '--return_config alternative' to the salt command.

.. versionadded:: 2015.5.0

.. code-block:: bash

    salt '*' test.ping --return pgupsert --return_config alternative

To override individual configuration items, append --return_kwargs '{"key:": "value"}' to the salt
command.

.. versionadded:: 2016.3.0

.. code-block:: bash

    salt '*' test.ping --return pgupsert --return_kwargs '{"db": "another-salt"}'

"""

import importlib
import logging
import sys
from contextlib import closing, contextmanager

import salt.exceptions
import salt.returners
import salt.utils.data
import salt.utils.jid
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
INTEGRITY_ERRORS = tuple(driver.IntegrityError for driver in DRIVERS)

__virtualname__ = "pgupsert"

log = logging.getLogger(__name__)


def __virtual__():
    if not DRIVERS:
        return (
            False,
            "Could not import pgupsert returner; neither psycopg2 nor psycopg is installed.",
        )
    return __virtualname__


def _get_options(ret=None):
    """
    Get the postgres options from salt.
    """
    defaults = {
        "host": "localhost",
        "user": "salt",
        "passwd": "salt",
        "db": "salt",
        "port": 5432,
    }

    attrs = {
        "host": "host",
        "user": "user",
        "passwd": "passwd",
        "db": "db",
        "port": "port",
    }

    _options = salt.returners.get_returner_options(
        f"returner.{__virtualname__}",
        ret,
        attrs,
        __salt__=__salt__,
        __opts__=__opts__,
        defaults=defaults,
    )
    # Ensure port is an int
    if "port" in _options:
        _options["port"] = int(_options["port"])
    return _options


def _uses_pool(ret=None):
    """
    Tell whether to use the connection pool of the pg_pool utility module
    """
    chosen = isinstance(ret, dict) and (ret.get("ret_config") or ret.get("ret_kwargs"))
    return (
        pg_pool is not None
        and "pg_pool.host" in __opts__
        and "returner.pgupsert.host" not in __opts__
        and not chosen
    )


@contextmanager
def _get_serv(ret=None, commit=False):
    """
    Return a Pg cursor
    """
    if _uses_pool(ret):
        try:
            name = pg_pool.init_pool_from_master(
                application_name="salt-returner-pgupsert"
            )
            # The pool commits each statement by itself.
            with pg_pool.get_cursor(pool_name=name) as cursor:
                yield cursor
        except ERRORS as exc:
            if isinstance(exc, OPERATIONAL_ERRORS) and not exc.sqlstate:
                raise salt.exceptions.SaltMasterError(
                    f"postgres returner could not connect to database: {exc}"
                ) from exc
            raise
        return

    _options = _get_options(ret)
    try:
        conn = DRIVERS[0].connect(
            host=_options.get("host"),
            user=_options.get("user"),
            password=_options.get("passwd"),
            dbname=_options.get("db"),
            port=_options.get("port"),
        )
    except OPERATIONAL_ERRORS as exc:
        raise salt.exceptions.SaltMasterError(
            f"postgres returner could not connect to database: {exc}"
        ) from exc

    # Closing the connection without a commit undoes the changes.
    with closing(conn):
        with conn.cursor() as cursor:
            try:
                yield cursor
            except ERRORS as err:
                sys.stderr.write(str(err.args))
                raise
        if commit:
            conn.commit()


def _loads(value):
    """
    Return JSON from a text column, or from a jsonb column, which the driver has read already
    """
    return salt.utils.json.loads(value) if isinstance(value, str) else value


def _ssh_success(ret):
    """
    Tell whether a host that salt-ssh reached was successful, or return None for other returns

    salt-ssh stores no return code of its own. The one of the host is inside of the return, and some
    functions have none if they worked.
    """
    if "retcode" in ret or "success" in ret or ret["fun"].startswith(("runner.", "wheel.")):
        return None
    answer = ret["return"]
    if not isinstance(answer, dict) or "_error" in answer:
        return False
    if "return" not in answer and "retcode" not in answer:
        return False
    return answer.get("retcode", 0) == 0


def returner(ret):
    """
    Return data to a postgres server
    """
    try:
        with _get_serv(ret, commit=True) as cur:
            sql = """
            INSERT INTO salt_returns (fun, jid, return, id, success, full_ret)
            VALUES (%s, %s, %s, %s, %s, %s)
            ON CONFLICT (jid, id) DO UPDATE SET
                fun = EXCLUDED.fun,
                return = EXCLUDED.return,
                success = EXCLUDED.success,
                full_ret = EXCLUDED.full_ret,
                alter_time = now()
            """
            cleaned_return = salt.utils.data.decode(ret)
            success = False
            # Runners always return false, for whatever reason. This fixes that.
            if isinstance(cleaned_return["return"], dict):
                success = cleaned_return["return"].get(
                    "success", ret.get("success", success)
                )
            else:
                success = ret.get("success", success)

            if "runner" not in ret["fun"]:
                success = ret.get("success", success)
            # High state runs with failed states should report as "failed"
            # Likewise, commands that return 0 should always be marked as true
            if isinstance(cleaned_return, dict) and "retcode" in cleaned_return:
                success = cleaned_return["retcode"] == 0
            over_ssh = _ssh_success(cleaned_return)
            if over_ssh is not None:
                success = over_ssh
            cur.execute(
                sql,
                (
                    ret["fun"],
                    ret["jid"],
                    salt.utils.json.dumps(cleaned_return["return"]),
                    ret["id"],
                    success,
                    salt.utils.json.dumps(cleaned_return),
                ),
            )
    except salt.exceptions.SaltMasterError:
        log.critical(
            "Could not store return with postgres returner. PostgreSQL server"
            " unavailable."
        )


def event_return(events):
    """
    Return event to Pg server

    Requires that configuration be enabled via 'event_return'
    option in master config.
    """
    with _get_serv(events, commit=True) as cur:
        for event in events:
            tag = event.get("tag", "")
            data = event.get("data", "")
            sql = """INSERT INTO salt_events (tag, data, master_id)
                     VALUES (%s, %s, %s)"""
            cur.execute(sql, (tag, salt.utils.json.dumps(data), __opts__["id"]))


def save_load(jid, load, minions=None):  # pylint: disable=unused-argument
    """
    Save the load to the specified jid id
    """
    with _get_serv(commit=True) as cur:
        sql = """INSERT INTO jids
               (jid, load)
                VALUES (%s, %s)"""

        json_data = salt.utils.json.dumps(salt.utils.data.decode(load))
        try:
            cur.execute(sql, (jid, json_data))
        except INTEGRITY_ERRORS:
            # https://github.com/saltstack/salt/issues/22171
            # Without this try/except we get tons of duplicate entry errors
            # which result in job returns not being stored properly
            pass


def save_minions(jid, minions, syndic_id=None):  # pylint: disable=unused-argument
    """
    Included for API consistency
    """


def get_load(jid):
    """
    Return the load data that marks a specified jid
    """
    with _get_serv(ret=None, commit=True) as cur:
        sql = """SELECT load FROM jids WHERE jid = %s;"""
        cur.execute(sql, (jid,))
        data = cur.fetchone()
        if data:
            return _loads(data[0])
        return {}


def get_jid(jid):
    """
    Return the information returned when the specified job id was executed
    """
    with _get_serv(ret=None, commit=True) as cur:

        sql = """SELECT id, full_ret FROM salt_returns
                WHERE jid = %s"""

        cur.execute(sql, (jid,))
        data = cur.fetchall()
        ret = {}
        if data:
            for minion, full_ret in data:
                ret[minion] = _loads(full_ret)
        return ret


def get_fun(fun):
    """
    Return a dict of the last function called for all minions
    """
    with _get_serv(ret=None, commit=True) as cur:

        sql = """SELECT s.id,s.jid, s.full_ret
                FROM salt_returns s
                JOIN ( SELECT MAX(jid) as jid
                    from salt_returns GROUP BY fun, id) max
                ON s.jid = max.jid
                WHERE s.fun = %s
                """

        cur.execute(sql, (fun,))
        data = cur.fetchall()

        ret = {}
        if data:
            for minion, _, full_ret in data:
                ret[minion] = _loads(full_ret)
        return ret


def get_jids():
    """
    Return a list of all job ids
    """
    with _get_serv(ret=None, commit=True) as cur:

        sql = """SELECT jid, load
                FROM jids"""

        cur.execute(sql)
        data = cur.fetchall()
        ret = {}
        for jid, load in data:
            ret[jid] = salt.utils.jid.format_jid_instance(jid, _loads(load))
        return ret


def get_minions():
    """
    Return a list of minions
    """
    with _get_serv(ret=None, commit=True) as cur:

        sql = """SELECT DISTINCT id
                FROM salt_returns"""

        cur.execute(sql)
        data = cur.fetchall()
        ret = []
        for minion in data:
            ret.append(minion[0])
        return ret


def prep_jid(nocache=False, passed_jid=None):  # pylint: disable=unused-argument
    """
    Do any work necessary to prepare a JID, including sending a custom id
    """
    return passed_jid if passed_jid is not None else salt.utils.jid.gen_jid(__opts__)
