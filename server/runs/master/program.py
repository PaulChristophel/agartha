"""Runs a playbook on the Salt master, or on a minion that is the runner of devices.

The arguments are the ID of the run and the place, master or runner. The rest comes as
JSON on stdin, so that no shell ever reads what users enter. With "lookup" in it, the program runs an
inventory plugin on the runner instead of a playbook. It works in a temporary folder, because the disk of the master may not last.
"""

import base64
import concurrent.futures
import fnmatch
import gzip
import io
import json
import locale
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import zipfile

# How long Ansible may take to stop before it is killed, in seconds.
PATIENCE = 15

# How long a device may take to show its SSH keys, in seconds, and how many are asked at once.
SCAN_TIME = 10
SCANS = 32

# How long an inventory plugin may take, in seconds.
LOOKUP_TIME = 300

ON_RUNNER = sys.argv[2:] == ["runner"]
PLACE = "runner" if ON_RUNNER else "Salt master"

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
    fail("The " + PLACE + " has no UTF-8 locale, which Ansible needs. Install C.UTF-8 or en_US.UTF-8 there.")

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


def take_files(folder):
    """Reads the credentials that Salt wrote on the runner, and deletes them."""
    secrets = {}
    try:
        for name in os.listdir(folder):
            with open(os.path.join(folder, name), encoding="utf-8") as file:
                secrets[name] = file.read()
    except OSError as error:
        fail("The runner can\u2019t read the credentials: " + str(error))
    finally:
        shutil.rmtree(folder, ignore_errors=True)
    return secrets


# Devices without a user in the inventory.
NO_USER = []
# Secret values of environment variables, which inventory lookups leave out.
HIDDEN = []


def ssh_devices(inventory):
    """Returns the address and the port of each device that Ansible reaches through SSH, as Ansible
    works them out from the variables of devices and groups."""
    status, output = run(
        ["ansible-inventory", "--inventory", inventory, "--list"], stdout=subprocess.PIPE, encoding="utf-8"
    )
    if status:
        fail("Ansible can\u2019t read the inventory.")
    found = {}
    listed = json.loads(output)
    variables = listed["_meta"]["hostvars"]
    names = {name for group in listed.values() for name in group.get("hosts", [])}
    for name in names | set(variables):
        values = variables.get(name, {})
        if values.get("ansible_connection", "ssh") not in ("ssh", "smart", "paramiko", "paramiko_ssh"):
            continue
        address = str(values.get("ansible_host") or values.get("ansible_ssh_host") or name)
        port = str(values.get("ansible_port") or values.get("ansible_ssh_port") or 22)
        # A dash at the start would be an option. Braces are a template, which only a play fills in.
        if port.isdigit() and "{" not in address and not address.startswith("-"):
            found[name] = (address, port)
        if not (values.get("ansible_user") or values.get("ansible_ssh_user")):
            NO_USER.append(name)
    return found


# The Python that comes with Salt.
SALT_PYTHON = "/opt/saltstack/salt/bin/python3"


def with_salt_python():
    """Returns where Ansible looks for Python on a device, with the Python of Salt before the one of the
    system, which may be too old for Ansible. Ansible tries newer versions of Python by name before, and
    passes over what a device lacks. Older versions of Ansible know older versions of Python by name."""
    status, output = run(
        ["ansible-config", "dump", "--format", "json"],
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
        encoding="utf-8",
        errors="replace",
    )
    try:
        places = [
            item["value"] for item in json.loads(output) if item.get("name") == "INTERPRETER_PYTHON_FALLBACK"
        ][0]
        places.insert(places.index("/usr/bin/python3"), SALT_PYTHON)
    except (AttributeError, IndexError, ValueError):
        return None
    return None if status else places


def scan(device):
    """Returns the SSH keys that a device shows."""
    address, port = device
    try:
        output = subprocess.run(
            ["ssh-keyscan", "-T", str(SCAN_TIME), "-p", port, address],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            encoding="utf-8",
            errors="replace",
            timeout=SCAN_TIME * 6,
            check=False,
        ).stdout
    except (OSError, subprocess.TimeoutExpired):
        return []
    lines = [line.split() for line in output.splitlines() if not line.startswith("#")]
    return sorted({" ".join(words[1:3]) for words in lines if len(words) > 2})


class Late(Exception):
    pass


def ring(*_):
    raise Late


