"""
Agartha credentials for playbooks.

Gives each minion the credentials that Agartha delivers for a playbook run on it, under the
``agartha_credentials`` key, and nothing to other minions. Agartha writes them to files with
``file.managed contents_pillar=...`` and deletes the delivery right after, so they don't stay in
the pillar, and are never in a job, return or event.

Uses the database connection settings of the pgupsert returner, which point at Agartha's database.

.. code-block:: yaml

    ext_pillar:
      - agartha: {}

Salt keeps the pillar of each minion in its cache. The pgjsonb cache module of Agartha leaves
``agartha_credentials`` out; with another cache module, the credentials stay in the cache of the
master until the next pillar refresh, which Agartha starts right after the delivery.

:depends: psycopg2
"""

import json
import logging

try:
    import psycopg2

    HAS_POSTGRES = True
except ImportError:
    HAS_POSTGRES = False

log = logging.getLogger(__name__)

__virtualname__ = "agartha"

KEY = "agartha_credentials"


def __virtual__():
    if HAS_POSTGRES:
        return __virtualname__
    return False, "The agartha ext_pillar needs psycopg2"


def _option(name, default):
    return __opts__.get("returner.pgupsert." + name, default)


def ext_pillar(minion_id, pillar, *args, **kwargs):  # pylint: disable=unused-argument
    """
    Return the credentials that are waiting for this minion.
    """
    try:
        connection = psycopg2.connect(
            host=_option("host", "salt"),
            port=int(_option("port", 5432)),
            user=_option("user", "salt"),
            password=_option("passwd", "salt"),
            dbname=_option("db", "salt"),
        )
    except psycopg2.Error as error:
        log.error("agartha ext_pillar can't connect to the database: %s", error)
        return {}
    try:
        with connection, connection.cursor() as cursor:
            cursor.execute(
                "SELECT id, payload FROM credential_deliveries"
                " WHERE expires_at > now() AND minions @> %s::jsonb",
                (json.dumps([minion_id]),),
            )
            deliveries = {delivery: payload for delivery, payload in cursor.fetchall()}
    except psycopg2.Error as error:
        # Before Agartha created the table, or without access to it.
        log.debug("agartha ext_pillar found no deliveries: %s", error)
        return {}
    finally:
        connection.close()
    return {KEY: deliveries} if deliveries else {}
