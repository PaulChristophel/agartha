"""Notes for Agartha what a playbook is doing. Ansible loads it from the folder callback_plugins."""

import collections
import json
import os
import subprocess
import sys

from ansible.plugins.callback import CallbackBase

LINES = 100
WIDTH = 300


class CallbackModule(CallbackBase):
    CALLBACK_VERSION = 2.0
    CALLBACK_TYPE = "notification"
    CALLBACK_NAME = "agartha_progress"

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.folder = os.environ.get("AGARTHA_RUN")
        self.lines = collections.deque(maxlen=LINES)
        self.tasks = 0
        self.disabled = not self.folder

    def note(self, line):
        self.lines.append(" ".join(line.split())[:WIDTH])
        # The reporter must never see half a file.
        path = os.path.join(self.folder, "progress.json")
        with open(path + ".new", "w", encoding="utf-8") as file:
            json.dump({"tasks": self.tasks, "lines": list(self.lines)}, file)
        os.replace(path + ".new", path)

    def v2_playbook_on_start(self, playbook):
        self.note("Starting")
        # On the master this Python has Salt, because the connection plugin needs it.
        subprocess.Popen(
            [os.environ.get("AGARTHA_PYTHON") or sys.executable, os.path.join(self.folder, "reporter.py"), self.folder],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )

    def v2_playbook_on_play_start(self, play):
        self.note(f"PLAY [{play.get_name()}]")

    def v2_playbook_on_task_start(self, task, is_conditional):
        self.tasks += 1
        self.note(f"TASK [{task.get_name()}]")

    def v2_playbook_on_handler_task_start(self, task):
        self.tasks += 1
        self.note(f"HANDLER [{task.get_name()}]")

    # Only the outcome is noted: results can hold secrets, and the events with it are kept.
    def outcome(self, word, result):
        self.note(f"{word}: [{getattr(result, 'host', None) or result._host}]")

    def v2_runner_on_ok(self, result):
        data = getattr(result, "result", None) or result._result
        self.outcome("changed" if data.get("changed") else "ok", result)

    def v2_runner_on_failed(self, result, ignore_errors=False):
        self.outcome("failed (ignored)" if ignore_errors else "failed", result)

    def v2_runner_on_skipped(self, result):
        self.outcome("skipping", result)

    def v2_runner_on_unreachable(self, result):
        self.outcome("unreachable", result)
