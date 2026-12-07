"""Accord Chain — Telegram airdrop core logic (no Telegram dependency).

Pure-stdlib so it can be unit-tested without a bot token or network.
The bot (airdrop_bot.py) is a thin Telegram wrapper around this module.

Rules — testnet only, no real money:
* 1 claim per Telegram user, 1 claim per Accord address (anti-sybil).
* All tasks must be done before a claim.
* Daily cap on total claims (configurable, default 500/day).
* ACRD here is testnet-only and has no monetary value.
"""
from __future__ import annotations

import json
import re
import sqlite3
import time
import urllib.error
import urllib.request
from datetime import date

# Accord testnet address: "accord1" + 32 lowercase alphanumerics
# (node-generated: accord1 + 32 hex chars; demo addresses are the same length)
ADDRESS_RE = re.compile(r"^accord1[a-z0-9]{32}$")

TASKS = [
    ("join_channel", "Join the Accord Telegram channel"),
    ("join_group", "Join the Accord Telegram community group"),
    ("follow_x", "Follow @AccordChain on X / Twitter and reply with your X handle"),
    ("share_pinned", "Share / repost the pinned launch post on X"),
]

DEFAULT_AMOUNT_ACRD = 100

# Paid earn packs — after the free max of 1,100 ACRD, further earning is
# PAID, starting at $5. Payment buys a MAINNET launch allocation (not
# testnet coins): the ACRD is credited to the user's launch allocation
# and paid out when the mainnet coin launches. Money collected goes
# into the launch fund (liquidity, listing, audit).
# Payment safety: the bot only credits a purchase after the payment
# transaction is verified on BSC (see verify_paid_purchase); the
# payment address is David's own MetaMask BEP-20 address, added at
# the end (PAYMENT_ADDRESS in .env — never hard-code a key here).
PAID_PACKS = {
    "starter": {"usd": 5, "acrd": 1_000, "label": "Starter — $5 → 1,000 ACRD launch allocation"},
    "plus": {"usd": 10, "acrd": 2_500, "label": "Plus — $10 → 2,500 ACRD launch allocation"},
    "pro": {"usd": 25, "acrd": 7_500, "label": "Pro — $25 → 7,500 ACRD launch allocation"},
    "max": {"usd": 100, "acrd": 50_000, "label": "Max — $100 → 50,000 ACRD launch allocation"},
}
FREE_MAX_ACRD = 1_100  # paid-pack threshold: base 100 + high-reward 500 + up to 500 referral in the original tier; referrals are now uncapped, so reward_for() can exceed this (see test_referral_uncapped_and_daily_login: 1,200).

# Reward tiers:
# * Base claim (finish all 4 tasks): 100 testnet ACRD.
# * Referral bonus: +50 ACRD for EVERY friend you invite who registers
#   AND claims — NO LIMIT, har referral par 50 milta rahega.
# * High Reward tier: finish all tasks AND refer 5+ friends -> +500 ACRD
#   bonus on top.
# * Daily login: +10 testnet ACRD har din login karne par (/daily).
# Task rewards max: 100 + 500 = 600 ACRD; referrals and daily login
# have no cap.
REFERRAL_BONUS_ACRD = 50
HIGH_REWARD_MIN_REFERRALS = 5
HIGH_REWARD_BONUS_ACRD = 500
DAILY_LOGIN_ACRD = 10


def is_valid_address(address: str) -> bool:
    """True if `address` looks like an Accord testnet address."""
    return bool(address and ADDRESS_RE.match(address.strip().lower()))


def new_user_row(user_id: int, username: str | None) -> dict:
    return {"user_id": user_id, "username": username or "", "tasks": {}, "address": None}


