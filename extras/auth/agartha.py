# -*- coding: utf-8 -*-

"""
Agartha authentication.

Provide authentication using Postgres.
Use Returner database connection settings.

Enable Agartha authentication.

.. code-block:: yaml

    external_auth:
      agartha:
        paul:
          - test.*

:depends:   - psycopg2 or psycopg, or the pg_pool utility module when master_job_cache is pg_pool.
"""

from __future__ import absolute_import
import importlib
import logging
import itertools
import sys
from contextlib import contextmanager

from jinja2 import Environment

import salt.utils.data
import salt.utils.stringutils

from salt.exceptions import CommandExecutionError, SaltInvocationError, SaltMasterError

try:
    from salt_typing import SaltVirtualReturn
except ImportError:
    SaltVirtualReturn = object

log = logging.getLogger(__name__)

try:
    # pylint: disable=no-name-in-module
    LDAP = importlib.import_module("ldap")
    LDAP_FILTER = importlib.import_module("ldap.filter")

    HAS_LDAP = True
    # pylint: enable=no-name-in-module
except ImportError:
    HAS_LDAP = False

__virtualname__ = "agartha"

# Starts the names of the groups in external_auth whose members Agartha chooses.
TEAM_PREFIX = "agartha/"


def __virtual__() -> SaltVirtualReturn:
    if HAS_MYSQL or HAS_POSTGRES or (HAS_PG_POOL and _using_pg_pool()):
        return __virtualname__
    return False, "Missing MySQL, Postgres, or pg_pool modules"


# Defaults, override in master config
__defopts__ = {
    "auth.ldap.basedn": "",
    "auth.ldap.uri": "",
    "auth.ldap.server": "localhost",
    "auth.ldap.port": "389",
    "auth.ldap.starttls": False,
    "auth.ldap.tls": False,
    "auth.ldap.no_verify": False,
    "auth.ldap.anonymous": False,
    "auth.ldap.scope": 2,
    "auth.ldap.groupou": "Groups",
    "auth.ldap.accountattributename": "memberUid",
    "auth.ldap.groupattribute": "memberOf",
    "auth.ldap.persontype": "person",
    "auth.ldap.groupclass": "posixGroup",
    "auth.ldap.activedirectory": False,
    "auth.ldap.freeipa": False,
    "auth.ldap.minion_stripdomains": [],
}

try:
    import MySQLdb

    HAS_MYSQL = True
except ImportError:
    HAS_MYSQL = False

try:
    try:
        import psycopg2
    except ImportError:
        # What this module uses is the same in psycopg 3.
        import psycopg as psycopg2

    HAS_POSTGRES = True
except ImportError:
    HAS_POSTGRES = False

try:
    PG_POOL_UTIL = importlib.import_module("pg_pool")

    HAS_PG_POOL = True
except ImportError:
    PG_POOL_UTIL = None
    HAS_PG_POOL = False


def _using_pg_pool():
    """
    Return whether the master job cache is backed by the shared pg_pool helper.
    """
    return globals().get("__opts__", {}).get("master_job_cache") == "pg_pool"


