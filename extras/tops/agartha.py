"""
Salt states from Agartha in the highstate of minions.

Adds the states to the highstate of each minion that users chose it for in Agartha, besides what the
``top.sls`` files say. They are in the environment (saltenv) that the states have in Agartha. Users
choose minions with any compound target, or with inventories of Agartha. The nodegroups are those of
the master.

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
import re
import tempfile
from contextlib import closing

import salt.loader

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

# For the log.
NAME = "tops"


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
    """Returns the environment, name, targets and inventories of states that are in a highstate."""
    path = os.path.join(__opts__["cachedir"], "agartha_tops.json")
    # Older versions of this module kept other columns.
    remembered = [row for row in _read(path, []) if len(row) == 4]
    settings = connection_settings(__opts__)
    if settings is None:
        log.error(
            "agartha tops: no agartha.db or pg_pool settings in the master configuration"
        )
        return remembered
    try:
        rows = _query(
            settings,
            "SELECT saltenv, name, minions, inventories FROM salt_trees"
            " WHERE kind = 'states' AND served AND (minions <> '[]' OR inventories <> '[]')"
            " ORDER BY saltenv, name",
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


# What a compound target has and a plain glob doesn't.
COMPOUND = re.compile(r"\s|^([GPIJLNSERTM]|[GPIJ].)@|^[()]$")


def _matches(minion_id, targets, inventories, **data):
    """
    Tells whether any of the compound targets or inventories selects a minion. Salt evaluates them
    with the grains and pillar in data, and the nodegroups of the master.
    """
    if any(
        fnmatch.fnmatchcase(minion_id, target)
        for target in targets
        if not COMPOUND.search(target)
    ):
        return True
    wanted = [(target, "compound") for target in targets if COMPOUND.search(target)]
    wanted += [(inventory["tgt"], inventory["tgt_type"]) for inventory in inventories]
    if not wanted:
        return False
    # Salt would take the configuration of ext_pillar for pillar if there is none.
    opts = {**__opts__, **data, "id": minion_id, "ext_pillar": {}}
    matchers = salt.loader.matchers(opts)
    for target, kind in wanted:
        if kind == "nodegroup":
            target, kind = f"N@{target}", "compound"
        try:
            if matchers[f"{kind or 'glob'}_match.match"](
                target, opts=opts, minion_id=minion_id
            ):
                return True
        except Exception as error:  # pylint: disable=broad-except
            # A mistake of one user must not keep others from getting theirs.
            log.error(
                "agartha %s can't evaluate the %s target %s: %s",
                NAME,
                kind,
                target,
                error,
            )
    return False


def top(**kwargs):
    """
    Return the states from Agartha for the highstate of a minion
    """
    minion = kwargs.get("opts", {})
    minion_id = minion.get("id")
    if not minion_id:
        return {}
    data = {
        "grains": kwargs.get("grains") or minion.get("grains") or {},
        "pillar": minion.get("pillar") or {},
    }
    chosen = [
        (saltenv, name)
        for saltenv, name, targets, inventories in _assigned()
        if _matches(minion_id, targets, inventories, **data)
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
