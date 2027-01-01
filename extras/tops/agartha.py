"""
Salt states from Agartha in the highstate of minions.

Adds the states to the highstate of each minion that users chose it for in Agartha, besides what the
``top.sls`` files say. They are in the environment (saltenv) that the states have in Agartha.

.. code-block:: yaml

    master_tops:
      agartha: true

Needs the agartha fileserver module, which serves these states, and finds Agartha's database like
it. States that it doesn't have yet are left out, because a highstate fails if any of its states
is missing. The master's database user needs SELECT on ``salt_trees``.

The master keeps what it found in ``<cachedir>/agartha_tops.json``, and goes on with that while the
database is down.

:depends: psycopg2 or psycopg
"""

import fnmatch
import json
import logging
import os
import tempfile
from contextlib import closing

try:
    try:
        import psycopg2
    except ImportError:
        # What this module uses is the same in psycopg 3.
        import psycopg as psycopg2

    HAS_DEPENDENCIES = True
except ImportError:
    HAS_DEPENDENCIES = False

try:
    import pg_pool
except ImportError:
    pg_pool = None

log = logging.getLogger(__name__)

__virtualname__ = "agartha"

# Where the agartha fileserver has the states, and below which name.
STATES = "agartha_states"


def __virtual__():
    if HAS_DEPENDENCIES:
        return __virtualname__
    return False, "The agartha master_tops module needs psycopg2 or psycopg"


# Where Agartha's database is in the master configuration: an explicit agartha.db section, or
# the settings of a PostgreSQL returner or cache that writes to it.
SETTINGS = (
    ("agartha.db", {"dbname": "dbname", "password": "password"}),
    ("pg_pool", {"dbname": "dbname", "password": "password"}),
    ("returner.pgupsert", {"dbname": "db", "password": "passwd"}),
    ("returner.pgjsonb_upsert", {"dbname": "db", "password": "pass"}),
)


def connection_settings(opts):
    """Returns the arguments to connect to Agartha's database."""
    for prefix, names in SETTINGS:
        if prefix + ".host" in opts:
            return _section(opts, prefix, names)
    return None


def _section(opts, prefix, names):
    """Reads one section of settings, under the names that it uses."""
    values = {
        name: opts.get(prefix + "." + names.get(name, name))
        for name in ("host", "port", "user", "password", "dbname")
        + ("sslmode", "sslrootcert", "sslcert", "sslkey")
    }
    values["port"] = int(values["port"] or 5432)
    return {
        name: value
        for name, value in values.items()
        if value is not None or not name.startswith("ssl")
    }


def _uses_pool(opts):
    """Tells whether to use the connection pool that other modules of the master share."""
    return (
        pg_pool is not None
        and "agartha.db.host" not in opts
        and "pg_pool.host" in opts
        and "pg_pool" in (opts.get("master_job_cache"), opts.get("cache"))
    )


def _query(settings, sql, values=()):
    """Returns the rows of a query, through the pool or a connection of its own."""
    if _uses_pool(__opts__):
        name = pg_pool.init_pool_from_master(application_name="salt-agartha")
        with pg_pool.get_cursor(pool_name=name) as cursor:
            cursor.execute(sql, values)
            return cursor.fetchall()
    with closing(psycopg2.connect(**settings)) as connection:
        with connection.cursor() as cursor:
            cursor.execute(sql, values)
            return cursor.fetchall()


def _assigned():
    """Returns the environment, name and minions of all states that are part of a highstate."""
    path = os.path.join(__opts__["cachedir"], "agartha_tops.json")
    remembered = _read(path, [])
    settings = connection_settings(__opts__)
    if settings is None:
        log.error(
            "agartha tops: no agartha.db or pg_pool settings in the master configuration"
        )
        return remembered
    try:
        rows = _query(
            settings,
            "SELECT saltenv, name, minions FROM salt_trees"
            " WHERE kind = 'states' AND served AND minions <> '[]' ORDER BY saltenv, name",
        )
    except Exception as error:  # pylint: disable=broad-except
        log.error(
            "agartha tops can't get the states of the highstate from Agartha: %s", error
        )
        return remembered
    rows = [list(row) for row in rows]
    if rows != remembered:
        try:
            handle, temporary = tempfile.mkstemp(
                dir=__opts__["cachedir"], prefix=".agartha_tops-"
            )
            with os.fdopen(handle, "w", encoding="utf-8") as file:
                json.dump(rows, file)
            # At once, because several processes of the master read it.
            os.replace(temporary, path)
        except OSError as error:
            log.warning("agartha tops can't write to its cache: %s", error)
    return rows


def _read(path, default):
    try:
        with open(path, encoding="utf-8") as file:
            return json.load(file)
    except (OSError, ValueError):
        return default


def top(**kwargs):
    """
    Return the states from Agartha for the highstate of a minion
    """
    minion_id = kwargs.get("opts", {}).get("id")
    if not minion_id:
        return {}
    chosen = [
        (saltenv, name)
        for saltenv, name, minions in _assigned()
        if any(fnmatch.fnmatchcase(minion_id, pattern) for pattern in minions)
    ]
    if not chosen:
        return {}
    served = _read(os.path.join(__opts__["cachedir"], STATES, "environments.json"), {})
    states = {}
    for saltenv, name in chosen:
        if name in served.get(saltenv, {}):
            states.setdefault(saltenv, []).append(f"{STATES}.{name}")
        else:
            log.error(
                "agartha tops left %s out of the highstate of %s, because the agartha fileserver"
                " doesn't have it in %s yet",
                name,
                minion_id,
                saltenv,
            )
    return states
