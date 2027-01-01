"""
Runs the modules of extras that use PostgreSQL on a real one, with psycopg2, with psycopg 3 and
through a pool. Needs both drivers, cryptography, and in AGARTHA_TEST_DATABASE_URL a disposable
database named agartha_migration_test. The tables are in a schema of their own.
"""

import base64
import contextlib
import json
import os
import types
import unittest
import uuid
from unittest import mock

import support

URL = os.environ.get("AGARTHA_TEST_DATABASE_URL")
SCHEMA = "extras_test"
KEY = bytes(range(32))

TABLES = """
CREATE TABLE salt_cache (
    bank varchar(255), psql_key varchar(255), data jsonb, id uuid DEFAULT gen_random_uuid(),
    alter_time timestamptz DEFAULT now(), PRIMARY KEY (bank, psql_key)
);
CREATE TABLE jids (jid varchar(255) PRIMARY KEY, load {json} NOT NULL);
CREATE TABLE salt_returns (
    fun varchar(50), jid varchar(255), return {json}, full_ret {json}, id varchar(255),
    success {success}, alter_time timestamptz DEFAULT now(), PRIMARY KEY (jid, id)
);
CREATE TABLE salt_events (tag varchar(255), data {json}, master_id varchar(255));
CREATE TABLE credential_deliveries (id text, minions jsonb, payload jsonb, expires_at timestamptz);
CREATE TABLE inventories (id bigint, name text, salt_ssh boolean, devices jsonb);
"""


