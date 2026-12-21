"""Runs a playbook on the Salt master.

The argument is the ID of the run. The rest comes as JSON on stdin, so that no shell ever reads what
users enter. It works in a temporary folder, because the disk of the master may not last.
"""

import base64
import io
import json
import locale
import os
import shutil
import signal
import subprocess
import sys
import tempfile
import zipfile

# How long Ansible may take to stop before it is killed, in seconds.
PATIENCE = 15

current = None


def fail(message):
    print(message, file=sys.stderr)
    sys.exit(1)


class Stopped(Exception):
    pass


def stop(*_):
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
    raise Stopped


def run(arguments, **options):
    """Like subprocess.run, but all that the command starts can be stopped with it."""
    global current
    current = subprocess.Popen(
        arguments, cwd=project, stdin=subprocess.DEVNULL, start_new_session=True, **options
    )
    output, _ = current.communicate()
    return current.returncode, output


def end_current():
    if current is None:
        return
    for number in (signal.SIGTERM, signal.SIGKILL):
        try:
            os.killpg(current.pid, number)
            current.wait(PATIENCE)
        except ProcessLookupError:
            return
        except subprocess.TimeoutExpired:
            pass


# Ansible needs UTF-8, but Salt sets the C locale for commands.
for name in [name for name in os.environ if name == "LANG" or name.startswith(("LANGUAGE", "LC_"))]:
    del os.environ[name]
for name in ("C.UTF-8", "en_US.UTF-8"):
    try:
        locale.setlocale(locale.LC_ALL, name)
    except locale.Error:
        continue
    os.environ["LC_ALL"] = name
    break
else:
    fail("The Salt master has no UTF-8 locale, which Ansible needs. Install C.UTF-8 or en_US.UTF-8 there.")

# Where the database of Agartha is in the master configuration: an explicit agartha.db section, or
# the settings of a PostgreSQL returner or cache that writes to it.
SETTINGS = (
    ("agartha.db", {"dbname": "dbname", "password": "password"}),
    ("pg_pool", {"dbname": "dbname", "password": "password"}),
    ("returner.pgupsert", {"dbname": "db", "password": "passwd"}),
    ("returner.pgjsonb_upsert", {"dbname": "db", "password": "pass"}),
)


def connection_settings(opts):
    """Returns the arguments of psycopg2.connect for Agartha\u2019s database."""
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


def take_credentials(delivery):
    """Takes the credentials of the run from the database of Agartha, which the returner of Salt
    uses too, and deletes them, so that they are in no job or event."""
    try:
        import psycopg2
        import salt.config
        from cryptography.exceptions import InvalidTag
        from cryptography.hazmat.primitives.ciphers.aead import AESGCM
    except ImportError as error:
        fail("The Salt master can\u2019t read credentials from Agartha\u2019s database: " + str(error))
    opts = salt.config.master_config(os.environ.get("SALT_MASTER_CONFIG", "/etc/salt/master"))
    settings = connection_settings(opts)
    if settings is None:
        fail("The Salt master configuration has no agartha.db, pg_pool or returner.pgupsert settings.")
    try:
        connection = psycopg2.connect(**settings)
        with connection, connection.cursor() as cursor:
            cursor.execute(
                "DELETE FROM credential_deliveries WHERE id = %s AND jsonb_array_length(minions) = 0"
                " AND expires_at > now() RETURNING payload",
                (delivery,),
            )
            row = cursor.fetchone()
        connection.close()
    except psycopg2.Error as error:
        fail("The Salt master can\u2019t read credentials from Agartha\u2019s database: " + str(error))
    if not row:
        fail("The credentials of this run are gone: it waited too long, or something else took them.")
    try:
        # As in extras/pillar/agartha.py, without minions.
        sealed = base64.b64decode(row[0]["sealed"])
        key = base64.b64decode(opts["agartha.delivery_key"])
        return json.loads(AESGCM(key).decrypt(sealed[:12], sealed[12:], delivery.encode()))
    except (InvalidTag, KeyError, TypeError, ValueError):
        fail("The Salt master can\u2019t decrypt the credentials: agartha.delivery_key in its configuration must be the same as credentials.delivery_key of Agartha.")


