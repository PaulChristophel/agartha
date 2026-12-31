"""
Tests of extras/auth/agartha.py. They need neither Salt nor a directory:

    python3 -m unittest discover -s extras/tests

With psycopg2, psycopg and a database in AGARTHA_TEST_DATABASE_URL, they also run the query for
teams. It only creates temporary tables.
"""

import contextlib
import importlib.util
import os
import pathlib
import sys
import types
import unittest
from unittest import mock

MODULE = pathlib.Path(__file__).parent.parent / "auth" / "agartha.py"
URL = os.environ.get("AGARTHA_TEST_DATABASE_URL")


class Environment:
    """Renders the only variable that the module gives to its templates."""

    def from_string(self, text):
        return types.SimpleNamespace(
            render=lambda values: text.replace("{{ username }}", values["username"])
        )


def text(value):
    if isinstance(value, list):
        return [text(item) for item in value]
    return value.decode() if isinstance(value, bytes) else value


def load(**modules):
    """Loads the module with other modules in place of those that it imports."""
    errors = ("CommandExecutionError", "SaltInvocationError", "SaltMasterError")
    salt = mock.MagicMock()
    salt.utils.data.decode = salt.utils.stringutils.to_unicode = text
    salt.utils.stringutils.to_str = text
    stubs = {
        "jinja2": types.SimpleNamespace(Environment=Environment),
        "salt": salt,
        "salt.utils": salt.utils,
        "salt.utils.data": salt.utils.data,
        "salt.utils.stringutils": salt.utils.stringutils,
        "salt.exceptions": types.SimpleNamespace(
            **{name: type(name, (Exception,), {}) for name in errors}
        ),
        # None makes the import fail.
        "salt_typing": None,
        "pg_pool": None,
        "MySQLdb": None,
        "psycopg2": None,
        "ldap": mock.MagicMock(__path__=[]),
        "ldap.filter": mock.MagicMock(),
        **modules,
    }
    spec = importlib.util.spec_from_file_location("agartha_auth", MODULE)
    module = importlib.util.module_from_spec(spec)
    with mock.patch.dict(sys.modules, stubs):
        spec.loader.exec_module(module)
    module.__opts__ = {}
    module.log = mock.MagicMock()
    return module


