"""Sends what agartha_progress.py notes as Salt events, from where Agartha reads them."""

import json
import os
import sys
import time

import salt.client

INTERVAL = 2

folder = sys.argv[1]
# Older versions of Python lack removeprefix.
tag = "agartha/playbook/" + os.path.basename(folder)[len("agartha-") :]
on_runner = "AGARTHA_PYTHON" in os.environ
# Minions send events through the master. That client also reads the functions of the minion only once.
client = salt.client.Caller() if on_runner else salt.client.LocalClient()


def send(data):
    if on_runner:
        client.cmd("event.fire_master", data, tag)
    else:
        client.event.fire_event(data, tag)


parent = os.getppid()
sent = None
while os.getppid() == parent:
    try:
        with open(os.path.join(folder, "progress.json"), encoding="utf-8") as file:
            progress = file.read()
    except FileNotFoundError:
        break
    if progress != sent:
        send(json.loads(progress))
        sent = progress
    time.sleep(INTERVAL)