@unittest.skipUnless(URL, "needs AGARTHA_TEST_DATABASE_URL")
class DatabaseTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        import psycopg
        import psycopg2

        cls.settings = psycopg.conninfo.conninfo_to_dict(URL)
        if cls.settings["dbname"] != "agartha_migration_test":
            raise ValueError("The test database must be named agartha_migration_test.")
        cls.enterClassContext(mock.patch.dict(os.environ, PGOPTIONS=f"-c search_path={SCHEMA}"))
        cls.admin = psycopg.connect(URL, autocommit=True)
        cls.addClassCleanup(cls.admin.close)
        cls.addClassCleanup(cls.admin.execute, f"DROP SCHEMA IF EXISTS {SCHEMA} CASCADE")

        @contextlib.contextmanager
        def get_cursor(pool_name):
            assert pool_name == "pool"
            # The pool of pg_pool commits each statement by itself too.
            with psycopg.connect(URL, autocommit=True) as connection:
                with connection.cursor() as cursor:
                    yield cursor

        pool = types.SimpleNamespace(
            init_pool_from_master=lambda application_name: "pool", get_cursor=get_cursor
        )
        cls.drivers = {
            "psycopg2": {"psycopg2": psycopg2},
            "psycopg": {"psycopg": psycopg},
            "pool": {"psycopg2": psycopg2, "psycopg": psycopg, "pg_pool": pool},
        }

    def modules(self, path, section, names=(), tables=("jsonb", "boolean")):
        """Gives the module with each driver, on empty tables."""
        for driver, modules in self.drivers.items():
            self.admin.execute(f"DROP SCHEMA IF EXISTS {SCHEMA} CASCADE; CREATE SCHEMA {SCHEMA}")
            self.admin.execute(TABLES.format(json=tables[0], success=tables[1]))
            module = support.load(path, **modules)
            prefix = "pg_pool" if driver == "pool" else section
            module.__opts__ = {
                f"{prefix}.{dict(names).get(name, name)}": value
                for name, value in self.settings.items()
                if name != "sslmode"
            } | {"id": "master"}
            if driver == "pool":
                module.__opts__["cache"] = "pg_pool"
                for name in ("psycopg2", "DRIVERS"):
                    if hasattr(module, name):
                        # Only the pool may connect.
                        setattr(module, name, None)
            yield module

    def test_cache(self):
        for cache in self.modules("cache/pgjsonb.py", "cache.pgjsonb"):
            self.assertIsNone(cache.fetch("grains", "web1"))
            self.assertFalse(cache.contains("grains", "web1"))
            cache.log.reset_mock()
            for data in ({"os": "Debian", "n": [1, None]}, {"os": "it's 100% ü"}, "text", None):
                cache.store("grains", "web1", data)
                self.assertEqual(data, cache.fetch("grains", "web1"))
            cache.store("pillar", "web1", {"a": 1, "agartha_credentials": {"secret": 1}})
            self.assertEqual({"a": 1}, cache.fetch("pillar", "web1"))
            self.assertTrue(cache.contains("grains", "web1"))
            self.assertEqual(("web1",), cache.list_("grains"))
            self.assertGreater(cache.updated("grains", "web1"), 0)
            self.assertIsInstance(cache.id_("grains", "web1"), uuid.UUID)
            cache.log.error.assert_not_called()

            cache.store("grains", "web1", {"nul": "\x00"})
            cache.store("grains", "web1", {"no json": object()})
            self.assertTrue(cache.log.error.called)
            self.assertIsNone(cache.fetch("grains", "web1"))

            self.assertTrue(cache.flush("pillar", "web1"))
            self.assertTrue(cache.flush("grains"))
            self.assertEqual((), cache.list_("grains"))

    def test_returner(self):
        for tables in (("jsonb", "boolean"), ("text", "varchar(10)")):
            for returner in self.modules(
                "returners/pgupsert.py", "returner.pgupsert", {"password": "passwd", "dbname": "db"}, tables
            ):
                returner.save_load("1", {"fun": "test.ping"})
                returner.save_load("1", {"fun": "twice"})
                self.assertEqual({"fun": "test.ping"}, returner.get_load("1"))
                self.assertEqual({}, returner.get_load("2"))
                self.assertEqual(["1"], list(returner.get_jids()))
                ret = {"fun": "test.ping", "jid": "1", "id": "web1", "return": True, "retcode": 0}
                returner.returner({**ret, "retcode": 1})
                self.assertEqual("false", self.value("SELECT success::text FROM salt_returns"))
                returner.returner(ret)
                self.assertEqual("true", self.value("SELECT success::text FROM salt_returns"))
                self.assertEqual({"web1": ret}, returner.get_jid("1"))
                # salt-ssh keeps the return code of a host inside of its return.
                for answer, success in (
                    ({"return": True, "retcode": 0}, "true"),
                    ({"return": "Debian"}, "true"),
                    ({"return": {}, "retcode": 2}, "false"),
                    ({"_error": "Failed", "stderr": "refused", "retcode": 255}, "false"),
                    (["Rendering SLS failed"], "false"),
                ):
                    returner.returner({"fun": "state.apply", "jid": "2", "id": "pi1", "return": answer})
                    self.assertEqual(success, self.value("SELECT success::text FROM salt_returns WHERE jid = '2'"))
                self.admin.execute(f"DELETE FROM {SCHEMA}.salt_returns WHERE jid = '2'")
                self.assertEqual({"web1": ret}, returner.get_fun("test.ping"))
                self.assertEqual(["web1"], returner.get_minions())
                returner.event_return([{"tag": "a", "data": {"x": 1}}, {"tag": "b", "data": {}}])
                self.assertEqual(2, self.value("SELECT count(*) FROM salt_events WHERE master_id = 'master'"))
                returner.log.critical.assert_not_called()

    def test_pillar(self):
        from cryptography.hazmat.primitives.ciphers.aead import AESGCM

        nonce, minions = b"0123456789ab", ["web1", "web2"]
        sealed = AESGCM(KEY).encrypt(nonce, json.dumps({"vault": "pw"}).encode(), b"abc\nweb1\nweb2")
        payload = json.dumps({"sealed": base64.b64encode(nonce + sealed).decode()})
        for pillar in self.modules("pillar/agartha.py", "agartha.db"):
            pillar.__opts__["agartha.delivery_key"] = base64.b64encode(KEY).decode()
            for name, end in (("abc", "1 hour"), ("old", "-1 hour")):
                self.admin.execute(
                    "INSERT INTO credential_deliveries VALUES (%s, %s, %s, now() + %s::interval)",
                    (name, json.dumps(minions), payload, end),
                )
            self.assertEqual({"agartha_credentials": {"abc": {"vault": "pw"}}}, pillar.ext_pillar("web1", {}))
            self.assertEqual({}, pillar.ext_pillar("web3", {}))
            pillar.log.error.assert_not_called()
            self.admin.execute("DROP TABLE credential_deliveries")
            self.assertEqual({}, pillar.ext_pillar("web1", {}))
            pillar.log.error.assert_not_called()

    def test_roster(self):
        devices = json.dumps({"devices": [{"name": "pi1", "address": "192.0.2.1", "port": 2222}]})
        for roster in self.modules("roster/agartha.py", "agartha.db"):
            for number, name, offered in ((1, "lobby", True), (2, "hidden", False)):
                self.admin.execute("INSERT INTO inventories VALUES (%s, %s, %s, %s)", (number, name, offered, devices))
            self.assertEqual({"pi1": {"host": "192.0.2.1", "port": 2222}}, roster.hosts(roster._offered(), set()))
            roster.log.error.assert_not_called()
            self.admin.execute("DROP TABLE inventories")
            self.assertEqual([], roster._offered())
            self.assertIn("can't read", roster.log.error.call_args.args[0])

    def test_sign_in_connects(self):
        for auth in self.modules("auth/agartha.py", "returner.pgupsert", {"password": "passwd", "dbname": "db"}):
            auth.__opts__["master_job_cache"] = auth.__opts__.get("cache", "pgupsert")
            with auth._get_serv() as cursor:
                cursor.execute("SELECT 1")
                self.assertEqual((1,), cursor.fetchone())

    def test_tells_when_the_database_is_down(self):
        for path, section, call in (
            ("cache/pgjsonb.py", "cache.pgjsonb", lambda module: module.fetch("a", "b")),
            ("returners/pgupsert.py", "returner.pgupsert", lambda module: module.get_load("1")),
        ):
            for driver in ("psycopg2", "psycopg"):
                module = support.load(path, **self.drivers[driver])
                module.__opts__ = {f"{section}.host": "127.0.0.1", f"{section}.port": 1}
                with self.subTest(path=path, driver=driver):
                    with self.assertRaisesRegex(Exception, "could not connect to database"):
                        call(module)
        for path in ("pillar/agartha.py", "roster/agartha.py"):
            for driver in ("psycopg2", "psycopg"):
                module = support.load(path, **self.drivers[driver])
                module.__opts__ = {"agartha.db.host": "127.0.0.1", "agartha.db.port": 1}
                with self.subTest(path=path, driver=driver):
                    self.assertFalse(module._offered() if "roster" in path else module.ext_pillar("web1", {}))
                    self.assertIn("can't connect", module.log.error.call_args.args[0])

    def value(self, sql):
        return self.admin.execute(sql).fetchone()[0]


