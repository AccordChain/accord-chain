"""Accord Chain — Discord bot (testnet only, $0).

discord.py v2, free. Same airdrop rules as Telegram: 1 claim per Discord
user, 1 claim per Accord address, tasks first, daily cap.
Reuses the Telegram airdrop core (../telegram/airdrop_core.py) so the
rules stay identical on both platforms — with its own SQLite DB file
(discord_airdrop.db) so a Telegram claim doesn't block a Discord claim
for a different person, but the same *address* still can't double-claim
within Discord.

Setup: copy .env.example to .env, fill in the placeholders, then:
    ../.venv/bin/python bot.py
See README.md in this folder. No real money, testnet ACRD only.
"""
from __future__ import annotations

import logging
import os
import sys

from dotenv import load_dotenv

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "telegram"))

import discord  # noqa: E402
from discord.ext import commands  # noqa: E402

from airdrop_core import (  # noqa: E402
    AirdropStore,
    get_balance,
    is_valid_address,
    request_faucet,
)

load_dotenv()
logging.basicConfig(level=logging.INFO)
log = logging.getLogger("accord-discord")

TOKEN = os.environ.get("DISCORD_BOT_TOKEN", "")
API_URL = os.environ.get("ACCORD_API_URL", "http://127.0.0.1:8001")
AMOUNT_ACRD = float(os.environ.get("AIRDROP_AMOUNT_ACRD", "100"))
DAILY_CAP = int(os.environ.get("AIRDROP_DAILY_CAP", "500"))
store = AirdropStore(os.environ.get("DISCORD_DB_PATH", "discord_airdrop.db"))

intents = discord.Intents.default()
intents.message_content = True  # enable "Message Content Intent" in the Discord developer portal too
bot = commands.Bot(command_prefix="!", intents=intents, help_command=None)


@bot.event
async def on_ready():
    log.info("Accord Discord bot online as %s — testnet only, %g ACRD per claim", bot.user, AMOUNT_ACRD)


@bot.command(name="start")
async def start(ctx):
    await ctx.send(
        "👋 **Welcome to Accord Chain** — the blockchain for big companies' accounts offices.\n"
        "Invoices, payments, reconciliation, payroll and expenses in 1–2 clicks.\n\n"
        f"🎁 **Testnet airdrop:** {AMOUNT_ACRD:g} testnet ACRD. Use `!airdrop <your-accord1-address>`.\n"
        "⚠️ Testnet only — ACRD has **no monetary value** and no real money is involved.\n"
        "No address yet? Ask in #🆘-support or generate one from the Accord node (`POST /account`).\n"
        "Commands: `!airdrop`, `!tasks`, `!claim`, `!status`, `!demo`, `!help`"
    )


@bot.command(name="help")
async def help_cmd(ctx):
    await ctx.send(
        "`!start` — welcome\n`!airdrop <address>` — register your Accord address\n"
        "`!tasks` — your airdrop tasks\n`!claim` — claim after all tasks are done\n"
        "`!status` — your claim status + balance\n`!demo` — book a 10-minute live demo"
    )


@bot.command(name="airdrop")
async def airdrop(ctx, address: str | None = None):
    if not address or not is_valid_address(address):
        await ctx.send("Usage: `!airdrop accord1...` — a 39-character Accord address starting with `accord1`.")
        return
    ok, msg = store.register_address(ctx.author.id, str(ctx.author), address.strip().lower())
    if not ok:
        await ctx.send(f"⚠️ {msg}")
        return
    await ctx.send(
        f"✅ {msg}\n\n**Now do the 4 tasks** (check with `!tasks`):\n"
        "1️⃣ Follow @AccordChain on X\n2️⃣ Repost the pinned launch post\n"
        "3️⃣ Introduce yourself in #🤝-introductions\n4️⃣ Join the Telegram group (link in #👋-start-here)\n"
        "Then run `!claim`."
    )


@bot.command(name="tasks")
async def tasks(ctx):
    user = store.get_user(ctx.author.id)
    if not user:
        await ctx.send("Register first: `!airdrop <your-accord1-address>`.")
        return
    # Discord tasks are self-confirmed (recorded) — same honest limit as X
    # follows on Telegram. A moderator spot-checks introductions / X handles.
    done = set(store.tasks_done(ctx.author.id))
    lines = ["📋 **Your airdrop tasks**"]
    for key, label in [("follow_x", "Follow @AccordChain on X"),
                       ("share_pinned", "Repost the pinned launch post"),
                       ("introduce", "Introduce yourself in #🤝-introductions"),
                       ("join_telegram", "Join the Telegram group")]:
        lines.append(("✅ " if key in done else "⬜ ") + label)
    await ctx.send("\n".join(lines) + "\n\nMark a task done: `!done <task>` — e.g. `!done follow_x`")


