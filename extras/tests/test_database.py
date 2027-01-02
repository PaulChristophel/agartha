"""
Runs the modules of extras that use PostgreSQL on a real one, with psycopg2, with psycopg 3 and
through a pool. Needs both drivers, cryptography, and in AGARTHA_TEST_DATABASE_URL a disposable
database named agartha_migration_test. The tables are in a schema of their own.
"""

import base64
import contextlib
import hashlib
import io
import json
import os
import pathlib
import tempfile
import types
import unittest
import uuid
import zipfile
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
CREATE TABLE salt_trees (
    id bigint, kind text, name text, served boolean, minions jsonb, version bigint, checksum text,
    saltenv text, inventories jsonb
);
CREATE TABLE salt_tree_versions (tree_id bigint, version bigint, archive bytea);
"""


def archive(files):
    """Packs files like Agartha does."""
    data = io.BytesIO()
    with zipfile.ZipFile(data, "w", zipfile.ZIP_DEFLATED) as target:
        for name, content in files.items():
            target.writestr(zipfile.ZipInfo(name), content)
    return data.getvalue()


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

    def save_tree(self, number, kind, name, files, served=True, minions=(), version=1, saltenv="base", inventories=()):
        """Saves states or pillar, or a new version."""
        data = archive(files)
        self.admin.execute("DELETE FROM salt_trees WHERE id = %s", (number,))
        self.admin.execute(
            "INSERT INTO salt_trees VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)",
            (number, kind, name, served, json.dumps(minions), version, hashlib.sha256(data).hexdigest(), saltenv)
            + (json.dumps([{"id": 1, "name": "a", "tgt": tgt, "tgt_type": kind} for kind, tgt in inventories]),),
        )
        self.admin.execute(
            "INSERT INTO salt_tree_versions VALUES (%s, %s, %s)", (number, version, data)
        )

    def test_written_pillar(self):
        for pillar in self.modules("pillar/agartha.py", "agartha.db"):
            cache = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
            pillar.__opts__["cachedir"] = str(cache)
            self.save_tree(1, "pillar", "web", {"init.sls": '{"port": 80}'}, minions=["web*", "proxy"])
            self.save_tree(2, "pillar", "hidden", {"init.sls": '{"a": 1}'}, served=False, minions=["*"])
            self.save_tree(3, "states", "states", {"init.sls": '{"a": 1}'}, minions=["*"])
            self.save_tree(4, "pillar", "db", {"init.sls": '{"a": 1}'}, minions=["db1"])
            self.assertEqual({}, pillar.ext_pillar("web1", {}))
            self.assertEqual({"agartha_pillar": {"web": {"port": 80}}}, pillar.ext_pillar("web1", {}, written_pillar=True))
            self.assertEqual({}, pillar.ext_pillar("WEB1", {}, written_pillar=True))
            pillar.log.error.assert_not_called()

            # What one user gets wrong doesn't affect others.
            for number, content in ((5, "{{ no yaml"), (6, "[1]")):
                self.save_tree(number, "pillar", f"bad{number}", {"init.sls": content}, minions=["*"])
            self.assertEqual({"agartha_pillar": {"web": {"port": 80}}}, pillar.ext_pillar("web1", {}, written_pillar=True))
            self.assertEqual(2, pillar.log.error.call_count)

            self.save_tree(1, "pillar", "web", {"init.sls": '{"port": 81}'}, minions=["web1"], version=2)
            self.assertEqual(81, pillar.ext_pillar("web1", {}, written_pillar=True)["agartha_pillar"]["web"]["port"])
            self.assertNotIn("web", pillar.ext_pillar("web2", {}, written_pillar=True).get("agartha_pillar", {}))

            # What the master has doesn't come from the database again.
            kept = [path.name for path in cache.glob("agartha_pillar/*.sls")]
            self.assertEqual(3, len(kept))
            self.admin.execute("DELETE FROM salt_tree_versions")
            self.assertEqual({"web": {"port": 81}}, pillar.ext_pillar("web1", {}, written_pillar=True)["agartha_pillar"])
            # Without the database, minions keep their pillar.
            self.admin.execute("ALTER TABLE salt_trees RENAME TO gone")
            self.assertEqual({"web": {"port": 81}}, pillar.ext_pillar("web1", {}, written_pillar=True)["agartha_pillar"])
            self.admin.execute("ALTER TABLE gone RENAME TO salt_trees")
            self.admin.execute("UPDATE salt_trees SET served = false")
            self.assertEqual({}, pillar.ext_pillar("web1", {}, written_pillar=True))
            self.assertEqual([], list(cache.glob("agartha_pillar/*.sls")))

            # Something else than what Agartha stored, and a cache that can't be written.
            self.save_tree(7, "pillar", "web", {"init.sls": '{"port": 82}'}, minions=["web1"])
            pillar.__opts__["cachedir"] = "/dev/null"
            self.assertEqual({"web": {"port": 82}}, pillar.ext_pillar("web1", {}, written_pillar=True)["agartha_pillar"])
            self.admin.execute("UPDATE salt_trees SET checksum = 'wrong'")
            self.assertEqual({}, pillar.ext_pillar("web1", {}, written_pillar=True))

    def test_pillar_environments_and_targets(self):
        for pillar in self.modules("pillar/agartha.py", "agartha.db"):
            cache = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
            pillar.__opts__ |= {"cachedir": str(cache), "grains": {"os": "Debian"}, "nodegroups": {"lab": ["web1"]}}

            def written(before=None):
                return pillar.ext_pillar("web1", before or {}, written_pillar=True).get("agartha_pillar", {})

            self.save_tree(1, "pillar", "web", {"init.sls": '{"a": 1, "b": 1}'}, minions=["G@os:Debian"], saltenv="dev")
            self.save_tree(2, "pillar", "web", {"init.sls": '{"b": 2, "c": 2}'}, minions=["*"])
            self.save_tree(3, "pillar", "only", {"init.sls": '{"a": 3}'}, minions=["*"], saltenv="dev")
            # A minion without an environment gets all, and base yields to the others.
            self.assertEqual({"web": {"a": 1, "b": 1, "c": 2}, "only": {"a": 3}}, written())
            pillar.__opts__["pillar_source_merging_strategy"] = "none"
            self.assertEqual({"web": {"b": 2, "c": 2}}, written())
            for saltenv, want in (
                ("dev", {"web": {"a": 1, "b": 1}, "only": {"a": 3}}),
                ("base", {"web": {"b": 2, "c": 2}}),
                ("prod", {}),
            ):
                pillar.__opts__["pillarenv"] = saltenv
                self.assertEqual(want, written())
            pillar.__opts__["pillarenv"] = None

            self.admin.execute("DELETE FROM salt_trees; DELETE FROM salt_tree_versions")
            data = {"init.sls": "{}"}
            self.save_tree(1, "pillar", "fails", data, minions=["N@missing"])
            self.save_tree(2, "pillar", "group", data, inventories=[("nodegroup", "lab")])
            self.save_tree(3, "pillar", "grain", data, inventories=[("glob", "db*"), ("grain", "os:Debian")])
            self.save_tree(4, "pillar", "pillar", data, inventories=[("pillar", "role:web")])
            self.save_tree(5, "pillar", "other", data, minions=["G@os:Windows"], inventories=[("glob", "db*")])
            self.assertEqual({"group", "grain"}, set(written()))
            self.assertIn("can't evaluate", pillar.log.error.call_args.args[0])
            self.assertEqual({"group", "grain", "pillar"}, set(written({"role": "web"})))

            # What an older version of the module kept doesn't count.
            (cache / "agartha_pillar/index.json").write_text('[[1, "web", 1, "a", ["*"]]]')
            self.admin.execute("DROP TABLE salt_trees")
            self.assertEqual({}, written())

    def test_fileserver(self):
        binary = bytes(range(256)) * 10
        for server in self.modules("fileserver/agartha.py", "agartha.db"):
            cache = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
            server.__opts__ |= {
                "cachedir": str(cache),
                "hash_type": "sha256",
                "file_buffer_size": 1000,
                "agartha.states_interval": 0,
            }
            files = {"init.sls": "old", "files/logo.png": binary, "x.swp": "ignored", "../../out": "no"}
            self.save_tree(1, "states", "web", files)
            self.save_tree(2, "states", "hidden", {"init.sls": "a"}, served=False)
            self.save_tree(3, "pillar", "secret", {"init.sls": "a"}, minions=["*"])
            base = {"saltenv": "base"}

            self.save_tree(4, "states", "web", {"init.sls": "dev"}, saltenv="dev")
            self.assertEqual(["base", "dev"], server.envs())
            listed = ["agartha_states/web/files/logo.png", "agartha_states/web/init.sls"]
            self.assertEqual(listed, server.file_list(base))
            folders = ["agartha_states", "agartha_states/web", "agartha_states/web/files"]
            self.assertEqual(folders, server.dir_list(base))
            self.assertEqual(["agartha_states/web/init.sls"], server.file_list({"saltenv": "dev"}))
            self.assertEqual([], server.file_list({"saltenv": "prod"}))
            in_dev = server.find_file("agartha_states/web/init.sls", "dev")
            self.assertEqual("dev", pathlib.Path(in_dev["path"]).read_text())
            self.assertEqual([], [path for path in cache.rglob("out")])

            found = server.find_file(listed[0])
            self.assertEqual(listed[0], found["rel"])
            content, load = b"", {"path": listed[0], "loc": 0, **base}
            while data := server.serve_file({**load, "loc": len(content)}, found)["data"]:
                content += data
            self.assertEqual(binary, content)
            self.assertEqual(64, len(server.file_hash(load, found)["hsum"]))

            for path, saltenv in (
                (listed[0], "dev"),
                ("agartha_states/web", "base"),
                ("agartha_states/web/files", "base"),
                ("agartha_states/web/none.sls", "base"),
                ("agartha_states/web/x.swp", "base"),
                ("agartha_states/web/../../environments.json", "base"),
                ("agartha_states/../environments.json", "base"),
                ("agartha_states/hidden/init.sls", "base"),
                ("agartha_states/secret/init.sls", "base"),
                ("web/init.sls", "base"),
                ("top.sls", "base"),
            ):
                with self.subTest(path=path, saltenv=saltenv):
                    missing = server.find_file(path, saltenv)
                    self.assertEqual("", missing["path"])
                    self.assertEqual("", server.serve_file({"path": path, "loc": 0, **base}, missing)["data"])
                    self.assertEqual("", server.file_hash({"path": path, **base}, missing))

            # A minion that downloads the old version can finish.
            old = server.find_file(listed[1])["path"]
            self.save_tree(1, "states", "web", {"init.sls": "new"}, version=2)
            new = server.find_file(listed[1])["path"]
            self.assertEqual(("old", "new"), (pathlib.Path(old).read_text(), pathlib.Path(new).read_text()))
            self.assertEqual(listed[1:], server.file_list(base))
            # One that comes back isn't old any more, and isn't downloaded again.
            mark = pathlib.Path(f"{pathlib.Path(old).parent}.old")
            self.assertTrue(mark.exists())
            self.admin.execute("DELETE FROM salt_tree_versions")
            self.save_tree(1, "states", "web", files, version=3)
            self.admin.execute("DELETE FROM salt_tree_versions")
            self.assertEqual(old, server.find_file(listed[1])["path"])
            self.assertFalse(mark.exists())
            self.save_tree(1, "states", "web", {"init.sls": "new"}, version=4)
            server.update()
            os.utime(mark, (1, 1))
            server.update()
            self.assertEqual((False, False, True), tuple(pathlib.Path(path).exists() for path in (old, mark, new)))
            server.log.error.assert_not_called()

            # Without the database, the master goes on with what it has.
            self.admin.execute("ALTER TABLE salt_trees RENAME TO gone")
            self.assertEqual(new, server.find_file(listed[1])["path"])
            self.assertIn("can't get the states", server.log.error.call_args.args[0])
            self.admin.execute("ALTER TABLE gone RENAME TO salt_trees")

            self.admin.execute("UPDATE salt_trees SET served = false")
            self.assertEqual("", server.find_file(listed[1])["path"])
            self.assertEqual([], server.dir_list(base))

    def test_tops(self):
        for tops in self.modules("tops/agartha.py", "agartha.db"):
            cache = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
            tops.__opts__["cachedir"] = str(cache)

            def top(minion):
                return tops.top(opts={"id": minion}, grains={})

            files = {"init.sls": "a"}
            self.save_tree(1, "states", "web", files, minions=["web*", "proxy"])
            self.save_tree(2, "states", "web", files, minions=["web1"], saltenv="dev")
            self.save_tree(3, "states", "motd", files, minions=["*"])
            self.save_tree(4, "states", "hidden", files, minions=["*"], served=False)
            self.save_tree(5, "states", "unused", files)
            self.save_tree(6, "pillar", "pillar", files, minions=["*"])
            self.save_tree(7, "states", "late", files, minions=["db1"])

            # Without the fileserver, the highstate still works.
            self.assertEqual({}, top("web1"))
            self.assertIn("left %s out", tops.log.error.call_args.args[0])
            (cache / "agartha_states").mkdir()
            served = {"base": {"web": "1", "motd": "2"}, "dev": {"web": "3"}}
            (cache / "agartha_states/environments.json").write_text(json.dumps(served))

            web1 = {"base": ["agartha_states.motd", "agartha_states.web"], "dev": ["agartha_states.web"]}
            self.assertEqual(web1, top("web1"))
            self.assertEqual({"base": web1["base"]}, top("proxy"))
            self.assertEqual({"base": ["agartha_states.motd"]}, top("db1"))
            self.assertEqual({}, tops.top(opts={}))

            # The minion has its grains and pillar, and the master the nodegroups.
            tops.__opts__["nodegroups"] = {"lab": ["db1"]}
            self.save_tree(8, "states", "web", files, inventories=[("nodegroup", "lab"), ("pillar", "role:db")])
            self.save_tree(1, "states", "web", files, minions=["G@os:Debian"])
            self.assertEqual({"base": ["agartha_states.motd", "agartha_states.web"]}, top("db1"))
            minion = {"id": "db2", "grains": {"os": "Debian"}}
            self.assertEqual({"base": ["agartha_states.motd", "agartha_states.web"]}, tops.top(opts=minion))
            minion = {"id": "db2", "pillar": {"role": "db"}}
            self.assertEqual({"base": ["agartha_states.motd", "agartha_states.web"]}, tops.top(opts=minion, grains={}))
            self.assertEqual({"base": ["agartha_states.motd"]}, top("db2"))
            self.admin.execute("DELETE FROM salt_trees WHERE id = 8")
            self.save_tree(1, "states", "web", files, minions=["web*", "proxy"])
            self.assertEqual(web1, top("web1"))

            self.admin.execute("ALTER TABLE salt_trees RENAME TO gone")
            self.assertEqual(web1, top("web1"))
            self.assertIn("can't get the states", tops.log.error.call_args.args[0])
            self.admin.execute("ALTER TABLE gone RENAME TO salt_trees")
            (cache / "agartha_tops.json").write_text('[["base", "web", ["*"]]]')
            self.admin.execute("UPDATE salt_trees SET minions = '[]'")
            self.assertEqual({}, top("web1"))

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
            ("fileserver/agartha.py", "agartha.db.host"),
            ("tops/agartha.py", "agartha.db.host"),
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
        for path in ("cache/pgjsonb.py", "returners/pgupsert.py", "pillar/agartha.py", "roster/agartha.py", "auth/agartha.py", "fileserver/agartha.py", "tops/agartha.py"):
            with self.subTest(path=path):
                self.assertFalse(support.load(path).__virtual__()[0])


if __name__ == "__main__":
    unittest.main()
