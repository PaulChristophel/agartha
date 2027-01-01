"""
Agartha credentials for playbooks, and pillar that users write in Agartha.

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

With ``written_pillar: true``, minions also get the pillar that users write for them in Agartha.
That of the name ``web`` is in ``agartha_pillar:web``, so users can't change any other pillar. It
is read as plain YAML, never with Salt's renderers, because templates would run on the master.

.. code-block:: yaml

    ext_pillar:
      - agartha:
          written_pillar: true

The master's database user then needs SELECT on ``salt_trees`` and ``salt_tree_versions``. It
keeps this pillar in ``<cachedir>/agartha_pillar``, and only gets what has another checksum from
the database. While the database is down, minions get what the master has. Credentials are never
kept.

:depends: psycopg2 or psycopg, cryptography
"""

import base64
import fnmatch
import hashlib
import io
import json
import logging
import os
import tempfile
import zipfile
from contextlib import closing

import salt.utils.yaml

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
PILLAR_KEY = "agartha_pillar"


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
    Return the credentials that are waiting for this minion, and the pillar from Agartha.
    """
    settings = connection_settings(__opts__)
    if settings is None:
        log.error(
            "agartha ext_pillar: no agartha.db or pg_pool settings in the master configuration"
        )
        return {}
    data = _credentials(settings, minion_id)
    if kwargs.get("written_pillar"):
        data.update(_written(settings, minion_id))
    return data


def _credentials(settings, minion_id):
    """Returns the credentials that are waiting for a minion."""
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


def _written(settings, minion_id):
    """Returns the pillar that users wrote for a minion in Agartha."""
    try:
        rows = _query(
            settings,
            "SELECT id, name, version, checksum, minions FROM salt_trees"
            " WHERE kind = 'pillar' AND served ORDER BY name",
        )
        rows = [list(row) for row in rows]
        _remember(rows)
    except Exception as error:  # pylint: disable=broad-except
        log.error("agartha ext_pillar can't get the pillar from Agartha: %s", error)
        # Without their pillar, minions would get a wrong configuration.
        rows = _remembered()
    values = {}
    for number, name, version, checksum, minions in rows:
        if not any(fnmatch.fnmatchcase(minion_id, pattern) for pattern in minions):
            continue
        try:
            value = salt.utils.yaml.safe_load(
                _content(settings, number, version, checksum)
            )
            if not isinstance(value, dict):
                raise ValueError("it is no mapping")
            values[name] = value
        except Exception as error:  # pylint: disable=broad-except
            # A mistake of one user must not break the pillar of the minion.
            log.error(
                "agartha ext_pillar can't read the pillar %s from Agartha: %s",
                name,
                error,
            )
    return {PILLAR_KEY: values} if values else {}


def _content(settings, number, version, checksum):
    """Returns the text of a pillar, from the database only if the master doesn't have it yet."""
    path = os.path.join(_cache(), checksum + ".sls")
    try:
        with open(path, encoding="utf-8") as file:
            return file.read()
    except OSError:
        pass
    found = _query(
        settings,
        "SELECT archive FROM salt_tree_versions WHERE tree_id = %s AND version = %s",
        (number, version),
    )
    archive = bytes(found[0][0]) if found else b""
    if hashlib.sha256(archive).hexdigest() != checksum:
        raise ValueError("it changed in the meantime, or its checksum is wrong")
    with zipfile.ZipFile(io.BytesIO(archive)) as files:
        content = files.read("init.sls").decode()
    _store(path, content)
    return content


def _cache():
    return os.path.join(__opts__["cachedir"], PILLAR_KEY)


def _remembered():
    """Returns what the last query found."""
    try:
        with open(os.path.join(_cache(), "index.json"), encoding="utf-8") as file:
            return json.load(file)
    except (OSError, ValueError):
        return []


def _remember(rows):
    """Keeps the answer for when the database is down, and removes unused pillar."""
    if rows == _remembered():
        return
    _store(os.path.join(_cache(), "index.json"), json.dumps(rows))
    used = {checksum + ".sls" for _, _, _, checksum, _ in rows}
    try:
        for name in os.listdir(_cache()):
            if name.endswith(".sls") and name not in used:
                os.remove(os.path.join(_cache(), name))
    except OSError as error:
        log.debug("agartha ext_pillar can't remove old pillar: %s", error)


def _store(path, content):
    """Writes a file at once, because several processes of the master read it. Only they can."""
    try:
        os.makedirs(_cache(), mode=0o700, exist_ok=True)
        handle, temporary = tempfile.mkstemp(dir=_cache(), prefix=".new-")
        with os.fdopen(handle, "w", encoding="utf-8") as file:
            file.write(content)
        os.replace(temporary, path)
    except OSError as error:
        # It works without, only slower.
        log.warning("agartha ext_pillar can't write to its cache: %s", error)