def _get_options():
    """Read database connection options for the configured job cache.

    Returns:
        dict: Database connection parameters with legacy aliases resolved.

    Raises:
        ValueError: If a configured numeric option cannot be converted.
    """

    _options = {}
    defaults = {
        "host": "salt",
        "user": "salt",
        "pass": "salt",
        "passwd": "salt",
        "password": "salt",
        "db": "salt",
        "port": 3306,
        "ssl_ca": None,
        "ssl_cert": None,
        "ssl_key": None,
    }

    if HAS_MYSQL:
        for k, v in defaults.items():
            try:
                _options[k] = __opts__[f"mysql.{k}"]
            except KeyError:
                _options[k] = v
    else:
        defaults["port"] = 5432
        cache = __opts__.get("master_job_cache", "pgupsert")
        prefixes = [f"returner.{cache}"]
        if cache == "pg_pool":
            prefixes.append("pg_pool")
        elif cache != "pgupsert":
            # The settings can be there for this module alone.
            prefixes.append("returner.pgupsert")
        for k, v in defaults.items():
            if k in ("pass", "passwd", "password"):
                _options[k] = (
                    next(
                        (
                            __opts__[key]
                            for prefix in prefixes
                            for key in (
                                f"{prefix}.{k}",
                                f"{prefix}.pass",
                                f"{prefix}.passwd",
                                f"{prefix}.password",
                            )
                            if key in __opts__
                        ),
                        None,
                    )
                    or v
                )
                continue
            keys = [f"{prefix}.{k}" for prefix in prefixes]
            if k == "db":
                keys.extend(f"{prefix}.dbname" for prefix in prefixes)
            _options[k] = next((__opts__[key] for key in keys if key in __opts__), v)

    # post processing
    for k, v in defaults.items():
        if isinstance(v, str) and v.lower() == "none":
            # Ensure 'None' is rendered as None
            _options[k] = None
        if k == "port":
            # Ensure port is an int
            _options[k] = int(_options[k] or v)
        if (
            k in ("pass", "passwd", "password")
            and _options[k]
            and _options[k] != "salt"
        ):
            _options["pass"] = _options[k]
            _options["passwd"] = _options[k]
            _options["password"] = _options[k]

    return _options


def _config(key, mandatory=True, opts=None):
    """Read an LDAP option from the supplied or injected master configuration.

    Args:
        key: LDAP option name without the namespace prefix.
        mandatory: Whether to reject an option with no configured default.
        opts: Optional explicit master configuration.

    Returns:
        object: Configured value, default, or False for an absent optional value.

    Raises:
        SaltInvocationError: If a mandatory option has no value or default.
    """
    try:
        if opts:
            value = opts[f"auth.ldap.{key}"]
        else:
            value = __opts__[f"auth.ldap.{key}"]
    except KeyError:
        try:
            value = __defopts__[f"auth.ldap.{key}"]
        except KeyError as exc:
            if mandatory:
                msg = f"missing auth.ldap.{key} in master config"
                raise SaltInvocationError(msg) from exc
            return False
    return value


def _render_template(param, username):
    """
    Render config template, substituting username where found.
    """
    env = Environment()
    template = env.from_string(param)
    variables = {"username": username}
    return template.render(variables)


# LDAP connection configuration is an established keyword-based interface.
# pylint: disable=too-many-instance-attributes,too-few-public-methods
class _LDAPConnection:
    """
    Setup an LDAP connection.
    """

    # pylint: disable=too-many-arguments,too-many-positional-arguments,unused-argument
    def __init__(
        self,
        uri,
        server,
        port,
        starttls,
        tls,
        no_verify,
        binddn,
        bindpw,
        anonymous,
        accountattributename,
        activedirectory=False,
    ):
        """Initialize and optionally bind an LDAP connection.

        Args:
            uri: Explicit LDAP URI, or an empty string to build one.
            server: LDAP hostname used when building a URI.
            port: LDAP port used when building a URI.
            starttls: Whether to upgrade the connection with StartTLS.
            tls: Whether to use an LDAPS URI.
            no_verify: Whether to disable certificate verification.
            binddn: Distinguished name used for binding.
            bindpw: Password used for binding.
            anonymous: Whether to skip authenticated binding.
            accountattributename: Compatibility option accepted by this interface.
            activedirectory: Compatibility option accepted by this interface.

        Returns:
            None: Initializes the connection attributes.

        Raises:
            CommandExecutionError: If LDAP support is missing, TLS options conflict,
                or the connection cannot bind.
        """
        self.uri = uri
        self.server = server
        self.port = port
        self.starttls = starttls
        self.tls = tls
        self.binddn = binddn
        self.bindpw = bindpw
        if not HAS_LDAP:
            raise CommandExecutionError(
                "LDAP connection could not be made, the python-ldap module is "
                "not installed. Install python-ldap to use LDAP external auth."
            )
        if self.starttls and self.tls:
            raise CommandExecutionError(
                "Cannot bind with both starttls and tls enabled."
                "Please enable only one of the protocols"
            )

        schema = "ldaps" if tls else "ldap"
        if self.uri == "":
            self.uri = f"{schema}://{self.server}:{self.port}"

        try:
            if no_verify:
                LDAP.set_option(LDAP.OPT_X_TLS_REQUIRE_CERT, LDAP.OPT_X_TLS_NEVER)

            self.ldap = LDAP.initialize(f"{self.uri}")
            self.ldap.protocol_version = 3  # LDAP.VERSION3
            self.ldap.set_option(LDAP.OPT_REFERRALS, 0)  # Needed for AD

            if not anonymous:
                if not self.bindpw:
                    raise CommandExecutionError(
                        "LDAP bind password is not set: password cannot be empty "
                        "if auth.ldap.anonymous is False"
                    )
                if self.starttls:
                    self.ldap.start_tls_s()
                self.ldap.simple_bind_s(self.binddn, self.bindpw)
        except Exception as ldap_error:  # pylint: disable=broad-except
            raise CommandExecutionError(
                f"Failed to bind to LDAP server {self.uri} as {self.binddn}: {ldap_error}"
            ) from ldap_error


