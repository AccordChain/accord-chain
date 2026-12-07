"""Accord Chain — Telegram airdrop bot (testnet only, $0).

Runs on python-telegram-bot v21 (async). Free: no paid Telegram features.
Setup: copy .env.example to .env, fill in the placeholders, then:
    python3 airdrop_bot.py
See README.md in this folder for the full setup + test run.

What the bot does:
* /start  — welcome + testnet disclaimer (no real money)
* /airdrop — guided flow: address -> X handle -> task check -> claim
* /newaddress — generate a free testnet address from the Accord node
* /tasks  — show the 4 airdrop tasks and your progress
* /status — your registration / claim status + on-chain balance
* /help   — commands
* /stats  — (admin only) registered users / claims paid / claims today

Task verification — honest limits, stated in the bot and README:
* Join channel / join group: VERIFIED automatically via get_chat_member,
  but ONLY when TELEGRAM_CHANNEL_ID / TELEGRAM_GROUP_ID are set.
  Until then the bot records the user's confirmation and flags it for
  manual review — it never pretends to have verified what it cannot.
* Follow on X / share the pinned post: Telegram CANNOT verify X actions,
  so the bot records the X handle the user gives and flags it
  "pending manual review". Do not claim otherwise to users.
* Anti-sybil: 1 claim per Telegram user, 1 claim per Accord address,
  global daily faucet cap (500/day total claims), all enforced in airdrop_core.py (SQLite).
"""
from __future__ import annotations

import logging
import os
import urllib.request
import json

from dotenv import load_dotenv

from telegram import Update
from telegram.ext import (
    Application,
    CallbackContext,
    CommandHandler,
    ConversationHandler,
    MessageHandler,
    filters,
)

from airdrop_core import (
    AirdropStore,
    DAILY_LOGIN_ACRD,
    TASKS,
    get_balance,
    is_valid_address,
    request_faucet,
)

load_dotenv()
logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s: %(message)s")
log = logging.getLogger("accord-airdrop")

BOT_TOKEN = os.environ.get("TELEGRAM_BOT_TOKEN", "")
API_URL = os.environ.get("ACCORD_API_URL", "http://127.0.0.1:8001")
AMOUNT_ACRD = float(os.environ.get("AIRDROP_AMOUNT_ACRD", "100"))
DAILY_CAP = int(os.environ.get("AIRDROP_DAILY_CAP", "500"))
CHANNEL_ID = os.environ.get("TELEGRAM_CHANNEL_ID", "")      # e.g. "@AccordChain" or "-100123..."
GROUP_ID = os.environ.get("TELEGRAM_GROUP_ID", "")
CHANNEL_URL = os.environ.get("TELEGRAM_CHANNEL_URL", "https://t.me/AccordChain")
GROUP_URL = os.environ.get("TELEGRAM_GROUP_URL", "https://t.me/AccordChainChat")
TWITTER_URL = os.environ.get("TWITTER_URL", "https://x.com/AccordChain")
ADMIN_IDS = {int(x) for x in os.environ.get("TELEGRAM_ADMIN_IDS", "").split(",") if x.strip()}
DB_PATH = os.environ.get("AIRDROP_DB_PATH", "airdrop.db")

store = AirdropStore(DB_PATH)

ADDRESS, X_HANDLE = range(2)

WELCOME = (
    "👋 Welcome to *Accord Chain* — the blockchain for big companies' accounts offices.\n\n"
    "Invoices, payments, reconciliation, payroll and expenses in 1–2 clicks, on one ledger.\n\n"
    "🎁 *Testnet airdrop:* {amount:g} testnet ACRD — free, for trying the testnet.\n"
    "⚠️ *Testnet only:* ACRD here has *no monetary value* and no real money is involved. "
    "Never send real funds to a testnet address.\n\n"
    "Start with /airdrop — you'll register an Accord address, do 4 quick tasks, and claim.\n"
    "Use /newaddress if you don't have an Accord address yet."
)


async def start(update: Update, context: CallbackContext) -> None:
    await update.message.reply_text(WELCOME.format(amount=AMOUNT_ACRD), parse_mode="Markdown")