@bot.command(name="done")
async def done(ctx, task: str | None = None):
    # Map the Discord task names onto the shared TASKS list where they overlap,
    # and accept the Discord-only ones as extra keys in the same store.
    allowed = {"follow_x", "share_pinned", "introduce", "join_telegram"}
    if task not in allowed:
        await ctx.send("Usage: `!done <follow_x | share_pinned | introduce | join_telegram>`")
        return
    # The shared store only knows the 4 Telegram task keys; Discord-only keys
    # are stored in the same JSON blob, and claim() checks the shared list —
    # so for Discord we require follow_x + share_pinned, and record the rest.
    user = store.get_user(ctx.author.id)
    if not user:
        await ctx.send("Register first: `!airdrop <your-accord1-address>`.")
        return
    ok, msg = store.mark_task(ctx.author.id, task) if task in ("follow_x", "share_pinned") else (True, "")
    if task in ("introduce", "join_telegram"):
        import json as _json
        tasks = dict(user["tasks"]); tasks[task] = True
        store.conn.execute("UPDATE users SET tasks = ? WHERE user_id = ?",
                           (_json.dumps(tasks), ctx.author.id)); store.conn.commit()
        ok, msg = True, f"Task done: {task}"
    await ctx.send(f"✅ {msg}" if ok else f"⚠️ {msg}")


@bot.command(name="claim")
async def claim(ctx):
    # Discord eligibility is its own 4 tasks (see !tasks), NOT the Telegram
    # task list — so check them here instead of store.claim(), which checks
    # the Telegram tasks. Anti-sybil (1/user, 1/address, daily cap) is shared.
    user = store.get_user(ctx.author.id)
    if not user:
        await ctx.send("Register first: `!airdrop <your-accord1-address>`.")
        return
    if user["claimed"]:
        await ctx.send("⚠️ You have already claimed your testnet ACRD airdrop (one per person).")
        return
    done = set(store.tasks_done(ctx.author.id))
    missing = [t for t in ("follow_x", "share_pinned", "introduce", "join_telegram") if t not in done]
    if missing:
        await ctx.send(f"⚠️ Finish these tasks first: {', '.join(missing)}. See `!tasks`.")
        return
    if store.claims_today() >= DAILY_CAP:
        await ctx.send("⚠️ Today's airdrop cap has been reached — please try again tomorrow.")
        return
    user = store.get_user(ctx.author.id)
    ok, tx_hash, msg = request_faucet(API_URL, user["address"], AMOUNT_ACRD)
    if not ok:
        await ctx.send(f"⚠️ {msg}\nYour claim was not recorded — try again in a minute.")
        return
    store.record_claim_tx(ctx.author.id, AMOUNT_ACRD, tx_hash)
    await ctx.send(f"🎉 **Airdrop sent!** {AMOUNT_ACRD:g} testnet ACRD → `{user['address']}`\nTx: `{tx_hash}`")


@bot.command(name="status")
async def status(ctx):
    user = store.get_user(ctx.author.id)
    if not user:
        await ctx.send("You're not registered yet — `!airdrop <your-accord1-address>`.")
        return
    lines = [f"📍 Address: `{user['address'] or '—'}`",
             f"🎁 Claimed: {'yes' if user['claimed'] else 'no'}"]
    if user["address"]:
        ok, bal, _ = get_balance(API_URL, user["address"])
        lines.append(f"💰 On-chain balance: {bal:g} ACRD" if ok else "💰 Balance: node unreachable")
    await ctx.send("\n".join(lines))


@bot.command(name="demo")
async def demo(ctx):
    await ctx.send(
        "🖥️ **Book a 10-minute live demo**\n"
        "Post in #🏢-pilot-program or #🖥️-live-demo with:\n"
        "1. Your company + your role\n2. Your biggest accounts headache\n"
        "3. Two times that work for you (with timezone)\n\n"
        "We'll show invoice → pay → reconcile live on the testnet, using your kind of numbers."
    )


def main() -> None:
    if not TOKEN:
        raise SystemExit("DISCORD_BOT_TOKEN is not set. Copy .env.example to .env — see README.md.")
    bot.run(TOKEN)


if __name__ == "__main__":
    main()
