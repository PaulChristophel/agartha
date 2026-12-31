"""
Agartha credentials for playbooks.

Gives each minion the credentials that Agartha delivers for a playbook run on it, under the
``agartha_credentials`` key, and nothing to other minions. Agartha writes them to files with
``file.managed contents_pillar=...`` and deletes the delivery right after, so they don't stay in
the pillar, and are never in a job, return or event.

Finds Agartha's database in the master configuration under ``agartha.db.*``, or else in the
settings of the ``pg_pool`` cache and returner, the ``pgupsert`` returner or the ``pgjsonb_upsert``
returner, in that order. ``host``, ``port``, ``user``, ``password``, ``dbname``, ``sslmode`` and
``sslrootcert`` are read, under the names that each of those uses.

.. code-block:: yaml

    ext_pillar:
      - agartha: {}
    agartha.delivery_key: <the same as credentials.delivery_key of Agartha>

The deliveries are encrypted in the database. This module decrypts them on the master, so minions
never have the key.

Salt keeps the pillar of each minion in its cache (the ``pillar`` bank, and ``minions/<id>`` before
Salt 3008). The pgjsonb cache module of Agartha leaves ``agartha_credentials`` out; with another
cache module, the credentials stay in the cache of the master until the next pillar refresh,
which Agartha starts right after the delivery.

With ``pg_pool`` as ``cache`` or ``master_job_cache``, it uses the connection pool of the
``pg_pool`` utility module, unless ``agartha.db.*`` is set.

:depends: psycopg2 or psycopg, cryptography
"""

import base64
import json
import logging
from contextlib import closing

try:
    try:
        import psycopg2
    except ImportError:
        # What this module uses is the same in psycopg 3.
        import psycopg as psycopg2
    from cryptography.exceptions import InvalidTag
    from cryptography.hazmat.primitives.ciphers.aead import AESGCM

    HAS_DEPENDENCIES = True
except ImportError:
    HAS_DEPENDENCIES = False

try:
    import pg_pool
except ImportError:
    pg_pool = None

log = logging.getLogger(__name__)

__virtualname__ = "agartha"

KEY = "agartha_credentials"


def __virtual__():
    if HAS_DEPENDENCIES:
        return __virtualname__
    return False, "The agartha ext_pillar needs psycopg2 or psycopg, and cryptography"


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


def open_delivery(key, delivery, minions, payload):
    """Decrypts a delivery. Its ID and minions are bound to it, so a changed row doesn't open."""
    sealed = base64.b64decode(payload["sealed"])
    bound = "\n".join([delivery, *minions]).encode()
    return json.loads(
        AESGCM(base64.b64decode(key)).decrypt(sealed[:12], sealed[12:], bound)
    )


def ext_pillar(minion_id, pillar, *args, **kwargs):  # pylint: disable=unused-argument
    """
    Return the credentials that are waiting for this minion.
    """
    settings = connection_settings(__opts__)
    if settings is None:
        log.error(
            "agartha ext_pillar: no agartha.db or pg_pool settings in the master configuration"
        )
        return {}
    try:
        rows = _query(
            settings,
            "SELECT id, minions, payload FROM credential_deliveries"
            " WHERE expires_at > now() AND minions @> %s::jsonb",
            (json.dumps([minion_id]),),
        )
    except Exception as error:  # pylint: disable=broad-except
        if _refused(error):
            # Before Agartha created the table, or without access to it.
            log.debug("agartha ext_pillar found no deliveries: %s", error)
        else:
            log.error("agartha ext_pillar can't connect to the database: %s", error)
        return {}
    deliveries = {}
    for delivery, minions, payload in rows:
        try:
            deliveries[delivery] = open_delivery(
                __opts__["agartha.delivery_key"], delivery, minions, payload
            )
        except (InvalidTag, KeyError, TypeError, ValueError) as error:
            log.error(
                "agartha ext_pillar can't decrypt delivery %s; agartha.delivery_key must be the"
                " same as credentials.delivery_key of Agartha: %s",
                delivery,
                type(error).__name__,
            )
    return {KEY: deliveries} if deliveries else {}
