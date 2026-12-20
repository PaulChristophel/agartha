"""Sends what agartha_progress.py notes as Salt events, from where Agartha reads them."""

import json
import os
import sys
import time

import salt.client

INTERVAL = 2

folder = sys.argv[1]
tag = "agartha/playbook/" + os.path.basename(folder).removeprefix("agartha-")
client = salt.client.LocalClient()
parent = os.getppid()
sent = None
while os.getppid() == parent:
    try:
        with open(os.path.join(folder, "progress.json"), encoding="utf-8") as file:
            progress = file.read()
    except FileNotFoundError:
        break
    if progress != sent:
        client.event.fire_event(json.loads(progress), tag)
        sent = progress
    time.sleep(INTERVAL)