def _bind_for_search(anonymous=False, opts=None):
    """Bind with configured service credentials for LDAP searches.

    Args:
        anonymous: Whether to skip authenticated binding.
        opts: Optional explicit master configuration.

    Returns:
        object: Bound LDAP connection, or None when no search bind is performed.

    Raises:
        SaltInvocationError: If mandatory LDAP configuration is missing.
        CommandExecutionError: If the LDAP connection cannot bind.
    """
    # Get config params; create connection dictionary
    connargs = {}
    # config params (auth.ldap.*)
    params = {
        "mandatory": [
            "uri",
            "server",
            "port",
            "starttls",
            "tls",
            "no_verify",
            "anonymous",
            "accountattributename",
            "activedirectory",
        ],
        "additional": [
            "binddn",
            "bindpw",
            "filter",
            "groupclass",
            "auth_by_group_membership_only",
        ],
    }

    paramvalues = {}

    for param in params["mandatory"]:
        paramvalues[param] = _config(param, opts=opts)

    for param in params["additional"]:
        paramvalues[param] = _config(param, mandatory=False, opts=opts)

    paramvalues["anonymous"] = anonymous

    # Only add binddn/bindpw to the connargs when they're set, as they're not
    # mandatory for initializing the LDAP object, but if they're provided
    # initially, a bind attempt will be done during the initialization to
    # validate them
    if paramvalues["binddn"]:
        connargs["binddn"] = paramvalues["binddn"]
        if paramvalues["bindpw"]:
            params["mandatory"].append("bindpw")

    for name in params["mandatory"]:
        connargs[name] = paramvalues[name]

    if not paramvalues["anonymous"]:
        if paramvalues["binddn"] and paramvalues["bindpw"]:
            # search for the user's DN to be used for the actual authentication
            return _LDAPConnection(**connargs).ldap
    return None