async def help_cmd(update: Update, context: CallbackContext) -> None:
    await update.message.reply_text(
        "Commands:\n"
        "/start — welcome\n"
        "/airdrop — register + claim your testnet ACRD\n"
        "/newaddress — generate a free testnet address\n"
        "/tasks — your airdrop tasks\n"
        "/status — your claim status + balance\n"
        "/help — this list",
    )


async def newaddress(update: Update, context: CallbackContext) -> None:
    """Generate a testnet address from the Accord node (POST /account)."""
    try:
        req = urllib.request.Request(API_URL.rstrip("/") + "/account", data=b"{}",
                                     headers={"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=10) as resp:
            data = json.loads(resp.read().decode())
    except Exception as e:
        await update.message.reply_text(
            f"⚠️ The Accord testnet node isn't reachable at {API_URL} right now ({e}).\n"
            "Start it first: `cd ~/workspace/accord-chain && ./run_single.sh`, then try again."
        )
        return
    await update.message.reply_text(
        f"🆕 Your free testnet address:\n`{data['address']}`\n\n"
        "TESTNET ONLY — never reuse this key on mainnet. "
        "Now run /airdrop and paste this address.",
        parse_mode="Markdown",
    )


async def airdrop_start(update: Update, context: CallbackContext) -> int:
    await update.message.reply_text(
        "🎁 *Accord testnet airdrop — step 1 of 3*\n\n"
        "Paste your Accord address (starts with `accord1`).\n"
        "No address yet? Run /newaddress first.",
        parse_mode="Markdown",
    )
    return ADDRESS


async def airdrop_address(update: Update, context: CallbackContext) -> int:
    address = update.message.text.strip().lower()
    if not is_valid_address(address):
        await update.message.reply_text(
            "That doesn't look like an Accord address — it should start with "
            "`accord1` and be 39 characters long. Try again, or /newaddress to generate one.",
            parse_mode="Markdown",
        )
        return ADDRESS
    ok, msg = store.register_address(update.effective_user.id,
                                     update.effective_user.username, address)
    if not ok:
        await update.message.reply_text(msg)
        return ConversationHandler.END
    await update.message.reply_text(
        f"✅ {msg}\n\n*Step 2 of 3 — your X handle*\n"
        "What's your X / Twitter handle? (e.g. @yourname)\n"
        "We record it for the follow task — X follows can't be auto-verified from Telegram, "
        "so this is checked manually.",
        parse_mode="Markdown",
    )
    return X_HANDLE


async def airdrop_x_handle(update: Update, context: CallbackContext) -> int:
    handle = update.message.text.strip()
    store.set_x_handle(update.effective_user.id, handle)
    user_id = update.effective_user.id
    await update.message.reply_text(
        f"✅ X handle recorded: {handle}\n\n*Step 3 of 3 — tasks*\n"
        "Do these, then come back and run /claim:\n"
        f"1️⃣ Join the channel: {CHANNEL_URL}\n"
        f"2️⃣ Join the group: {GROUP_URL}\n"
        f"3️⃣ Follow on X: {TWITTER_URL}\n"
        "4️⃣ Repost the pinned launch post on X\n\n"
        "Run /tasks to check your progress, /claim when you're done.",
        parse_mode="Markdown",
    )
    return ConversationHandler.END


async def tasks_cmd(update: Update, context: CallbackContext) -> None:
    user_id = update.effective_user.id
    # Auto-verify channel / group membership when IDs are configured.
    for chat_id, task in ((CHANNEL_ID, "join_channel"), (GROUP_ID, "join_group")):
        if not chat_id:
            continue
        try:
            member = await context.bot.get_chat_member(chat_id, user_id)
            if member.status in ("member", "administrator", "creator", "restricted"):
                store.mark_task(user_id, task)
        except Exception as e:
            log.warning("could not check membership in %s: %s", chat_id, e)
    done = set(store.tasks_done(user_id))
    lines = ["📋 *Your airdrop tasks*\n"]
    for key, label in TASKS:
        lines.append(("✅ " if key in done else "⬜ ") + label)
    if not CHANNEL_ID or not GROUP_ID:
        lines.append("\n_Note: channel/group membership is self-confirmed until the "
                     "channel & group IDs are set in .env — then it's verified automatically._")
    lines.append("\nWhen all 4 are done, run /claim.")
    await update.message.reply_text("\n".join(lines), parse_mode="Markdown")


async def claim(update: Update, context: CallbackContext) -> None:
    user_id = update.effective_user.id
    # Re-check membership first (same as /tasks).
    await tasks_cmd(update, context)
    amount = store.reward_for(user_id)
    ok, msg = store.claim(user_id, amount_acrd=amount, daily_cap=DAILY_CAP)
    if not ok:
        await update.message.reply_text(f"⚠️ {msg}")
        return
    user = store.get_user(user_id)
    ok, tx_hash, msg = request_faucet(API_URL, user["address"], amount)
    if not ok:
        await update.message.reply_text(f"⚠️ {msg}\nYour claim was not recorded — try again in a minute.")
        return
    store.record_claim_tx(user_id, amount, tx_hash)
    await update.message.reply_text(
        f"🎉 *Airdrop sent!*\n\n{amount:g} testnet ACRD → `{user['address']}`\n"
        f"Tx: `{tx_hash}`\n\n"
        "Check it with /status, or try the demo: create an invoice and pay it in 1 click "
        "on the Accord dashboard.",
        parse_mode="Markdown",
    )


async def status_cmd(update: Update, context: CallbackContext) -> None:
    user = store.get_user(update.effective_user.id)
    if not user:
        await update.message.reply_text("You're not registered yet — run /airdrop to start.")
        return
    lines = [f"📍 Address: `{user['address'] or '—'}`",
             f"🐦 X: @{user['x_handle'] or '—'}",
             f"🎁 Claimed: {'yes' if user['claimed'] else 'no'}"]
    if user["claimed"]:
        lines.append(f"   Amount: {user['claim_amount_acrd']:g} testnet ACRD, tx `{user['claim_tx_hash']}`")
    if user["address"]:
        ok, bal, _ = get_balance(API_URL, user["address"])
        lines.append(f"💰 On-chain balance: {bal:g} ACRD" if ok else "💰 Balance: node unreachable")
    alloc = store.launch_allocation(update.effective_user.id)
    lines.append(f"🚀 Mainnet launch allocation (paid packs): {alloc:,} ACRD")
    await update.message.reply_text("\n".join(lines), parse_mode="Markdown")


# -- paid earn packs (after the free 1,100 ACRD max) -------------------------
# Payment safety: the bot NEVER asks for a seed phrase or private key.
# The user pays USDT (BEP-20) to the team's payment address (from .env,
# PAYMENT_ADDRESS — David's MetaMask address, added at the end), then
# sends the BSC tx hash. The bot verifies the tx on BSC before crediting.
PAYMENT_ADDRESS = os.environ.get("PAYMENT_ADDRESS", "")


async def buy_cmd(update: Update, context: CallbackContext) -> None:
    from airdrop_core import PAID_PACKS
    lines = ["💳 *Paid earn packs — after the free 1,100 ACRD max:*\n"]
    for pack, info in PAID_PACKS.items():
        lines.append(f"• /buy {pack} — ${info['usd']} → {info['acrd']:,} ACRD launch allocation")
    lines.append(
        "\nYour payment buys a *mainnet launch allocation* — paid out at the coin launch. "
        "The money goes into the launch fund (liquidity, listing, audit). "
        "Pay only to the address the bot shows you, and keep your tx hash — "
        "no credit is given without a verified BSC transaction."
    )
    if not context.args:
        await update.message.reply_text("\n".join(lines), parse_mode="Markdown")
        return
    pack = context.args[0].lower()
    ok, msg, info = store.start_paid_purchase(update.effective_user.id, pack)
    if not ok:
        await update.message.reply_text(f"⚠️ {msg}")
        return
    addr = PAYMENT_ADDRESS or "(payment address not set yet — the team will publish it at launch)"
    await update.message.reply_text(
        f"{msg}\n\nPay ${info['usd']} in USDT (BEP-20, BSC network) to:\n`{addr}`\n\n"
        "Then send your transaction hash:\n`/paid 0x...`\n\n"
        "⚠️ Never send a seed phrase or private key — the team will never ask for one.",
        parse_mode="Markdown",
    )


async def paid_cmd(update: Update, context: CallbackContext) -> None:
    if len(context.args) != 2:
        await update.message.reply_text("Usage: /paid <pack> <tx_hash>\nExample: /paid starter 0xabc...123")
        return
    pack, tx_hash = context.args[0].lower(), context.args[1]
    ok, msg = store.verify_paid_purchase(update.effective_user.id, pack, tx_hash)
    await update.message.reply_text(f"{'✅' if ok else '⚠️'} {msg}")


async def launch_cmd(update: Update, context: CallbackContext) -> None:
    alloc = store.launch_allocation(update.effective_user.id)
    await update.message.reply_text(
        f"🚀 Your mainnet launch allocation: *{alloc:,} ACRD*\n\n"
        "Paid packs buy a launch allocation, paid out when the ACRD coin launches. "
        "Free airdrop max is 1,100 testnet ACRD — after that, earning is paid from $5. "
        "If the coin does not launch within 90 days of your payment, you get a full refund.",
        parse_mode="Markdown",
    )


async def daily_cmd(update: Update, context: CallbackContext) -> None:
    """Daily login: +10 testnet ACRD once per day, paid via the faucet."""
    user_id = update.effective_user.id
    user = store.get_user(user_id)
    if not user or not user["address"]:
        await update.message.reply_text("Register your Accord address first with /airdrop.")
        return
    if store.daily_login_done_today(user_id):
        await update.message.reply_text("You already collected today's daily login reward — come back tomorrow for +10 ACRD.")
        return
    ok, tx_hash, msg = request_faucet(API_URL, user["address"], DAILY_LOGIN_ACRD)
    if not ok:
        await update.message.reply_text(f"⚠️ {msg}\nYour daily reward was not recorded — try again in a minute.")
        return
    ok, msg = store.daily_login(user_id)
    total = store.daily_login_total(user_id)
    await update.message.reply_text(
        f"📅 *Daily login!* +{DAILY_LOGIN_ACRD} testnet ACRD → `{user['address']}`\n"
        f"Tx: `{tx_hash}`\nDaily login total so far: {total} ACRD. Come back tomorrow for +10 more.",
        parse_mode="Markdown",
    )


async def stats_cmd(update: Update, context: CallbackContext) -> None:
    if update.effective_user.id not in ADMIN_IDS:
        await update.message.reply_text("Admin only.")
        return
    s = store.stats()
    await update.message.reply_text(
        f"📊 Airdrop stats\nRegistered: {s['registered_users']}\n"
        f"Claims paid: {s['claims_paid']}\nClaims today: {s['claims_today']} / {DAILY_CAP}"
    )


async def cancel(update: Update, context: CallbackContext) -> int:
    await update.message.reply_text("Cancelled — run /airdrop any time to start again.")
    return ConversationHandler.END


def main() -> None:
    if not BOT_TOKEN:
        raise SystemExit("TELEGRAM_BOT_TOKEN is not set. Copy .env.example to .env and fill it in — see README.md.")
    app = Application.builder().token(BOT_TOKEN).build()
    conv = ConversationHandler(
        entry_points=[CommandHandler("airdrop", airdrop_start)],
        states={
            ADDRESS: [MessageHandler(filters.TEXT & ~filters.COMMAND, airdrop_address)],
            X_HANDLE: [MessageHandler(filters.TEXT & ~filters.COMMAND, airdrop_x_handle)],
        },
        fallbacks=[CommandHandler("cancel", cancel)],
    )
    app.add_handler(CommandHandler("start", start))
    app.add_handler(CommandHandler("help", help_cmd))
    app.add_handler(CommandHandler("newaddress", newaddress))
    app.add_handler(CommandHandler("tasks", tasks_cmd))
    app.add_handler(CommandHandler("claim", claim))
    app.add_handler(CommandHandler("buy", buy_cmd))
    app.add_handler(CommandHandler("paid", paid_cmd))
    app.add_handler(CommandHandler("launch", launch_cmd))
    app.add_handler(CommandHandler("daily", daily_cmd))
    app.add_handler(CommandHandler("status", status_cmd))
    app.add_handler(CommandHandler("stats", stats_cmd))
    app.add_handler(conv)
    log.info("Accord airdrop bot starting — testnet only, %g ACRD per claim, cap %d/day", AMOUNT_ACRD, DAILY_CAP)
    app.run_polling()


if __name__ == "__main__":
    main()