job = json.load(sys.stdin)
os.umask(0o077)
base = os.path.join(tempfile.gettempdir(), "agartha-" + sys.argv[1])
project = os.path.join(base, "project")
os.mkdir(base)
try:
    signal.signal(signal.SIGTERM, stop)
    with open(os.path.join(base, "pid"), "w", encoding="ascii") as file:
        file.write(str(os.getpid()))
    os.mkdir(project)
    if job["archive"]:
        zipfile.ZipFile(io.BytesIO(base64.b64decode(job["archive"]))).extractall(project)
    else:
        with open(os.path.join(project, job["entry"]), "w", encoding="utf-8") as file:
            file.write(job["content"])
    secrets = {}
    if job.get("credentials"):
        for name, contents in take_credentials(job["credentials"]).items():
            # The names come from Agartha, but a path must stay in the folder.
            secrets[name] = os.path.join(base, "secret-" + os.path.basename(name))
            with open(secrets[name], "w", encoding="utf-8") as file:
                file.write(contents)
        if "key" in secrets:
            job["variables"]["agartha_ssh_key_file"] = secrets["key"]
            if job.get("user"):
                job["variables"]["agartha_ssh_user"] = job["user"]
    for name in ("inventory", "variables"):
        with open(os.path.join(base, name + ".json"), "w", encoding="utf-8") as file:
            json.dump(job[name], file)

    os.environ.update(
        AGARTHA_RUN=base,
        # Ansible leaves files there when it is stopped.
        TMPDIR=base,
        ANSIBLE_HOME=os.path.join(base, "ansible"),
        ANSIBLE_NOCOLOR="1",
        ANSIBLE_RETRY_FILES_ENABLED="0",
    )
    folder = os.path.dirname(job["entry"]) or "."
    for item in job["requirements"]:
        kind = item["type"]
        status, output = run(
            ["ansible-galaxy", kind, "install", "-r", item["file"], "-p", os.path.join(folder, kind + "s")],
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            encoding="utf-8",
            errors="replace",
        )
        if status:
            fail("The requirements can\u2019t be installed:\n" + output)

    plugins = os.path.join(project, folder, "callback_plugins")
    os.makedirs(plugins, exist_ok=True)
    for path, name in ((plugins, "agartha_progress.py"), (base, "reporter.py")):
        with open(os.path.join(path, name), "w", encoding="utf-8") as file:
            file.write(job["files"][name])

    os.environ["ANSIBLE_STDOUT_CALLBACK"] = "ansible.posix.json"
    arguments = ["--inventory", os.path.join(base, "inventory.json")]
    arguments += ["--extra-vars", "@" + os.path.join(base, "variables.json")]
    if "variables.json" in secrets:
        # After the other variables, so that the credentials win.
        arguments += ["--extra-vars", "@" + secrets["variables.json"]]
    if "vault" in secrets:
        arguments += ["--vault-password-file", secrets["vault"]]
    if "key" in secrets:
        # Only SSH connections read it. The user is a variable, since --user would also change
        # the user of the Salt connections to the minions.
        arguments += ["--private-key", secrets["key"]]
    arguments += ["--" + name + "=" + job[name] for name in ("tags", "skip-tags") if job[name]]
    if job["check"]:
        arguments += ["--check"]
    if job["diff"]:
        arguments += ["--diff"]
    if job["forks"]:
        arguments += ["--forks", str(job["forks"])]
    if job["verbosity"]:
        # The standard output must stay JSON.
        os.environ["ANSIBLE_VERBOSE_TO_STDERR"] = "1"
        arguments += ["-" + "v" * job["verbosity"]]
    status, _ = run(["ansible-playbook", *arguments, job["entry"]])
except Stopped:
    end_current()
    fail("The playbook was stopped before it finished.")
finally:
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
    shutil.rmtree(base, ignore_errors=True)
sys.exit(status)
