# Accord Chain — Community & Client Launch Kit

**Accord Chain (`accord-testnet-1`) · native coin Accord (ACRD) · 1,000,000,000 ACRD testnet supply**

A blockchain for multi-billion companies' accounts offices: invoices & payments, reconciliation & audit, payroll & expenses — in 1–2 clicks, on one ledger.

> **Cost: $0.** Everything in this kit is free / open-source / local. No paid services, no paid ads, no purchases, no paid hosting. The testnet prototype it sits next to (`../accord-chain/`, built 3 Dec 2026, 23/23 end-to-end checks passed) is also $0 to run.

> **Testnet disclaimer:** this is a prototype, **not production**. Testnet ACRD has **no monetary value**, no real money is involved, the code has not been audited, and nothing here is investment advice. Do not use it for real company funds, and never send real money to anyone claiming to sell ACRD.

## What's in the kit

| Folder | What's inside |
|---|---|
| `telegram/` | Working airdrop bot (python-telegram-bot): `/start`, `/airdrop`, `/newaddress`, `/tasks`, `/claim`, `/status`, `/stats` — 100 testnet ACRD per claim, 1 per person, 1 per address; +50 per referral with no cap, +10 daily login (global faucet cap 500 claims/day total). Plus pure-stdlib core logic, unit tests, setup README, `.env.example` |
| `discord/` | Server structure (channels, roles, rules, moderation), copy-paste channel templates, and a working Discord bot (`!airdrop`, `!tasks`, `!claim`, `!demo`) reusing the same airdrop rules |
| `twitter/` | X launch kit: profile/bio, pinned post, 10-post launch thread, 7-day $0 content calendar, hashtags, DM/reply templates |
| `payments/` | Client onboarding: free demo-request form copy (Google Forms), the 3-minute demo path, 2-week pilot checklist, $0 payment path (no gateway needed for the testnet pilot) |
| `acquisition/` | Client acquisition plan: who to target (CFOs / Heads of Accounts), where to find them free, outreach templates, the 10-minute demo script, and `leads-tracker.csv` |

## Quick start — $0

```bash
cd ~/workspace/accord-community

# 1. Testnet node first (the airdrop bots' faucet needs it):
cd ../accord-chain && ./run_single.sh   # dashboard: http://127.0.0.1:8001/

# 2. Telegram bot:
cd ../accord-community/telegram
cp .env.example .env          # fill in your free BotFather token
../.venv/bin/python test_airdrop.py    # 11 tests, no token/network needed
../.venv/bin/python airdrop_bot.py

# 3. Discord bot:
cd ../accord-community/discord
cp .env.example .env          # fill in your free Discord bot token
../.venv/bin/python bot.py
```

The shared venv at `.venv/` already has `python-telegram-bot==21.6` and `discord.py==2.3.2` installed. If you recreate it: `python3 -m venv .venv && .venv/bin/pip install -r telegram/requirements.txt -r discord/requirements.txt`.

## Go-live checklist — what david does himself (free accounts, no money)

- [ ] **Telegram:** @BotFather → `/newbot` (token → `telegram/.env`); create channel `AccordChain` + group `AccordChainChat`; pin the welcome post.
- [ ] **Discord:** create the server from `discord/server-structure.md`; create the bot at discord.com/developers (enable Message Content Intent, invite it); paste the invite link in your X bio + Telegram channel.
- [ ] **X / Twitter:** create a free account (`@AccordChain` if available), set the bio from `twitter/launch-kit.md`, post the launch thread, pin post 1.
- [ ] **Demo form:** copy the fields from `payments/client-onboarding.md` into a free Google Form; link it from X bio, Telegram, Discord and the dashboard.
- [ ] **First demo:** book 3 CFO / Controller calls from `acquisition/plan.md` and run the 10-minute script.
- [ ] **Airdrop round 1:** announce on X + Telegram, watch `/stats` (Telegram) and claims, spot-check X handles manually — X follows can't be auto-verified, and this kit never claims otherwise.

## Honest limits (do not promise more than this)

- X follows / reposts **cannot** be verified automatically from Telegram or Discord. Both bots record the handle and flag it for manual review.
- Channel / group joins are auto-verified only when the channel/group IDs are set in `.env`.
- The airdrop is testnet ACRD only. There is no exchange listing, no price, and no real-money payment path in this kit — on purpose.
- The chain itself is a prototype (see `../accord-chain/README.md`): no signed transactions yet, no audit, no legal review. Mainnet needs all three, plus a pilot with a real accounts office, before any real funds move.
