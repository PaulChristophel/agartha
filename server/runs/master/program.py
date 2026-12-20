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
    arguments += ["--" + name + "=" + job[name] for name in ("tags", "skip-tags") if job[name]]
    if job["check"]:
        arguments += ["--check", "--diff"]
    status, _ = run(["ansible-playbook", *arguments, job["entry"]])
except Stopped:
    end_current()
    fail("The playbook was stopped before it finished.")
finally:
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
    shutil.rmtree(base, ignore_errors=True)
sys.exit(status)
