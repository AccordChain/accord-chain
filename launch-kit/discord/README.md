# Discord — Accord Chain server + bot

**Cost: $0.** Server, channels, roles, AutoMod and the bot are all free.

## Files

| File | Purpose |
|---|---|
| `server-structure.md` | Full server setup: channels, roles, rules, moderation, growth |
| `channel-templates.md` | Copy-paste welcome / airdrop / support messages |
| `bot.py` | Discord bot: `!airdrop`, `!tasks`, `!done`, `!claim`, `!status`, `!demo`, `!help` |
| `requirements.txt` | `discord.py==2.3.2`, `python-dotenv==1.0.1` |
| `.env.example` | Config placeholders — copy to `.env`, never commit a real `.env` |

The bot reuses the Telegram airdrop core (`../telegram/airdrop_core.py`) — same address validation, same faucet client, same anti-sybil ideas — but with its own DB (`discord_airdrop.db`) and its own 4 tasks: follow on X, repost the pinned post, introduce yourself, join the Telegram group.

## Setup — $0

```bash
cd ~/workspace/accord-community/discord
cp .env.example .env
# Edit .env: paste your bot token (step 1 below)

# Start the Accord testnet node first (the bot's faucet needs it):
#   cd ~/workspace/accord-chain && ./run_single.sh

../.venv/bin/python bot.py
```

### Step 1 — create the free Discord pieces (david does this himself)

1. **Server:** Discord → + Add a Server → Create My Own → name `Accord Chain`. Follow `server-structure.md` for channels/roles/rules.
2. **Bot:** https://discord.com/developers/applications (free) → New Application → Bot → Reset Token → paste into `.env` as `DISCORD_BOT_TOKEN`.
   - Under **Bot → Privileged Gateway Intents**, enable **Message Content Intent** (the bot needs it to read `!` commands).
   - **OAuth2 → URL Generator:** scope `bot`, permissions: Send Messages, Read Message History, Embed Links. Open the URL, pick your server, authorise.
3. **Invite link:** Server Settings → Invites → create a permanent invite. Put it in your X bio, Telegram channel, and the Accord dashboard.

### Step 2 — smoke test

1. In Discord, in `#🎁-airdrop`, run `!start`, then `!airdrop accord1...` (use an address from the node's `POST /account`, or any `accord1` + 32-char address).
2. `!done follow_x`, `!done share_pinned`, `!done introduce`, `!done join_telegram`, then `!claim`.
3. Expected: `🎉 Airdrop sent! 100 testnet ACRD` with a tx hash. `!claim` again must refuse ("already claimed").
4. `!status` shows your balance. `!demo` shows the demo-booking instructions.