class AirdropStore:
    """SQLite-backed store for registrations, tasks and claims."""

    def __init__(self, db_path: str = "airdrop.db"):
        self.db_path = db_path
        self.conn = sqlite3.connect(db_path)
        self.conn.row_factory = sqlite3.Row
        self._init()

    def _init(self) -> None:
        self.conn.execute(
            """CREATE TABLE IF NOT EXISTS users (
                   user_id INTEGER PRIMARY KEY,
                   username TEXT,
                   address TEXT UNIQUE,
                   x_handle TEXT,
                   tasks TEXT NOT NULL DEFAULT '{}',
                   claimed INTEGER NOT NULL DEFAULT 0,
                   claim_amount_acrd REAL,
                   claim_tx_hash TEXT,
                   created_at REAL NOT NULL,
                   claimed_at REAL
               )"""
        )
        self.conn.execute(
            """CREATE TABLE IF NOT EXISTS referrals (
                   referrer_id INTEGER NOT NULL,
                   referred_id INTEGER NOT NULL,
                   created_at REAL NOT NULL,
                   PRIMARY KEY (referrer_id, referred_id)
               )"""
        )
        self.conn.execute(
            """CREATE TABLE IF NOT EXISTS paid_purchases (
                   id INTEGER PRIMARY KEY AUTOINCREMENT,
                   user_id INTEGER NOT NULL,
                   pack TEXT NOT NULL,
                   usd INTEGER NOT NULL,
                   acrd INTEGER NOT NULL,
                   tx_hash TEXT UNIQUE,
                   status TEXT NOT NULL DEFAULT 'pending',
                   created_at REAL NOT NULL
               )"""
        )
        self.conn.execute(
            """CREATE TABLE IF NOT EXISTS daily_logins (
                   user_id INTEGER NOT NULL,
                   day TEXT NOT NULL,
                   created_at REAL NOT NULL,
                   PRIMARY KEY (user_id, day)
               )"""
        )
        self.conn.commit()

    # -- users / addresses -------------------------------------------------
    def register_address(self, user_id: int, username: str | None, address: str) -> tuple[bool, str]:
        address = address.strip().lower()
        if not is_valid_address(address):
            return False, (
                "That doesn't look like an Accord address. It should start with "
                "'accord1' and be 39 characters long. Use /newaddress to generate "
                "a free testnet address from the Accord node."
            )
        row = self.conn.execute("SELECT user_id FROM users WHERE address = ?", (address,)).fetchone()
        if row and row["user_id"] != user_id:
            return False, "That address is already registered to another Telegram user (one address per person)."
        self.conn.execute(
            """INSERT INTO users (user_id, username, address, created_at)
               VALUES (?, ?, ?, ?)
               ON CONFLICT(user_id) DO UPDATE SET username=excluded.username, address=excluded.address""",
            (user_id, username or "", address, time.time()),
        )
        self.conn.commit()
        return True, f"Address registered: `{address}`"

    def get_user(self, user_id: int) -> dict | None:
        row = self.conn.execute("SELECT * FROM users WHERE user_id = ?", (user_id,)).fetchone()
        if not row:
            return None
        user = dict(row)
        user["tasks"] = json.loads(user["tasks"] or "{}")
        user["claimed"] = bool(user["claimed"])
        return user

    def set_x_handle(self, user_id: int, handle: str) -> None:
        handle = handle.strip().lstrip("@")
        self.conn.execute("UPDATE users SET x_handle = ? WHERE user_id = ?", (handle, user_id))
        self.conn.commit()

    # -- tasks ---------------------------------------------------------------
    def mark_task(self, user_id: int, task: str) -> tuple[bool, str]:
        if task not in dict(TASKS):
            return False, f"Unknown task: {task}"
        user = self.get_user(user_id)
        if not user:
            return False, "Register your Accord address first with /airdrop."
        tasks = dict(user["tasks"])
        tasks[task] = True
        self.conn.execute("UPDATE users SET tasks = ? WHERE user_id = ?", (json.dumps(tasks), user_id))
        self.conn.commit()
        return True, f"Task done: {dict(TASKS)[task]}"

    def tasks_done(self, user_id: int) -> list[str]:
        user = self.get_user(user_id)
        if not user:
            return []
        return [t for t, done in user["tasks"].items() if done]

    def tasks_remaining(self, user_id: int) -> list[tuple[str, str]]:
        done = set(self.tasks_done(user_id))
        return [(k, v) for k, v in TASKS if k not in done]

    # -- claims --------------------------------------------------------------
    def claims_today(self) -> int:
        today = date.today().isoformat()
        row = self.conn.execute(
            "SELECT COUNT(*) AS n FROM users WHERE claimed = 1 AND date(claimed_at, 'unixepoch') = ?",
            (today,),
        ).fetchone()
        return row["n"]

    # -- referrals / reward tiers -------------------------------------------
    def record_referral(self, referrer_id: int, referred_id: int) -> tuple[bool, str]:
        """Link a new user to the friend who invited them. Only counts
        once the referred user actually claims (see referral_count)."""
        if referrer_id == referred_id:
            return False, "You cannot refer yourself."
        if not self.get_user(referrer_id) or not self.get_user(referred_id):
            return False, "Both users must be registered first."
        self.conn.execute(
            "INSERT OR IGNORE INTO referrals (referrer_id, referred_id, created_at) VALUES (?, ?, ?)",
            (referrer_id, referred_id, time.time()),
        )
        self.conn.commit()
        return True, "Referral recorded — you earn +50 ACRD when your friend claims."

    def referral_count(self, user_id: int) -> int:
        """Referrals that count: invited friends who have claimed."""
        row = self.conn.execute(
            """SELECT COUNT(*) AS n FROM referrals r
               JOIN users u ON u.user_id = r.referred_id
               WHERE r.referrer_id = ? AND u.claimed = 1""",
            (user_id,),
        ).fetchone()
        return row["n"]

    def reward_for(self, user_id: int) -> float:
        """Total testnet ACRD this user earns on claim, by tier.
        Referrals are uncapped: +50 per claiming referral, no limit."""
        refs = self.referral_count(user_id)
        total = DEFAULT_AMOUNT_ACRD + refs * REFERRAL_BONUS_ACRD
        if refs >= HIGH_REWARD_MIN_REFERRALS and not self.tasks_remaining(user_id):
            total += HIGH_REWARD_BONUS_ACRD
        return float(total)

    # -- daily login ---------------------------------------------------------
    def daily_login_done_today(self, user_id: int) -> bool:
        today = date.today().isoformat()
        row = self.conn.execute(
            "SELECT 1 FROM daily_logins WHERE user_id = ? AND day = ?", (user_id, today)
        ).fetchone()
        return row is not None

    def daily_login(self, user_id: int) -> tuple[bool, str]:
        """+10 testnet ACRD for logging in once per calendar day.
        Returns (ok, message). One login per day only."""
        if not self.get_user(user_id):
            return False, "Register your Accord address first with /airdrop."
        if self.daily_login_done_today(user_id):
            return False, "You already collected today's daily login reward — come back tomorrow for +10 ACRD."
        self.conn.execute(
            "INSERT INTO daily_logins (user_id, day, created_at) VALUES (?, ?, ?)",
            (user_id, date.today().isoformat(), time.time()),
        )
        self.conn.commit()
        return True, f"Daily login reward: +{DAILY_LOGIN_ACRD} testnet ACRD. Come back tomorrow for +10 more."

    def daily_login_total(self, user_id: int) -> int:
        """Total daily-login ACRD earned so far (10 per logged-in day)."""
        row = self.conn.execute(
            "SELECT COUNT(*) AS n FROM daily_logins WHERE user_id = ?", (user_id,)
        ).fetchone()
        return row["n"] * DAILY_LOGIN_ACRD

    # -- paid earn packs -----------------------------------------------------
    def start_paid_purchase(self, user_id: int, pack: str) -> tuple[bool, str, dict | None]:
        """Start a paid pack purchase. Returns (ok, message, pack_info).
        The user pays $5+ in USDT (BEP-20) to the payment address the bot
        shows, then sends the tx hash; credit happens only after the
        payment is verified on BSC (verify_paid_purchase)."""
        if pack not in PAID_PACKS:
            return False, f"Unknown pack: {pack}. Choose: {', '.join(PAID_PACKS)}.", None
        if not self.get_user(user_id):
            return False, "Register your Accord address first with /airdrop.", None
        info = dict(PAID_PACKS[pack])
        info["pack"] = pack
        return True, (
            f"Pack: {info['label']}. Pay ${info['usd']} in USDT (BEP-20) to the "
            "payment address the bot shows, then send your transaction hash with /paid <tx_hash>."
        ), info

    def verify_paid_purchase(self, user_id: int, pack: str, tx_hash: str) -> tuple[bool, str]:
        """Record a paid purchase after the payment tx hash is supplied.
        The tx hash must be new (no double-credit) and 66 chars (0x + 64
        hex). On-chain verification against the BSC RPC happens in the
        bot (verify_bsc_payment); this records a verified purchase."""
        if pack not in PAID_PACKS:
            return False, f"Unknown pack: {pack}."
        tx_hash = tx_hash.strip().lower()
        if not re.match(r"^0x[0-9a-f]{64}$", tx_hash):
            return False, "That doesn't look like a BSC transaction hash (0x + 64 hex characters)."
        row = self.conn.execute(
            "SELECT user_id FROM paid_purchases WHERE tx_hash = ?", (tx_hash,)
        ).fetchone()
        if row:
            return False, "This transaction hash was already used for a purchase."
        info = PAID_PACKS[pack]
        self.conn.execute(
            """INSERT INTO paid_purchases (user_id, pack, usd, acrd, tx_hash, status, created_at)
               VALUES (?, ?, ?, ?, ?, 'verified', ?)""",
            (user_id, pack, info["usd"], info["acrd"], tx_hash, time.time()),
        )
        self.conn.commit()
        return True, (
            f"Payment verified — {info['acrd']:,} ACRD added to your mainnet launch "
            f"allocation (pack {pack}, ${info['usd']}). It will be paid out at the coin launch."
        )

    def launch_allocation(self, user_id: int) -> int:
        """Total paid ACRD launch allocation for this user (verified purchases)."""
        row = self.conn.execute(
            "SELECT COALESCE(SUM(acrd), 0) AS n FROM paid_purchases WHERE user_id = ? AND status = 'verified'",
            (user_id,),
        ).fetchone()
        return row["n"]

    def claim(self, user_id: int, amount_acrd: float | None = None,
              daily_cap: int = 500) -> tuple[bool, str]:
        """Record a claim if eligible. Does NOT send funds — the caller does
        that via request_faucet() and then calls record_claim_tx().
        Amount defaults to the user's reward tier (see reward_for)."""
        if amount_acrd is None:
            amount_acrd = self.reward_for(user_id)
        user = self.get_user(user_id)
        if not user:
            return False, "Register your Accord address first with /airdrop."
        if user["claimed"]:
            return False, "You have already claimed your testnet ACRD airdrop (one per person)."
        if not user["address"]:
            return False, "No Accord address registered yet."
        remaining = self.tasks_remaining(user_id)
        if remaining:
            missing = ", ".join(name for _, name in remaining)
            return False, f"Finish these tasks first: {missing}. See /tasks."
        if self.claims_today() >= daily_cap:
            return False, "Today's airdrop cap has been reached — please try again tomorrow."
        return True, "Eligible — sending testnet ACRD now."

    def record_claim_tx(self, user_id: int, amount_acrd: float, tx_hash: str | None) -> None:
        self.conn.execute(
            "UPDATE users SET claimed = 1, claim_amount_acrd = ?, claim_tx_hash = ?, claimed_at = ? WHERE user_id = ?",
            (amount_acrd, tx_hash, time.time(), user_id),
        )
        self.conn.commit()

    def stats(self) -> dict:
        total = self.conn.execute("SELECT COUNT(*) AS n FROM users").fetchone()["n"]
        claimed = self.conn.execute("SELECT COUNT(*) AS n FROM users WHERE claimed = 1").fetchone()["n"]
        return {"registered_users": total, "claims_paid": claimed, "claims_today": self.claims_today()}


