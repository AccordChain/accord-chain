# Telegram — Accord testnet airdrop bot

**Cost: $0.** python-telegram-bot and python-dotenv are free and open-source. No paid Telegram features. The bot only hands out **testnet ACRD, which has no monetary value**.

## What it does

| Command | What happens |
|---|---|
| `/start` | Welcome + testnet disclaimer |
| `/airdrop` | Guided flow: paste Accord address → give X handle → do 4 tasks → `/claim` |
| `/newaddress` | Generate a free testnet address from your local Accord node |
| `/tasks` | Your 4 tasks + progress (channel/group auto-verified when IDs are set in `.env`) |
| `/claim` | Checks tasks + anti-sybil rules, then calls the testnet faucet |
| `/status` | Your address, X handle, claim status, on-chain balance |
| `/stats` | Admin only: registered users / claims paid / claims today |
| `/help` | Command list |

**Airdrop tasks (all 4, in `airdrop_core.py`):**
1. Join the Accord Telegram channel
2. Join the Accord Telegram community group
3. Follow @AccordChain on X and give your handle
4. Repost the pinned launch post on X

**Anti-sybil (enforced in `airdrop_core.py`, SQLite `airdrop.db`):** 1 claim per Telegram user, 1 claim per Accord address, global daily faucet cap (default 500/day total claims, `AIRDROP_DAILY_CAP`).

**Honest verification limits — read this before you promise anything:**
- Channel / group joins are verified automatically via `get_chat_member` **only** when `TELEGRAM_CHANNEL_ID` / `TELEGRAM_GROUP_ID` are set. Until then the bot records self-confirmation and you should spot-check manually.
- X follows / reposts **cannot** be verified from Telegram. The bot records the X handle and flags it "pending manual review". Never tell users their X follow was verified when it wasn't.

## Setup — $0, ~15 minutes

```bash
cd ~/workspace/accord-community/telegram
cp .env.example .env
# Edit .env: paste your bot token (see step 1 below)

# Use the shared venv (already has python-telegram-bot 21.6), or:
python3 -m venv .venv && .venv/bin/pip install -r requirements.txt

# 1. Start the Accord testnet node first (the bot's faucet needs it):
#    cd ~/workspace/accord-chain && ./run_single.sh
#    Dashboard: http://127.0.0.1:8001/

# 2. Run the bot:
../.venv/bin/python airdrop_bot.py
# (or .venv/bin/python airdrop_bot.py if you made a local venv)
```

### Step 1 — create the free Telegram accounts (david does this himself)

1. On Telegram, talk to **@BotFather** (free) → `/newbot` → name it `Accord Airdrop Bot` → copy the token into `.env` as `TELEGRAM_BOT_TOKEN`.
2. Create a **channel** `AccordChain` (announcements only) and a **group** `AccordChainChat` (community chat) — both free. Paste their URLs into `.env`, and optionally their IDs into `TELEGRAM_CHANNEL_ID` / `TELEGRAM_GROUP_ID` for auto-verification.
3. Pin a welcome post in the channel (use the copy in `../twitter/launch-kit.md` — the pinned post works on Telegram too).

### Step 2 — test it (no token needed)

```bash
cd ~/workspace/accord-community/telegram
python3 test_airdrop.py
# Expected: 11 tests, all OK — address validation, duplicate-address block,
# tasks gating the claim, one-claim-only, global daily faucet cap (500/day total),
# referral bonus + high-reward tier, uncapped referrals + daily login,
# paid packs, stats, faucet parsing, faucet-down handling.
```

### Step 3 — live smoke test (with your token + node running)

1. Start the node, then start the bot.
2. In Telegram, open your bot → `/start` → `/newaddress` → copy the address.
3. `/airdrop` → paste the address → give an X handle → `/tasks` → `/claim`.
## Reward tiers (higher-reward plan)

| Tier | How to earn | Testnet ACRD |
|---|---|---|
| Base claim | Register address + finish all 4 tasks | 100 |
| Referral bonus | +50 per friend you invite who claims — NO LIMIT, har referral par 50 | unlimited |
| High Reward | All tasks done AND 5+ referrals claimed | +500 bonus |
| **Maximum per user (tasks)** | | **600 (100 base + 500 High Reward)** |
| Daily login | +10 ACRD har din (`/daily`) | unlimited |

## Launch timeline — kab tak ban jayega?

The bot code is **already built and tested (11/11 tests pass)**. It goes live the moment David does the 2-minute step only he can do: open Telegram → @BotFather → `/newbot` → name it "Accord Airdrop Bot" → copy the token into `telegram/.env` as `TELEGRAM_BOT_TOKEN` → run `python3 airdrop_bot.py` with the testnet node running. No code left to write — bot live same day the token arrives.

4. Expected: `🎉 Airdrop sent! 100 testnet ACRD`, with a tx hash. Check it: `/status`, or `GET http://127.0.0.1:8001/balance/<address>`.
5. Run `/airdrop` + `/claim` again — it must refuse ("already claimed").

## Files

| File | Purpose |
|---|---|
| `airdrop_bot.py` | Telegram bot (python-telegram-bot v21, async) |
| `airdrop_core.py` | Pure-stdlib logic: address validation, SQLite store, tasks, claims, faucet client |
| `test_airdrop.py` | Unit tests — no token, no network |
| `requirements.txt` | `python-telegram-bot==21.6`, `python-dotenv==1.0.1` |
| `.env.example` | All config placeholders — copy to `.env`, never commit a real `.env` |

## Paid earn packs — after the free 1,100 ACRD max

The bot can go live **even without the coin**: free claims are testnet ACRD, and paid packs buy a mainnet launch allocation.

| Pack | Price | Launch allocation |
|---|---|---|
| Starter | $5 | 1,000 ACRD |
| Plus | $10 | 2,500 ACRD |
| Pro | $25 | 7,500 ACRD |
| Max | $100 | 50,000 ACRD |

Flow: `/buy <pack>` → bot shows the team's payment address (USDT BEP-20) → user pays → `/paid <pack> <tx_hash>` → bot verifies the tx hash (new, 0x + 64 hex, no double-credit) and credits the launch allocation. Commands: `/buy`, `/paid`, `/launch` (see your allocation).

**Payment safety:** the bot never asks for a seed phrase or private key. No credit without a verified BSC transaction. Money collected goes into the launch fund (liquidity, listing, audit). If the coin does not launch within 90 days of payment, the user gets a full refund. Payment address comes from `PAYMENT_ADDRESS` in `.env` (David's MetaMask BEP-20 address, added at the end).
