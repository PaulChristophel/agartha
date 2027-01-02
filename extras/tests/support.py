"""Loads the modules of extras without Salt."""

import fnmatch
import importlib.util
import hashlib
import json
import pathlib
import sys
import types
from unittest import mock

EXTRAS = pathlib.Path(__file__).parent.parent


class Environment:
    """Renders the only variable that the modules give to their templates."""

    def from_string(self, text):
        return types.SimpleNamespace(
            render=lambda values: text.replace("{{ username }}", values["username"])
        )


def text(value):
    if isinstance(value, list):
        return [text(item) for item in value]
    return value.decode() if isinstance(value, bytes) else value


def returner_options(prefix, ret, attrs, __opts__, defaults, **_):
    return {name: __opts__.get(f"{prefix}.{key}", defaults[name]) for name, key in attrs.items()}


def matchers(opts):
    """Stands in for Salt's matchers. The end-to-end test has the real ones."""

    def grain(target, opts, minion_id):
        name, value = target.removeprefix("G@").split(":")
        return opts["grains"].get(name) == value

    def pillar(target, opts, minion_id):
        name, value = target.split(":")
        return opts["pillar"].get(name) == value

    def compound(target, opts, minion_id):
        if target.startswith("N@"):
            return minion_id in opts["nodegroups"][target[2:]]
        return grain(target, opts, minion_id)

    assert opts["ext_pillar"] == {}
    return {
        "compound_match.match": compound,
        "grain_match.match": grain,
        "pillar_match.match": pillar,
        "glob_match.match": lambda target, opts, minion_id: fnmatch.fnmatchcase(minion_id, target),
    }


def load(path, **modules):
    """Loads extras/<path>, with other modules in place of those that it imports."""
    errors = ("CommandExecutionError", "SaltInvocationError", "SaltMasterError")
    salt = mock.MagicMock()
    salt.exceptions = types.SimpleNamespace(**{name: type(name, (Exception,), {}) for name in errors})
    salt.utils.data.decode = salt.utils.stringutils.to_unicode = text
    salt.utils.stringutils.to_str = text
    salt.utils.json.dumps, salt.utils.json.loads = json.dumps, json.loads
    salt.returners.get_returner_options = returner_options
    # JSON is YAML too, and needs no other package.
    salt.utils.yaml.safe_load = json.loads
    salt.utils.dictupdate.merge = lambda old, new, **_: {**old, **new}
    salt.loader.matchers = matchers
    salt.fileserver.is_file_ignored = lambda opts, path: path.endswith(".swp")
    salt.utils.hashutils.get_hash = lambda path, form: hashlib.new(
        form, pathlib.Path(path).read_bytes()
    ).hexdigest()
    stubs = {
        "jinja2": types.SimpleNamespace(Environment=Environment),
        "salt": salt,
        "salt.exceptions": salt.exceptions,
        "salt.fileserver": salt.fileserver,
        "salt.key": salt.key,
        "salt.loader": salt.loader,
        "salt.returners": salt.returners,
        "salt.utils": salt.utils,
        "salt.utils.data": salt.utils.data,
        "salt.utils.dictupdate": salt.utils.dictupdate,
        "salt.utils.gzip_util": salt.utils.gzip_util,
        "salt.utils.hashutils": salt.utils.hashutils,
        "salt.utils.jid": salt.utils.jid,
        "salt.utils.json": salt.utils.json,
        "salt.utils.stringutils": salt.utils.stringutils,
        "salt.utils.yaml": salt.utils.yaml,
        # None makes the import fail.
        "salt_typing": None,
        "pg_pool": None,
        "MySQLdb": None,
        "psycopg2": None,
        "psycopg": None,
        "ldap": mock.MagicMock(__path__=[]),
        "ldap.filter": mock.MagicMock(),
        **modules,
    }
    spec = importlib.util.spec_from_file_location("extras_module", EXTRAS / path)
    module = importlib.util.module_from_spec(spec)
    with mock.patch.dict(sys.modules, stubs):
        spec.loader.exec_module(module)
    module.__opts__, module.__salt__ = {}, {}
    module.log = mock.MagicMock()
    return module