class TeamsTest(unittest.TestCase):
    def groups(self, ldap, teams=(), rules=("web-admins%", "agartha/web%"), broken=False):
        module = load()
        module.__opts__ = {"external_auth": {"agartha": {name: [] for name in rules}}}
        self.cursor = mock.MagicMock()
        self.cursor.fetchall.return_value = [(name,) for name in teams]
        if broken:
            self.cursor.execute.side_effect = RuntimeError("no connection")
        module._ldap_groups = lambda username, **kwargs: ldap
        module._get_serv = lambda: contextlib.nullcontext(self.cursor)
        return module.groups("bob", password="x")

    def test_adds_the_groups_of_teams(self):
        self.assertEqual(["Web-Admins", "agartha/web"], self.groups(["Web-Admins"], ["agartha/web"]))
        self.assertEqual(("bob", ["web-admins"]), self.cursor.execute.call_args.args[1])

    def test_works_without_ldap_groups(self):
        for ldap in ([], None):
            self.assertEqual(["agartha/web"], self.groups(ldap, ["agartha/web"]))
            self.assertEqual(("bob", []), self.cursor.execute.call_args.args[1])

    def test_leaves_the_database_alone_unless_configured(self):
        self.assertEqual(["web-admins"], self.groups(["web-admins"], ["agartha/web"], rules=["web-admins%", "agartha/user"]))
        self.cursor.execute.assert_not_called()

    def test_only_gives_configured_groups(self):
        self.assertEqual([], self.groups([], ["agartha/gone", "web-admins"]))

    def test_ignores_ldap_groups_with_the_prefix(self):
        self.assertEqual(["ops"], self.groups(["agartha/web", "AGARTHA/web", "ops"]))

    def test_keeps_ldap_groups_when_the_database_fails(self):
        self.assertEqual(["web-admins"], self.groups(["web-admins"], broken=True))

    @unittest.skipUnless(URL, "needs AGARTHA_TEST_DATABASE_URL")
    def test_query_works_with_both_drivers(self):
        for driver in ("psycopg2", "psycopg"):
            connection = importlib.import_module(driver).connect(URL)
            self.addCleanup(connection.close)
            cursor = connection.cursor()
            cursor.execute(
                """
                CREATE TEMP TABLE auth_user (id bigint, username varchar, is_active boolean);
                CREATE TEMP TABLE team_salt_groups (team_id bigint, name varchar);
                CREATE TEMP TABLE team_members (team_id bigint, user_id bigint);
                CREATE TEMP TABLE team_groups (team_id bigint, match varchar);
                CREATE TEMP TABLE directory_groups (user_id bigint, dn varchar, cn varchar);
                INSERT INTO auth_user VALUES (1, 'hand', true), (2, 'ldap', true), (3, 'off', false);
                INSERT INTO team_salt_groups VALUES (1, 'agartha/web');
                INSERT INTO team_members VALUES (1, 1), (1, 3);
                INSERT INTO team_groups VALUES (1, 'ops');
                INSERT INTO directory_groups VALUES (2, 'cn=ops,dc=example', 'ops');
                """
            )
            module = load()
            module.__opts__ = {"external_auth": {"agartha": {"agartha/web%": []}}}
            module._get_serv = lambda cursor=cursor: contextlib.nullcontext(cursor)
            for user, ldap, expected in (
                ("hand", [], ["agartha/web"]),
                ("ldap", ["Ops", "other"], ["agartha/web"]),
                ("ldap", ["other"], []),
                ("ldap", [], []),
                ("off", ["ops"], []),
                ("nobody", ["ops"], []),
            ):
                with self.subTest(driver=driver, user=user, ldap=ldap):
                    self.assertEqual(expected, module._team_groups(user, ldap))
                    module.log.error.assert_not_called()


class DirectoryTest(unittest.TestCase):
    def load(self, **options):
        module = load()
        module.__opts__ = {
            "auth.ldap.basedn": "dc=example",
            "auth.ldap.accountattributename": "uid",
            "auth.ldap.group_basedn": "ou=groups,dc=example",
            "auth.ldap.group_filter": "(uid={{ username }})",
            **{f"auth.ldap.{key}": value for key, value in options.items()},
        }
        module.LDAP_FILTER.escape_filter_chars = lambda value: value.replace("*", r"\2a")
        self.search = mock.MagicMock()
        module._bind_for_search = lambda anonymous=False, opts=None: self.search
        return module

    def test_reads_the_groups_of_each_kind_of_directory(self):
        entry = ("cn=ops,dc=example", {"uid": [b"bob"], "cn": [b"ops"]})
        for kind in ("activedirectory", "freeipa", "ordinary"):
            for entries, expected in (([entry], ["ops"]), ([], [])):
                with self.subTest(kind=kind, expected=expected):
                    module = self.load(binddn="cn=agartha", bindpw="x", **{kind: True})
                    module._ldap_user = lambda username: True
                    user = [("uid=bob,dc=example", {})]
                    if kind == "activedirectory":
                        self.search.search_s.side_effect = [user, entries]
                    else:
                        self.search.search_s.return_value = entries
                    self.assertEqual(expected, module.groups("bob"))

    def test_escapes_names_and_needs_the_user_in_freeipa(self):
        module = self.load(binddn="cn=agartha", bindpw="x", freeipa=True)
        module._ldap_user = lambda username: False
        self.search.search_s.return_value = [("cn=ops", {"uid": [b"b*"]})]
        self.assertEqual([], module.groups("b*"))
        self.assertEqual(r"(uid=b\2a)", self.search.search_s.call_args.args[2])

    def test_needs_bind_credentials(self):
        module = self.load()
        with self.assertRaisesRegex(module.SaltInvocationError, "auth.ldap.binddn"):
            module.groups("bob", password="x")

    def test_checks_the_user_on_the_first_call_of_a_job(self):
        for found, expected in ((True, ["ops"]), (False, [])):
            module = self.load(binddn="cn=agartha", bindpw="x")
            self.search.search_s.return_value = [("cn=ops", {"uid": [b"bob"], "cn": [b"ops"]})]
            module._bind = mock.create_autospec(module._bind, return_value=found)
            self.assertEqual(expected, module.groups("bob", password="x", show_jid=False))
            module._bind.assert_called_once()

    def test_finds_exactly_one_user(self):
        for found, expected in (([], False), ([("a", {}), ("b", {})], False), ([("a", {})], True)):
            module = self.load(binddn="cn=agartha", bindpw="x", filter="(uid={{ username }})")
            module._LDAPConnection = mock.MagicMock()
            search = module._LDAPConnection.return_value.ldap.search_s
            search.return_value = found
            self.assertIs(expected, module._bind("b*"))
            self.assertEqual(r"(uid=b\2a)", search.call_args.args[2])

    def test_refuses_everyone_without_ldap(self):
        module = load(**{"ldap": None, "ldap.filter": None})
        self.assertFalse(module.HAS_LDAP)
        self.assertFalse(module._ldap_user("bob"))


