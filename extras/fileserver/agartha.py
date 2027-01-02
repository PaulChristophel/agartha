"""
Salt states that users write in Agartha.

Serves the states that Agartha offers to the master, with the files that they use, to all minions:
the states ``web`` are in ``salt://agartha_states/web/``, so that
``state.apply agartha_states.web`` applies their ``init.sls``. Each is in the environment (saltenv)
that its author chose, which doesn't have to be in ``file_roots``. Everything is below
``agartha_states``, so users can't add a top file, custom modules or anything else that minions
would use on their own.

.. code-block:: yaml

    fileserver_backend:
      - roots
      - agartha

Finds Agartha's database like the agartha ext_pillar: under ``agartha.db.*``, or else in the
settings of the ``pg_pool`` cache and returner, the ``pgupsert`` returner or the
``pgjsonb_upsert`` returner. The master's database user needs SELECT on ``salt_trees`` and
``salt_tree_versions``.

``agartha.states_interval`` is how many seconds may pass until the master sees a change, 10 by
default.

The master keeps the files in ``<cachedir>/agartha_states``, and only gets those from the database
whose checksum changed. While the database is down, it goes on with what it has.

:depends: psycopg2 or psycopg
"""

import hashlib
import io
import json
import logging
import os
import shutil
import tempfile
import time
import zipfile
from contextlib import closing

import salt.fileserver
import salt.utils.gzip_util
import salt.utils.hashutils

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

PREFIX = "agartha_states"
# Minions may still be downloading an old version.
KEEP_OLD = 3600


def __virtual__():
    if HAS_DEPENDENCIES:
        return __virtualname__
    return False, "The agartha fileserver backend needs psycopg2 or psycopg"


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


def _cache():
    return os.path.join(__opts__["cachedir"], PREFIX)


def _read_index():
    """Returns the folder in the cache for the states of each name, by environment."""
    try:
        with open(
            os.path.join(_cache(), "environments.json"), encoding="utf-8"
        ) as file:
            return json.load(file)
    except (OSError, ValueError):
        return {}


def _write_index(index):
    """Replaces the index at once, because several processes of the master read it."""
    handle, path = tempfile.mkstemp(dir=_cache(), prefix=".index-")
    with os.fdopen(handle, "w", encoding="utf-8") as file:
        json.dump(index, file)
    os.replace(path, os.path.join(_cache(), "environments.json"))


def _unpack(archive, target):
    """Unpacks the files of a version. Another process may do the same."""
    folder = tempfile.mkdtemp(dir=_cache(), prefix=".new-")
    try:
        with zipfile.ZipFile(io.BytesIO(bytes(archive))) as files:
            for entry in files.infolist():
                path = os.path.normpath(os.path.join(folder, entry.filename))
                if entry.is_dir() or not path.startswith(folder + os.sep):
                    continue
                os.makedirs(os.path.dirname(path), exist_ok=True)
                with open(path, "wb") as file:
                    file.write(files.read(entry))
                # For "mode: keep".
                os.chmod(path, 0o755 if entry.external_attr >> 16 & 0o100 else 0o644)
        os.rename(folder, target)
    except OSError:
        if not os.path.isdir(target):
            raise
    finally:
        shutil.rmtree(folder, ignore_errors=True)


def _refresh():
    """Gets what changed in Agartha, and returns the index."""
    settings = connection_settings(__opts__)
    if settings is None:
        log.error(
            "agartha fileserver: no agartha.db or pg_pool settings in the master configuration"
        )
        return _read_index()
    os.makedirs(_cache(), mode=0o700, exist_ok=True)
    index = _read_index()
    try:
        rows = _query(
            settings,
            "SELECT id, saltenv, name, version, checksum FROM salt_trees"
            " WHERE kind = 'states' AND served",
        )
        wanted = {}
        for number, saltenv, name, version, checksum in rows:
            wanted.setdefault(saltenv, {})[name] = checksum
            target = os.path.join(_cache(), checksum)
            if os.path.isdir(target):
                continue
            found = _query(
                settings,
                "SELECT archive FROM salt_tree_versions WHERE tree_id = %s AND version = %s",
                (number, version),
            )
            if not found:
                # Deleted in between.
                del wanted[saltenv][name]
            elif hashlib.sha256(bytes(found[0][0])).hexdigest() != checksum:
                raise ValueError(f"the checksum of {name} is wrong")
            else:
                _unpack(found[0][0], target)
    except Exception as error:  # pylint: disable=broad-except
        log.error("agartha fileserver can't get the states from Agartha: %s", error)
        # Every file that a minion asks for would wait for the database otherwise.
        _write_index(index)
        return index
    _write_index(wanted)
    _remove_old({folder for states in wanted.values() for folder in states.values()})
    return wanted


