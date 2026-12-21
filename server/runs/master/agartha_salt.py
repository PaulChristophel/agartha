"""Reaches minions through Salt, like community.general.saltstack, and transfers all files correctly."""

import base64
import binascii

from ansible.errors import AnsibleError
from ansible_collections.community.general.plugins.connection.saltstack import (
    Connection as SaltConnection,
)

DOCUMENTATION = """
name: agartha_salt
author: Agartha
short_description: Run commands on minions through Salt
description:
  - Works like community.general.saltstack, but checks that files arrive, and can fetch them.
options:
  remote_addr:
    description: The ID of the minion.
    default: inventory_hostname
    type: string
    vars:
      - name: inventory_hostname
      - name: ansible_host
      - name: ansible_salt_host
"""


class Connection(SaltConnection):
    transport = "agartha_salt"

    def _ask(self, function, arguments):
        answers = self.client.cmd(self.host, function, arguments)
        if self.host not in answers:
            raise AnsibleError(f"Minion {self.host} did not answer {function}.")
        return answers[self.host]

    def put_file(self, in_path, out_path):
        out_path = self._normalize_path(out_path, "/")
        with open(in_path, "rb") as file:
            content = base64.b64encode(file.read()).decode()
        if not content:
            answer = self._ask("file.write", [out_path])
            if not isinstance(answer, str) or not answer.startswith("Wrote"):
                raise AnsibleError(f"Minion {self.host} can not write {out_path}: {answer}")
            return
        # Salt takes texts such as "aGk=" for the name of an argument, and others for numbers. It
        # leaves those with a line break alone, and base64 ignores it.
        answer = self._ask("hashutil.base64_decodefile", ["\n" + content, out_path])
        if answer is not True:
            raise AnsibleError(f"Minion {self.host} can not write {out_path}: {answer}")

    def fetch_file(self, in_path, out_path):
        in_path = self._normalize_path(in_path, "/")
        answer = self._ask("hashutil.base64_encodefile", [in_path])
        try:
            content = base64.b64decode("".join(answer.split()), validate=True)
        except (AttributeError, ValueError, binascii.Error):
            raise AnsibleError(f"Minion {self.host} can not read {in_path}: {answer}") from None
        with open(out_path, "wb") as file:
            file.write(content)