class SignInTest(unittest.TestCase):
    def test_needs_an_active_user_and_the_directory(self):
        for row, ldap, expected in (
            (None, True, False),
            ((False, False), True, False),
            ((True, False), False, False),
            ((True, False), True, True),
            ((True, True), False, True),
        ):
            with self.subTest(row=row, ldap=ldap):
                module, cursor = load(), mock.MagicMock()
                cursor.fetchone.return_value = row
                module._get_serv = lambda cursor=cursor: contextlib.nullcontext(cursor)
                module._ldap_user = lambda username, ldap=ldap: ldap
                self.assertIs(expected, module.auth("bob", "secret"))

    def test_refuses_empty_passwords(self):
        module = load()
        module._get_serv = mock.MagicMock()
        self.assertFalse(module.auth("bob", ""))
        module._get_serv.assert_not_called()


class ConnectionTest(unittest.TestCase):
    def test_uses_pg_pool_when_the_master_does(self):
        pool = mock.MagicMock()
        pool.get_cursor.return_value = contextlib.nullcontext("cursor")
        module = load(pg_pool=pool)
        self.assertNotEqual("agartha", module.__virtual__())
        module.__opts__ = {"master_job_cache": "pg_pool"}
        self.assertEqual("agartha", module.__virtual__())
        with module._get_serv() as cursor:
            self.assertEqual("cursor", cursor)
        pool.get_cursor.assert_called_once_with(pool_name=pool.init_pool_from_master.return_value)

    def test_reports_a_missing_or_broken_pg_pool(self):
        pool = mock.MagicMock()
        pool.init_pool_from_master.side_effect = RuntimeError("down")
        for modules in ({"psycopg2": mock.MagicMock()}, {"pg_pool": pool}):
            module = load(**modules)
            module.__opts__ = {"master_job_cache": "pg_pool"}
            with self.assertRaises(module.SaltMasterError):
                with module._get_serv():
                    pass

    def test_connects_with_the_settings_of_the_returner(self):
        settings = {"host": "db", "user": "salt", "passwd": "x", "db": "agartha", "port": "5433"}
        for cache in ({}, {"master_job_cache": "pgupsert"}, {"master_job_cache": "local_cache"}):
            driver = mock.MagicMock()
            module = load(psycopg2=driver)
            module.__opts__ = {f"returner.pgupsert.{key}": value for key, value in settings.items()} | cache
            with module._get_serv():
                pass
            driver.connect.assert_called_once_with(host="db", user="salt", password="x", database="agartha", port=5433)

    def test_has_defaults(self):
        driver = mock.MagicMock()
        with load(psycopg2=driver)._get_serv():
            pass
        self.assertEqual(5432, driver.connect.call_args.kwargs["port"])


if __name__ == "__main__":
    unittest.main()
