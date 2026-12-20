"""Stops a playbook that program.py runs. The argument is the ID of the run."""

import os
import signal
import sys
import tempfile

run = sys.argv[1]
try:
    with open(os.path.join(tempfile.gettempdir(), "agartha-" + run, "pid"), encoding="ascii") as file:
        pid = int(file.read())
    # The number may belong to another process by now.
    with open(f"/proc/{pid}/cmdline", "rb") as file:
        running = run.encode() in file.read().split(b"\0")
except (FileNotFoundError, ProcessLookupError):
    running = False
if not running:
    print("not running")
    sys.exit(0)
os.kill(pid, signal.SIGTERM)
print("stopping")
