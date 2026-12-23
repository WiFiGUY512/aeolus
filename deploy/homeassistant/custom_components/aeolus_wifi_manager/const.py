"""Constants of the Aeolus integration."""

from __future__ import annotations

from datetime import timedelta

DOMAIN = "aeolus_wifi_manager"

DEFAULT_PORT = 8443
SCAN_INTERVAL = timedelta(seconds=30)
# While the manager does not answer, it is asked less and less often, up
# to this, and at the usual pace again once it answers.
MAX_INTERVAL = timedelta(minutes=5)
REQUEST_TIMEOUT = 15

# One read of a summary gives this many rows; a larger fleet is read in
# pages, up to this many, and what is beyond is left out and said so.
PAGE = 200
MAX_PAGES = 10

# What a config entry keeps. Never a password: the password is used once,
# to make a token of the account's own, and is not kept.
CONF_ADDRESS = "address"
CONF_ACCOUNT = "account"
CONF_FINGERPRINT = "fingerprint"
CONF_TOKEN = "token"
CONF_TOKEN_ID = "token_id"

# Options. Presence is off unless a person turns it on: which phone is
# home, and when, is theirs to share with Home Assistant or not.
CONF_TRACK_CLIENTS = "track_clients"
CONF_CONSIDER_HOME = "consider_home"
DEFAULT_CONSIDER_HOME = 180  # seconds a client may go unseen and still be home

# The reason the manager's change log keeps beside the token.
TOKEN_REASON = "Home Assistant (read-only integration)"

# The one right this integration needs, and the only one it accepts.
RIGHT_VIEW = "view"

SEVERITIES = ("critical", "warning", "info")