class PoolTest(unittest.TestCase):
    """Settings of its own keep a module away from the pool."""

    def test_uses_the_pool_only_without_other_settings(self):
        shared = {"pg_pool.host": "db", "cache": "pg_pool"}
        for path, own in (
            ("cache/pgjsonb.py", "cache.pgjsonb.host"),
            ("returners/pgupsert.py", "returner.pgupsert.host"),
            ("pillar/agartha.py", "agartha.db.host"),
            ("roster/agartha.py", "agartha.db.host"),
        ):
            for pool, opts, expected in (
                (mock.MagicMock(), shared, True),
                (mock.MagicMock(), {**shared, own: "other"}, False),
                (mock.MagicMock(), {}, False),
                (None, shared, False),
            ):
                with self.subTest(path=path, opts=opts, pool=bool(pool)):
                    module = support.load(path, psycopg2=mock.MagicMock(Error=OSError, OperationalError=OSError, IntegrityError=OSError), pg_pool=pool)
                    module.__opts__ = opts
                    arguments = (opts,) if "agartha.db" in own else ()
                    self.assertIs(expected, module._uses_pool(*arguments))

    def test_needs_a_driver(self):
        for path in ("cache/pgjsonb.py", "returners/pgupsert.py", "pillar/agartha.py", "roster/agartha.py", "auth/agartha.py"):
            with self.subTest(path=path):
                self.assertFalse(support.load(path).__virtual__()[0])


if __name__ == "__main__":
    unittest.main()