# Preserve the LDAP referral handling in one bind operation.
# pylint: disable-next=too-many-branches
def _bind(username, anonymous=False, opts=None):
    """Validate the LDAP bind and username search.

    Args:
        username: Username used to render the bind DN and search filter.
        anonymous: Whether to skip authenticated binding.
        opts: Optional explicit master configuration.

    Returns:
        bool: Whether binding and any configured username lookup succeed.

    Raises:
        SaltInvocationError: If mandatory LDAP configuration is missing.
        CommandExecutionError: If the LDAP connection cannot bind.
        Exception: Propagates LDAP search failures.
    """
    # Get config params; create connection dictionary
    basedn = _config("basedn", opts=opts)
    scope = _config("scope", opts=opts)
    connargs = {}
    # config params (auth.ldap.*)
    params = {
        "mandatory": [
            "uri",
            "server",
            "port",
            "starttls",
            "tls",
            "no_verify",
            "anonymous",
            "accountattributename",
            "activedirectory",
        ],
        "additional": [
            "binddn",
            "bindpw",
            "filter",
            "groupclass",
            "auth_by_group_membership_only",
        ],
    }

    paramvalues = {}

    for param in params["mandatory"]:
        paramvalues[param] = _config(param, opts=opts)

    for param in params["additional"]:
        paramvalues[param] = _config(param, mandatory=False, opts=opts)

    paramvalues["anonymous"] = anonymous
    if paramvalues["binddn"]:
        # the binddn can also be composited, e.g.
        #   - {{ username }}@domain.com
        #   - cn={{ username }},ou=users,dc=company,dc=tld
        # so make sure to render it first before using it
        paramvalues["binddn"] = _render_template(paramvalues["binddn"], username)
        paramvalues["binddn"] = LDAP_FILTER.escape_filter_chars(paramvalues["binddn"])

    if paramvalues["filter"]:
        escaped_username = LDAP_FILTER.escape_filter_chars(username)
        paramvalues["filter"] = _render_template(
            paramvalues["filter"], escaped_username
        )

    # Only add binddn/bindpw to the connargs when they're set, as they're not
    # mandatory for initializing the LDAP object, but if they're provided
    # initially, a bind attempt will be done during the initialization to
    # validate them
    if paramvalues["binddn"]:
        connargs["binddn"] = paramvalues["binddn"]
        if paramvalues["bindpw"]:
            params["mandatory"].append("bindpw")

    for name in params["mandatory"]:
        connargs[name] = paramvalues[name]

    if not paramvalues["anonymous"]:
        if paramvalues["binddn"] and paramvalues["bindpw"]:
            # search for the user's DN to be used for the actual authentication
            _ldap = _LDAPConnection(**connargs).ldap
            log.debug(
                "Running LDAP user dn search with filter:%s, dn:%s, scope:%s",
                paramvalues["filter"],
                basedn,
                scope,
            )
            result = _ldap.search_s(basedn, int(scope), paramvalues["filter"])
            if not result:
                log.warning("Unable to find user %s", username)
                return False
            if len(result) > 1:
                # Active Directory returns something odd.  Though we do not
                # chase referrals (LDAP.set_option(LDAP.OPT_REFERRALS, 0) above)
                # it still appears to return several entries for other potential
                # sources for a match.  All these sources have None for the
                # CN (ldap array return items are tuples: (cn, ldap entry))
                # But the actual CNs are at the front of the list.
                # So with some list comprehension magic, extract the first tuple
                # entry from all the results, create a list from those,
                # and count the ones that are not None.  If that total is more than one
                # we need to error out because the ldap filter isn't narrow enough.
                cns = [tup[0] for tup in result]
                total_not_none = sum(1 for c in cns if c is not None)
                if total_not_none > 1:
                    log.error(
                        "LDAP lookup found multiple results for user %s", username
                    )
                    return False
                if total_not_none == 0:
                    log.error(
                        "LDAP lookup--unable to find CN matching user %s", username
                    )
                    return False
    return True


def _ldap_user(username):
    """
    Simple LDAP auth
    """
    if not HAS_LDAP:
        log.error("LDAP authentication requires python-ldap module")
        return False

    bind = None

    # If bind credentials are configured, verify that we receive a valid bind
    if _config("binddn", mandatory=False) and _config("bindpw", mandatory=False):
        search_bind = _bind_for_search(anonymous=_config("anonymous", mandatory=False))

        # If username & password are not None, attempt to verify they are valid
        if search_bind and username:
            bind = _bind(
                username,
                anonymous=_config("auth_by_group_membership_only", mandatory=False)
                and _config("anonymous", mandatory=False),
            )
    else:
        bind = _bind(
            username,
            anonymous=_config("auth_by_group_membership_only", mandatory=False)
            and _config("anonymous", mandatory=False),
        )

    if bind:
        log.debug("LDAP authentication successful")
        return bind

    log.error("LDAP _bind authentication FAILED")
    return False