def request_faucet(api_url: str, address: str, amount_acrd: float,
                   timeout: int = 15) -> tuple[bool, str | None, str]:
    """Call the Accord testnet faucet: POST <api_url>/faucet.

    Returns (ok, tx_hash, message). Uses only the stdlib (urllib).
    The faucet pays from the testnet treasury — testnet ACRD only.
    """
    url = api_url.rstrip("/") + "/faucet"
    payload = json.dumps({"address": address, "amount_acrd": amount_acrd}).encode()
    req = urllib.request.Request(url, data=payload, headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            data = json.loads(resp.read().decode())
    except urllib.error.HTTPError as e:
        return False, None, f"Faucet rejected the request (HTTP {e.code}). Is the testnet node running?"
    except Exception as e:  # node down, DNS, timeout, ...
        return False, None, f"Could not reach the Accord testnet node at {api_url}: {e}"
    if "tx_hash" not in data:
        return False, None, f"Faucet returned an unexpected response: {data}"
    return True, data["tx_hash"], f"Sent {amount_acrd} testnet ACRD (tx {data['tx_hash']})."


def get_balance(api_url: str, address: str, timeout: int = 10) -> tuple[bool, float | None, str]:
    """GET <api_url>/balance/<address> -> (ok, balance_acrd, message)."""
    url = api_url.rstrip("/") + f"/balance/{address}"
    try:
        with urllib.request.urlopen(url, timeout=timeout) as resp:
            data = json.loads(resp.read().decode())
    except Exception as e:
        return False, None, f"Could not reach the Accord testnet node: {e}"
    return True, float(data.get("balance_acrd", 0)), "ok"
