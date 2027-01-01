# Looks at what a runner needs for playbooks, and prints it as JSON. It changes nothing.
#
# The shell passes this program in single quotes, so there must be none in here. It sets up Ansible as
# server/runs/master/program.py does, so that it finds what real runs find.
import getpass
import json
import locale
import os
import shutil
import subprocess
import sys
import tempfile

PLAYBOOK = """- hosts: localhost
  connection: local
  gather_facts: false
  tasks:
    - debug:
        msg: agartha
"""


def run(folder, *arguments):
    """Returns whether a command worked, what it printed, and its errors."""
    try:
        done = subprocess.run(
            arguments,
            cwd=folder,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=60,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return False, "", "It took longer than a minute."
    except OSError as error:
        return False, "", str(error)
    output, errors = (text.decode("utf-8", "replace") for text in (done.stdout, done.stderr))
    return done.returncode == 0, output, errors


def user():
    try:
        return getpass.getuser()
    except Exception:
        return str(os.getuid())


found = {
    "python": ".".join(map(str, sys.version_info[:3])),
    "user": user(),
    "locale": "",
    "ansible": shutil.which("ansible-playbook") or "",
    "ssh": bool(shutil.which("ssh")),
    "ssh_keyscan": bool(shutil.which("ssh-keyscan")),
    "sshpass": bool(shutil.which("sshpass")),
    "version": "",
    "works": False,
    "error": "",
    "environments": [],
}
# Salt sets the C locale for commands, but Ansible needs UTF-8.
for name in [name for name in os.environ if name == "LANG" or name.startswith(("LANGUAGE", "LC_"))]:
    del os.environ[name]
for name in ("C.UTF-8", "en_US.UTF-8"):
    try:
        locale.setlocale(locale.LC_ALL, name)
    except locale.Error:
        continue
    os.environ["LC_ALL"] = found["locale"] = name
    break

# Where server/runs/master.go looks for other versions of Ansible.
ENVIRONMENTS = "/opt/agartha/ansible"


def look(program):
    """Returns the version of an Ansible, whether Agartha can read its results, and what went wrong."""
    looked = {"version": "", "works": False, "error": ""}
    with tempfile.TemporaryDirectory(prefix="agartha-check-") as folder:
        os.environ.update(
            TMPDIR=folder,
            ANSIBLE_HOME=os.path.join(folder, "ansible"),
            ANSIBLE_NOCOLOR="1",
            ANSIBLE_RETRY_FILES_ENABLED="0",
        )
        works, looked["version"], errors = run(folder, program, "--version")
        if works:
            # Only a real run tells whether Ansible reports in the way that Agartha reads.
            os.environ["ANSIBLE_STDOUT_CALLBACK"] = "ansible.posix.json"
            with open(os.path.join(folder, "check.yml"), "w") as file:
                file.write(PLAYBOOK)
            works, output, errors = run(folder, program, "-i", "localhost,", "check.yml")
            try:
                looked["works"] = works and "plays" in json.loads(output[output.index("{") :])
            except ValueError:
                pass
            errors = errors.strip() or output
        if not looked["works"]:
            looked["error"] = errors.strip()[-2000:]
    return looked


if found["ansible"]:
    found.update(look(found["ansible"]))
try:
    names = sorted(name for name in os.listdir(ENVIRONMENTS) if not name.startswith("."))
except OSError:
    names = []
path = os.environ.get("PATH", "")
for name in names:
    commands = os.path.join(ENVIRONMENTS, name, "bin")
    os.environ["PATH"] = commands + os.pathsep + path
    found["environments"].append({"name": name, **look(os.path.join(commands, "ansible-playbook"))})

print(json.dumps(found))