def _remove_old(used):
    """Removes versions that were replaced a while ago."""
    for name in os.listdir(_cache()):
        path = os.path.join(_cache(), name)
        if not os.path.isdir(path):
            continue
        # The time of a folder is when it was unpacked, so mark when it got old.
        mark = path + ".old"
        try:
            if name in used:
                if os.path.exists(mark):
                    os.remove(mark)
            elif not os.path.exists(mark):
                with open(mark, "w", encoding="utf-8"):
                    pass
            elif time.time() - os.path.getmtime(mark) > KEEP_OLD:
                shutil.rmtree(path, ignore_errors=True)
                os.remove(mark)
        except OSError as error:
            log.debug("agartha fileserver can't remove %s: %s", path, error)


def _index():
    """Returns the index, and looks for changes now and then."""
    try:
        age = time.time() - os.path.getmtime(
            os.path.join(_cache(), "environments.json")
        )
    except OSError:
        return _refresh()
    if 0 <= age < __opts__.get("agartha.states_interval", 10):
        return _read_index()
    return _refresh()


def _ignored(path):
    return salt.fileserver.is_file_ignored(__opts__, path)


def envs():
    """
    Return the file server environments
    """
    return sorted(_index())


def update():
    """
    Get the states that changed in Agartha
    """
    _refresh()


def find_file(path, saltenv="base", **kwargs):  # pylint: disable=unused-argument
    """
    Search the environment for the relative path
    """
    missing = {"path": "", "rel": ""}
    path = os.path.normpath(path)
    parts = path.split(os.sep, 2)
    if len(parts) != 3 or parts[0] != PREFIX or _ignored(path):
        return missing
    folder = _index().get(saltenv, {}).get(parts[1])
    if folder is None:
        return missing
    # The path is normal, so it can't lead out of the folder.
    full = os.path.join(_cache(), folder, parts[2])
    if not os.path.isfile(full):
        return missing
    return {"path": full, "rel": path, "stat": list(os.stat(full))}


def serve_file(load, fnd):
    """
    Return a chunk from a file based on the data received
    """
    ret = {"data": "", "dest": ""}
    if (
        "path" not in load
        or "loc" not in load
        or "saltenv" not in load
        or not fnd["path"]
    ):
        return ret
    ret["dest"] = fnd["rel"]
    with open(fnd["path"], "rb") as file:
        file.seek(load["loc"])
        data = file.read(__opts__["file_buffer_size"])
    if data and load.get("gzip"):
        data = salt.utils.gzip_util.compress(data, load["gzip"])
        ret["gzip"] = load["gzip"]
    ret["data"] = data
    return ret


def file_hash(load, fnd):
    """
    Return a file hash, the hash type is set in the master config file
    """
    if "path" not in load or "saltenv" not in load or not fnd["path"]:
        return ""
    return {
        "hash_type": __opts__["hash_type"],
        "hsum": salt.utils.hashutils.get_hash(fnd["path"], __opts__["hash_type"]),
    }


def _paths(load):
    """Returns the files and the folders in the environment."""
    files, folders = [], set()
    for name, folder in _index().get(load.get("saltenv"), {}).items():
        root = os.path.join(_cache(), folder)
        for current, _, names in os.walk(root):
            below = os.path.normpath(
                os.path.join(PREFIX, name, os.path.relpath(current, root))
            )
            folders.add(below)
            paths = (os.path.join(below, file) for file in names)
            files.extend(path for path in paths if not _ignored(path))
    if folders:
        folders.add(PREFIX)
    return sorted(files), sorted(folders)


def file_list(load):
    """
    Return a list of all files on the file server in a specified environment
    """
    return _paths(load)[0]


def dir_list(load):
    """
    Return a list of all directories on the master
    """
    return list(_paths(load)[1])


def file_list_emptydirs(load):  # pylint: disable=unused-argument
    """
    Return a list of all empty directories on the master
    """
    return []
