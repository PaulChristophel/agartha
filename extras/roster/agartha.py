"""
Agartha device lists for salt-ssh.

Gives salt-ssh the devices of the device lists that a superuser offered to salt-ssh in Agartha.
Each device becomes a host under its name, with its address, port and user. Everything else comes
from ``roster_defaults``: salt-ssh signs in with the master's own SSH key or what is set there.
Agartha's credentials and trusted host keys are not used.

.. code-block:: yaml

    roster:
      - agartha
      - flat

Salt calls every roster in the list and combines what they return, so a name should be in only
one of them. A device with the name of an accepted minion key is left out, so that salt-ssh never
connects to a different machine than the minion with that name. If two offered lists have a
device with the same name, the older list wins.

Targets are matched against the device names, with the target types glob, pcre and list.

Finds Agartha's database in the master configuration under ``agartha.db.*``, or else in the
settings of the ``pg_pool`` cache and returner, the ``pgupsert`` returner or the ``pgjsonb_upsert``
returner, in that order, like the agartha ext_pillar. The master's database user needs SELECT on
``inventories``.

With ``pg_pool`` as ``cache`` or ``master_job_cache``, it uses the connection pool of the
``pg_pool`` utility module, unless ``agartha.db.*`` is set.

:depends: psycopg2 or psycopg
"""

import logging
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

import salt.key

log = logging.getLogger(__name__)

__virtualname__ = "agartha"


def __virtual__():
    if HAS_DEPENDENCIES:
        return __virtualname__
    return False, "The agartha roster needs psycopg2 or psycopg"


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


def _refused(error):
    """Tells whether the database answered with an error, rather than not at all."""
    return bool(getattr(error, "sqlstate", None) or getattr(error, "pgcode", None))


def hosts(lists, minions):
    """
    Turns the device lists into roster entries, leaving out the names of minions and names that an
    older list already has.
    """
    found = {}
    for name, devices in lists:
        for device in (devices or {}).get("devices") or []:
            host = device.get("name")
            if not host or host in found:
                continue
            if host in minions:
                log.warning(
                    "agartha roster: %s in %s is also a minion, so salt-ssh doesn't get it",
                    host,
                    name,
                )
                continue
            entry = {"host": device.get("address") or host}
            if device.get("port"):
                entry["port"] = int(device["port"])
            if device.get("user"):
                entry["user"] = device["user"]
            found[host] = entry
    return found


def _offered():
    """Reads the names and devices of the offered lists, oldest first."""
    settings = connection_settings(__opts__)
    if settings is None:
        log.error(
            "agartha roster: no agartha.db or pg_pool settings in the master configuration"
        )
        return []
    try:
        return _query(
            settings,
            "SELECT name, devices FROM inventories"
            " WHERE salt_ssh AND devices IS NOT NULL ORDER BY id",
        )
    except Exception as error:  # pylint: disable=broad-except
        if _refused(error):
            # Before Agartha added the column, or without access to the table.
            log.error("agartha roster can't read the device lists: %s", error)
        else:
            log.error("agartha roster can't connect to the database: %s", error)
        return []


def _minions():
    """Returns the IDs of the accepted minion keys."""
    try:
        return set(salt.key.get_key(__opts__).list_status("acc").get("minions", []))
    except Exception as error:  # pylint: disable=broad-except
        log.error("agartha roster can't list the minion keys: %s", error)
        return None


def targets(tgt, tgt_type="glob", **kwargs):  # pylint: disable=unused-argument
    """
    Return the offered devices that match the target.
    """
    minions = _minions()
    if minions is None:
        # Without the keys, a device could stand in for a minion of the same name.
        return {}
    raw = hosts(_offered(), minions)
    return __utils__["roster_matcher.targets"](raw, tgt, tgt_type, "ipv4")