@contextmanager
# This adapter supports the three existing database backends.
# pylint: disable-next=too-many-branches
def _get_serv():
    """Yield a database cursor for the configured authentication backend.

    Yields:
        object: Cursor from MySQL, PostgreSQL, or the shared PostgreSQL pool.

    Raises:
        SaltMasterError: If the configured backend cannot provide a connection.
        Exception: Propagates database cursor operation failures.
    """
    _options = _get_options()

    log.debug("Generating new DB connection pool")
    if HAS_MYSQL:
        try:
            # An empty ssl_options dictionary passed to MySQLdb.connect will
            # effectively connect w/o SSL.
            ssl_options = {}
            if _options.get("ssl_ca"):
                ssl_options["ca"] = _options.get("ssl_ca")
            if _options.get("ssl_cert"):
                ssl_options["cert"] = _options.get("ssl_cert")
            if _options.get("ssl_key"):
                ssl_options["key"] = _options.get("ssl_key")
            conn = MySQLdb.connect(
                host=_options.get("host"),
                user=_options.get("user"),
                passwd=_options.get("pass"),
                db=_options.get("db"),
                port=_options.get("port"),
                ssl=ssl_options,
            )

        except MySQLdb.connections.OperationalError as exc:
            raise SaltMasterError(
                f"MySQL returner could not connect to database: {exc}"
            ) from exc

        cursor = conn.cursor()

        try:
            yield cursor
        except MySQLdb.DatabaseError as err:
            error = err.args
            sys.stderr.write(str(error))
            raise err
    else:
        if _using_pg_pool():
            if not HAS_PG_POOL or PG_POOL_UTIL is None:
                raise SaltMasterError("pg_pool utility module is unavailable")
            try:
                pool_name = PG_POOL_UTIL.init_pool_from_master(
                    application_name="salt-auth-agartha"
                )
                with PG_POOL_UTIL.get_cursor(pool_name=pool_name) as cursor:
                    yield cursor
                return
            except Exception as exc:  # pylint: disable=broad-except
                raise SaltMasterError(
                    f"pg_pool returner could not connect to database: {exc}"
                ) from exc

        try:
            conn = psycopg2.connect(
                host=_options.get("host"),
                user=_options.get("user"),
                password=_options.get("passwd"),
                dbname=_options.get("db"),
                port=_options.get("port"),
            )

        except psycopg2.OperationalError as exc:
            raise SaltMasterError(
                f"postgres returner could not connect to database: {exc}"
            ) from exc

        cursor = conn.cursor()

        try:
            yield cursor
        except psycopg2.DatabaseError as err:
            error = err.args
            sys.stderr.write(str(error))
            raise err
        finally:
            conn.close()


def groups(username, **kwargs):
    """Return the LDAP groups of a user and the groups from teams in Agartha.

    Agartha's superusers can give a team the permissions of groups in external_auth whose names
    start with "agartha/". Without such groups, only LDAP counts:

    .. code-block:: yaml

        external_auth:
          agartha:
            'agartha/web-restarts%':
              - 'web*':
                - service.restart

    Args:
        username: Username whose groups should be retrieved.
        **kwargs: Salt authentication metadata, including the optional show_jid flag.

    Returns:
        list: Group names. Only those from LDAP when the teams cannot be read.
    """
    group_list = []
    for group in _ldap_groups(username, **kwargs) or []:
        # The directory must not decide who is in the groups of Agartha.
        if group.lower().startswith(TEAM_PREFIX):
            log.warning("Ignoring the LDAP group %s of user %s", group, username)
        else:
            group_list.append(group)
    return group_list + _team_groups(username, group_list)


