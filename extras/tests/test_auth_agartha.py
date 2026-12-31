"""
Tests of the groups in extras/auth/agartha.py. They need neither Salt nor a database:

    python3 -m unittest discover -s extras/tests
"""

import contextlib
import importlib.util
import pathlib
import sys
import types
import unittest
from unittest import mock

MODULE = pathlib.Path(__file__).parent.parent / "auth" / "agartha.py"
STUBS = ("jinja2", "salt", "salt.utils", "salt.utils.data", "salt.utils.stringutils")


def load():
    stubs = {name: mock.MagicMock() for name in STUBS}
    stubs["salt.exceptions"] = types.SimpleNamespace(
        CommandExecutionError=Exception,
        SaltInvocationError=Exception,
        SaltMasterError=Exception,
    )
    spec = importlib.util.spec_from_file_location("agartha_auth", MODULE)
    module = importlib.util.module_from_spec(spec)
    with mock.patch.dict(sys.modules, stubs):
        spec.loader.exec_module(module)
    return module


class GroupsTest(unittest.TestCase):
    def groups(self, ldap, teams=(), rules=("web-admins%", "agartha/web%"), broken=False):
        module = load()
        module.__opts__ = {"external_auth": {"agartha": {name: [] for name in rules}}}
        self.cursor = mock.MagicMock()
        self.cursor.fetchall.return_value = [(name,) for name in teams]
        if broken:
            self.cursor.execute.side_effect = RuntimeError("no connection")
        module._ldap_groups = lambda username, **kwargs: ldap
        module._get_serv = lambda: contextlib.nullcontext(self.cursor)
        with self.assertLogs("agartha_auth", "DEBUG"):
            module.log.debug("start")
            return module.groups("bob", password="x")

    def test_adds_the_groups_of_teams(self):
        self.assertEqual(["Web-Admins", "agartha/web"], self.groups(["Web-Admins"], ["agartha/web"]))
        self.assertEqual(("bob", ("web-admins",)), self.cursor.execute.call_args.args[1])

    def test_works_without_ldap_groups(self):
        for ldap in ([], None):
            self.assertEqual(["agartha/web"], self.groups(ldap, ["agartha/web"]))
            self.assertEqual(("bob", ("",)), self.cursor.execute.call_args.args[1])

    def test_leaves_the_database_alone_unless_configured(self):
        self.assertEqual(["web-admins"], self.groups(["web-admins"], ["agartha/web"], rules=["web-admins%", "agartha/user"]))
        self.cursor.execute.assert_not_called()

    def test_only_gives_configured_groups(self):
        self.assertEqual([], self.groups([], ["agartha/gone", "web-admins"]))

    def test_ignores_ldap_groups_with_the_prefix(self):
        self.assertEqual(["ops"], self.groups(["agartha/web", "AGARTHA/web", "ops"]))

    def test_keeps_ldap_groups_when_the_database_fails(self):
        self.assertEqual(["web-admins"], self.groups(["web-admins"], broken=True))


if __name__ == "__main__":
    unittest.main()