# Variables with passwords, which a list of devices never holds.
PASSWORD = re.compile(r"ansible_(\w+_)?(pass|password|passphrase|private_key)")


def plain(value):
    """Unpacks texts that Ansible marks as no templates. Agartha refuses templates instead."""
    if isinstance(value, dict):
        if set(value) == {"__ansible_unsafe"}:
            return value["__ansible_unsafe"]
        return {name: plain(item) for name, item in value.items()}
    if isinstance(value, list):
        return [plain(item) for item in value]
    return value


def look_up(lookup, secrets):
    """Prints the inventory that a plugin makes, without passwords."""
    hidden = list(HIDDEN)
    if "variables.json" in secrets:
        with open(secrets["variables.json"], encoding="utf-8") as file:
            for name, value in json.load(file).items():
                text = value if isinstance(value, str) else json.dumps(value)
                os.environ[name] = text
                if len(text) >= 6:
                    hidden.append(text)
    path = os.path.join(base, os.path.basename(lookup["file"]))
    with open(path, "w", encoding="utf-8") as file:
        file.write(lookup["config"])
    os.environ.update(
        ANSIBLE_INVENTORY_ENABLED="auto",
        ANSIBLE_INVENTORY_ANY_UNPARSED_IS_FAILED="1",
        ANSIBLE_DEPRECATION_WARNINGS="0",
    )
    signal.signal(signal.SIGALRM, ring)
    signal.alarm(LOOKUP_TIME)
    try:
        with open(os.path.join(base, "errors"), "w+", encoding="utf-8", errors="replace") as errors:
            status, output = run(
                ["ansible-inventory", "--inventory", path, "--list", "--export"],
                stdout=subprocess.PIPE,
                stderr=errors,
                encoding="utf-8",
            )
            signal.alarm(0)
            errors.seek(0)
            message = errors.read()
    except Late:
        end_current()
        fail("The inventory plugin took longer than " + str(LOOKUP_TIME // 60) + " minutes.")
    if status:
        # The first line that names the plugin says it all. The rest repeats it.
        cause = re.search("Failed to parse inventory with .auto. plugin: (.+)", message)
        message = cause.group(1) if cause else message.strip()[-2000:]
        for text in hidden:
            message = message.replace(text, "***")
        fail(message.replace(path, "the configuration"))
    left_out = set()

    def pick(variables):
        kept = {}
        for name, value in variables.items():
            value = plain(value)
            if value and PASSWORD.fullmatch(name):
                left_out.add(name)
                continue
            if any(text in json.dumps(value, ensure_ascii=False) for text in hidden):
                left_out.add(name)
                continue
            if name.startswith("ansible_") or any(fnmatch.fnmatchcase(name, item) for item in lookup["keep"]):
                kept[name] = value
        return kept

    found = json.loads(output)
    hosts = found.pop("_meta", {}).get("hostvars", {})
    for group in found.values():
        if "vars" in group:
            group["vars"] = pick(group["vars"])
    found["_meta"] = {"hostvars": {name: pick(variables) for name, variables in hosts.items()}}
    # Large inventories would be too large for an event of Salt otherwise.
    packed = gzip.compress(json.dumps(found).encode())
    json.dump({"inventory": base64.b64encode(packed).decode(), "left_out": sorted(left_out)}, sys.stdout)


job = json.load(sys.stdin.buffer)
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
    secrets, login = {}, {}
    if job.get("credentials"):
        taken = take_files(job["credentials"]) if ON_RUNNER else take_credentials(job["credentials"])
        if "login.json" in taken:
            login = json.loads(taken.pop("login.json"))
        environment = json.loads(taken.pop("environment.json", "{}"))
        paths = json.loads(taken.pop("files.json", "{}"))
        for name, contents in taken.items():
            # The names come from Agartha, but a path must stay in the folder.
            secrets[name] = os.path.join(base, "secret-" + os.path.basename(name))
            with open(secrets[name], "w", encoding="utf-8") as file:
                file.write(contents)
        # Custom credentials: the variables get the paths of their files.
        for name, file_name in paths.items():
            job["variables"][name] = secrets[file_name]
        HIDDEN.extend(value for value in environment.values() if len(value) >= 6)
        os.environ.update(environment)
        if "key" in secrets:
            job["variables"]["agartha_ssh_key_file"] = secrets["key"]
            if job.get("user"):
                job["variables"]["agartha_ssh_user"] = job["user"]
                if ON_RUNNER:
                    login.setdefault("ansible_user", job["user"])
    if login:
        # The inventory wins, so that some devices can have another user.
        everyone = job["inventory"]["all"]["vars"]
        job["inventory"]["all"]["vars"] = {**login, **everyone}
    os.environ.update(
        AGARTHA_RUN=base,
        # Ansible leaves files there when it is stopped.
        TMPDIR=base,
        ANSIBLE_HOME=os.path.join(base, "ansible"),
        ANSIBLE_NOCOLOR="1",
        ANSIBLE_RETRY_FILES_ENABLED="0",
    )
    places = None if job.get("lookup") else with_salt_python()
    if places:
        # The inventory wins here too.
        everyone = job["inventory"]["all"].setdefault("vars", {})
        everyone.setdefault("ansible_interpreter_python_fallback", places)
    for name in ("inventory", "variables"):
        with open(os.path.join(base, name + ".json"), "w", encoding="utf-8") as file:
            json.dump(job[name], file)
    if job.get("lookup"):
        look_up(job["lookup"], secrets)
        sys.exit(0)
    if ON_RUNNER:
        found = ssh_devices(os.path.join(base, "inventory.json"))
        if job.get("users_differ") and NO_USER:
            names = ", ".join(sorted(NO_USER)[:10])
            fail("The SSH keys of this run have different users. Set the user on these devices: " + names)
        known = os.path.join(base, "known_hosts")
        with open(known, "w", encoding="utf-8") as file:
            for name, keys in job["host_keys"].items():
                if name in found:
                    address, port = found[name]
                    label = address if port == "22" else f"[{address}]:{port}"
                    file.writelines(f"{label} {key}\n" for key in keys)
        # The default arguments of Ansible, and only the keys that someone trusted in Agartha or for all users of
        # the runner. The variables ansible_ssh_common_args and ansible_ssh_extra_args still work.
        os.environ["ANSIBLE_SSH_ARGS"] = (
            "-C -o ControlMaster=auto -o ControlPersist=60s -o UserKnownHostsFile=" + known
        )
        # SSH offers each key to each device. This also helps devices whose inventory names a key file
        # that the runner lacks, which Ansible would use instead of --private-key.
        for name in sorted(secrets):
            if name == "key" or name.startswith("key-"):
                os.environ["ANSIBLE_SSH_ARGS"] += " -o IdentityFile=" + secrets[name]
        os.environ["ANSIBLE_HOST_KEY_CHECKING"] = "1"
        # The reporter needs Salt, which the Python of Ansible may not have.
        os.environ["AGARTHA_PYTHON"] = next(
            (path for path in (SALT_PYTHON,) if os.path.exists(path)), ""
        )
        if job["test"]:
            with concurrent.futures.ThreadPoolExecutor(SCANS) as pool:
                scanned = dict(zip(found, pool.map(scan, found.values())))
    folder = os.path.dirname(job["entry"]) or "."
    server = ["--server", job["galaxy_server"]] if job.get("galaxy_server") else []
    for item in job["requirements"]:
        kind = item["type"]
        status, output = run(
            ["ansible-galaxy", kind, "install", *server, "-r", item["file"], "-p", os.path.join(folder, kind + "s")],
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            encoding="utf-8",
            errors="replace",
        )
        if status:
            fail("The requirements can\u2019t be installed:\n" + output)

    plugins = os.path.join(project, folder, "callback_plugins")
    connections = os.path.join(project, folder, "connection_plugins")
    for path in (plugins, connections):
        os.makedirs(path, exist_ok=True)
    for path, name in ((plugins, "agartha_progress.py"), (connections, "agartha_salt.py"), (base, "reporter.py")):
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
    arguments += ["--" + name + "=" + job[name] for name in ("tags", "skip-tags", "limit") if job[name]]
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
    command = ["ansible-playbook", *arguments, job["entry"]]
    if job.get("test"):
        # The web pages compare the keys with those that are trusted.
        _, output = run(command, stdout=subprocess.PIPE, encoding="utf-8", errors="replace")
        json.dump({"keys": scanned, "output": output}, sys.stdout)
        # Devices that are out of reach are a result of the test, not a failure of it.
        status = 0
    else:
        status, _ = run(command)
except Stopped:
    end_current()
    fail("The playbook was stopped before it finished.")
finally:
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
    shutil.rmtree(base, ignore_errors=True)
sys.exit(status)