def _team_groups(username, ldap_groups):
    """Return the groups in external_auth that a user gets through teams.

    Args:
        username: Username whose teams should be read.
        ldap_groups: Names of the LDAP groups that the user is in now.

    Returns:
        list: Configured group names, or an empty list when the lookup fails.
    """
    configured = {
        name.rstrip("%")
        for name in __opts__.get("external_auth", {}).get(__virtualname__) or {}
        if name.startswith(TEAM_PREFIX) and name.endswith("%")
    }
    if not configured:
        return []

    # Agartha knows the LDAP groups from the last sign-in there, so those that the user has left
    # since then don't count.
    current = [group.lower() for group in ldap_groups]
    sql = """
        SELECT DISTINCT s.name
        FROM team_salt_groups s
        INNER JOIN auth_user u ON u.username = %s AND u.is_active
        WHERE s.team_id IN (SELECT m.team_id FROM team_members m WHERE m.user_id = u.id)
        OR s.team_id IN (
            SELECT g.team_id
            FROM team_groups g
            INNER JOIN directory_groups d ON g.match IN (d.dn, d.cn)
            WHERE d.user_id = u.id AND d.cn = ANY(%s)
        );
    """
    try:
        with _get_serv() as cur:
            cur.execute(sql, (username, current))
            found = {row[0] for row in cur.fetchall()}
    except Exception as exc:  # pylint: disable=broad-except
        # Users keep what they have through LDAP.
        log.error("Could not read the teams of user %s from Agartha: %s", username, exc)
        return []
    log.debug("User %s is in groups of Agartha: %s", username, found)
    return sorted(found & configured)


# Keep directory-specific group membership rules together.
# pylint: disable-next=too-many-branches,too-many-locals,too-many-statements
def _ldap_groups(username, **kwargs):
    """Look up group memberships using the configured LDAP directory rules.

    Args:
        username: Username whose group memberships should be retrieved.
        **kwargs: Salt authentication metadata, including the optional show_jid flag.

    Returns:
        list: Group names, or an empty list when lookup or validation fails.

    Raises:
        SaltInvocationError: If mandatory LDAP configuration is missing.
        CommandExecutionError: If the LDAP connection cannot bind.
        Exception: Propagates uncaught directory search or result decoding failures.
    """
    group_list = []

    # If bind credentials are configured, use them instead of user's
    if _config("binddn", mandatory=False) and _config("bindpw", mandatory=False):
        bind = _bind_for_search(anonymous=_config("anonymous", mandatory=False))
    else:
        bind = _bind(
            username,
            anonymous=_config("auth_by_group_membership_only", mandatory=False)
            and _config("anonymous", mandatory=False),
        )

    if bind is True:
        # Without bind credentials there is no connection to search with.
        raise SaltInvocationError(
            "auth.ldap.binddn and auth.ldap.bindpw are required in the master config"
        )

    if bind:
        log.debug("ldap bind to determine group membership succeeded!")

        if _config("activedirectory"):
            try:
                get_user_dn_search = (
                    f"(&({_config('accountattributename')}={username})"
                    f"(objectClass={_config('persontype')}))"
                )
                user_dn_results = bind.search_s(
                    _config("basedn"),
                    LDAP.SCOPE_SUBTREE,
                    get_user_dn_search,
                    ["distinguishedName"],
                )
            except Exception as e:  # pylint: disable=broad-except
                log.error("Exception thrown while looking up user DN in AD: %s", e)
                return group_list
            if not user_dn_results:
                log.error("Could not get distinguished name for user %s", username)
                return group_list
            # LDAP results are always tuples.  First entry in the tuple is the DN
            dn = LDAP_FILTER.escape_filter_chars(user_dn_results[0][0])
            ldap_search_string = (
                f"(&(member={dn})(objectClass={_config('groupclass')}))"
            )
            log.debug("Running LDAP group membership search: %s", ldap_search_string)
            try:
                search_results = bind.search_s(
                    _config("basedn"),
                    LDAP.SCOPE_SUBTREE,
                    ldap_search_string,
                    [
                        salt.utils.stringutils.to_str(_config("accountattributename")),
                        "cn",
                    ],
                )
            except Exception as e:  # pylint: disable=broad-except
                log.error(
                    "Exception thrown while retrieving group membership in AD: %s", e
                )
                return group_list
            for _, entry in search_results:
                if "cn" in entry:
                    group_list.append(salt.utils.stringutils.to_unicode(entry["cn"][0]))
            log.debug("User %s is a member of groups: %s", username, group_list)

        elif _config("freeipa"):
            escaped_username = LDAP_FILTER.escape_filter_chars(username)
            search_base = _config("group_basedn")
            search_string = _render_template(_config("group_filter"), escaped_username)
            search_results = bind.search_s(
                search_base,
                LDAP.SCOPE_SUBTREE,
                search_string,
                [
                    salt.utils.stringutils.to_str(_config("accountattributename")),
                    salt.utils.stringutils.to_str(_config("groupattribute")),
                    "cn",
                ],
            )

            for entry, result in search_results:
                for user in itertools.chain(
                    result.get(_config("accountattributename"), []),
                    result.get(_config("groupattribute"), []),
                ):
                    if (
                        username
                        == salt.utils.stringutils.to_unicode(user)
                        .split(",")[0]
                        .split("=")[-1]
                    ):
                        group_list.append(entry.split(",")[0].split("=")[-1])

            log.debug("User %s is a member of groups: %s", username, group_list)

            if not _ldap_user(username):
                log.error("LDAP username and password do not match")
                return []
        else:
            if _config("groupou"):
                search_base = f"ou={_config('groupou')},{_config('basedn')}"
            else:
                search_base = f"{_config('basedn')}"
            search_string = (
                f"(&({_config('accountattributename')}={username})"
                f"(objectClass={_config('groupclass')}))"
            )
            search_results = bind.search_s(
                search_base,
                LDAP.SCOPE_SUBTREE,
                search_string,
                [
                    salt.utils.stringutils.to_str(_config("accountattributename")),
                    "cn",
                    salt.utils.stringutils.to_str(_config("groupattribute")),
                ],
            )
            for _, entry in search_results:
                if username in salt.utils.data.decode(
                    entry[_config("accountattributename")]
                ):
                    group_list.append(salt.utils.stringutils.to_unicode(entry["cn"][0]))
            for user, entry in search_results:
                if (
                    username
                    == salt.utils.stringutils.to_unicode(user)
                    .split(",")[0]
                    .split("=")[-1]
                ):
                    for group in salt.utils.data.decode(
                        entry[_config("groupattribute")]
                    ):
                        group_list.append(
                            salt.utils.stringutils.to_unicode(group)
                            .split(",")[0]
                            .split("=")[-1]
                        )
            log.debug("User %s is a member of groups: %s", username, group_list)

            # Only test user auth on first call for job.
            # 'show_jid' only exists on first payload so we can use that for the conditional.
            if "show_jid" in kwargs and not _bind(
                username,
                anonymous=_config("auth_by_group_membership_only", mandatory=False)
                and _config("anonymous", mandatory=False),
            ):
                log.error("LDAP username and password do not match")
                return []
    else:
        log.error("ldap bind to determine group membership FAILED!")

    return group_list


def process_acl(auth_list, opts=None):
    """
    Query LDAP, retrieve list of minion_ids from an OU or other search.
    For each minion_id returned from the LDAP search, copy the perms
    matchers into the auth dictionary
    :param auth_list:
    :param opts: __opts__ for when __opts__ is not injected
    :return: Modified auth list.
    """
    ou_names = []
    for item in auth_list:
        if isinstance(item, str):
            continue
        ou_names.extend(
            [
                potential_ou
                for potential_ou in item.keys()
                if potential_ou.startswith("ldap(")
            ]
        )
    if ou_names:
        auth_list = __expand_ldap_entries(auth_list, opts)
    return auth_list


# Nested LDAP ACLs mirror the external_auth configuration tree.
# pylint: disable-next=too-many-nested-blocks
def __expand_ldap_entries(entries, opts=None):
    """Expand LDAP computer searches in external authentication ACL entries.

    Args:
        entries: Authentication ACL entries containing optional ldap(...) searches.
        opts: Master options used for LDAP searches and domain suffix stripping.

    Returns:
        list: ACL entries with LDAP search targets expanded into minion IDs.

    Raises:
        SaltInvocationError: If mandatory LDAP configuration is missing.
        CommandExecutionError: If the LDAP search connection cannot bind.
        Exception: Propagates unhandled LDAP or ACL expansion failures.
    """
    bind = _bind_for_search(opts=opts)
    acl_tree = []
    # Nested searches follow the configured LDAP ACL tree.
    # pylint: disable=too-many-nested-blocks
    for user_or_group_dict in entries:
        if not isinstance(user_or_group_dict, dict):
            acl_tree.append(user_or_group_dict)
            continue
        for minion_or_ou, matchers in user_or_group_dict.items():
            permissions = matchers
            retrieved_minion_ids = []
            if minion_or_ou.startswith("ldap("):
                search_base = minion_or_ou.lstrip("ldap(").rstrip(")")

                search_string = "(objectClass=computer)"
                try:
                    search_results = bind.search_s(
                        search_base, LDAP.SCOPE_SUBTREE, search_string, ["cn"]
                    )
                    for ldap_match in search_results:
                        try:
                            minion_id = ldap_match[1]["cn"][0].lower()
                            # Some LDAP/AD trees only have the FQDN of machines
                            # in their computer lists.  auth.minion_stripdomains
                            # lets a user strip off configured domain names
                            # and arrive at the basic minion_id
                            if opts.get("auth.ldap.minion_stripdomains", None):
                                for domain in opts["auth.ldap.minion_stripdomains"]:
                                    if minion_id.endswith(domain):
                                        minion_id = minion_id[: -len(domain)]
                                        break
                            retrieved_minion_ids.append(minion_id)
                        except TypeError:
                            # TypeError here just means that one of the returned
                            # entries didn't match the format we expected
                            # from LDAP.
                            pass

                    for minion_id in retrieved_minion_ids:
                        acl_tree.append({minion_id: permissions})
                    log.trace("Expanded acl_tree is: %s", acl_tree)
                except LDAP.NO_SUCH_OBJECT:
                    pass
            else:
                acl_tree.append({minion_or_ou: matchers})

    log.trace("__expand_ldap_entries: %s", acl_tree)
    return acl_tree


def auth(username, password):
    """
    Authenticate using a MySQL/Postgres user table
    """
    log.info("Authenticating %s", username)
    if str(password):
        with _get_serv() as cur:
            sql = """
                SELECT a.is_active, a.is_superuser
                FROM user_settings c
                INNER JOIN auth_user a ON c.user_id = a.id
                WHERE a.username = %s AND a.is_active
                AND c.token = crypt(%s, c.token);
            """
            cur.execute(sql, (username, password))

            result = cur.fetchone()
            if result:
                log.debug("Agartha authentication successful.")
                is_active, is_superuser = result
                if not is_active:
                    log.debug("User failed is_active check.")
                    return False
                if is_superuser:
                    log.debug(
                        "User is_active and is_superuser. Skipping ldap authorization."
                    )
                    return True
                log.debug("Attempting ldap authorization.")
                return _ldap_user(username)
            log.debug("Agartha authentication failed.")
    return False
