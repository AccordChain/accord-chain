# Discord — Accord Chain server structure

**Cost: $0.** A Discord server, channels, roles and bots are free at this scale. No Nitro, no paid bots, no paid hosting — the bot below runs on your own machine, same as the Telegram bot.

## Create the server (free, ~10 minutes — david does this himself)

Discord → **+ Add a Server → Create My Own → For a community** → name: **Accord Chain** → upload a logo (use the Accord wordmark / a simple "A" — any free image editor, or the dashboard's styling).

Server settings → **Enable Community** (free) → set the rules channel and a short member screening question: *"What does your company's accounts office spend the most time on?"* — this alone filters bots and starts useful conversations.

## Channels

| Category | Channel | Purpose |
|---|---|---|
| **START HERE** | `#👋-start-here` | Rules, testnet disclaimer, "how to try the demo in 3 minutes" |
| **START HERE** | `#📢-announcements` | Admin-only. Testnet updates, airdrop rounds, pilot invites |
| **START HERE** | `#🗺️-roadmap` | What's built, what's next, what we're NOT doing yet |
| **COMMUNITY** | `#💬-general` | Open chat |
| **COMMUNITY** | `#🤝-introductions` | "Company / role / biggest accounts headache" |
| **COMMUNITY** | `#🎁-airdrop` | Airdrop how-to, `!airdrop` bot command, claim help |
| **COMMUNITY** | `#💡-ideas` | Feature requests — vote with 👍 |
| **ACCOUNTS DEMO** | `#🧾-invoices` | Demo invoice flows, questions |
| **ACCOUNTS DEMO** | `#🔁-reconciliation` | Reconciliation / audit-trail demo |
| **ACCOUNTS DEMO** | `#💰-payroll` | Payroll / expenses demo |
| **ACCOUNTS DEMO** | `#🖥️-live-demo` | Demo times, screen-share sessions, recordings |
| **CLIENTS** | `#🏢-pilot-program` | Read-only intro + link to the pilot form (see `../payments/client-onboarding.md`) |
| **CLIENTS** | `#❓-ask-a-cfo` | Questions from finance teams, answered weekly |
| **SUPPORT** | `#🆘-support` | Bug reports, stuck on the demo — template pinned |
| **SUPPORT** | `#🐞-bugs` | Testnet bug reports (reward: testnet ACRD only, never real money) |

Pin in `#👋-start-here`: the testnet disclaimer, the 3-minute demo link, and the rule *"No real money, no investment advice, no DMs asking for funds — report them."*

## Roles (free)

| Role | Colour | Who / what |
|---|---|---|
| `Founder` | gold | david |
| `Core Team` | blue | anyone helping build |
| `Validator` | purple | testnet validator operators |
| `Pilot Client` | green | a company in the pilot — gets a private `#pilot-<company>` channel |
| `Airdrop Hunter` | grey | completed the airdrop tasks |
| `Community Helper` | teal | answers questions, earned not bought |
| `Moderator` | red | david + 1–2 trusted helpers, only when the server grows |

Give `Pilot Client` a private channel per pilot company. That private channel is where the real sales conversation happens — not in public.

## Rules (paste into #👋-start-here)

1. Testnet only — ACRD here has no monetary value. Never send real money to anyone here.
2. No investment advice, no price talk, no "when exchange / when moon".
3. No DMs asking for funds, seed phrases or private keys — report them, they will be banned.
4. Be specific: company size, accounts problem, and what you tried — "it doesn't work" helps no one.
5. English in public channels (add other language channels only if demand appears).

## Moderation — $0

- Turn on Discord's built-in **AutoMod** (free): block invite links, slurs, and common scam words ("double your", "send 1 get 2").
- **Verification level: Medium** (member for 5+ minutes) — stops most raid bots.
- Slow-mode 5s in `#🎁-airdrop` during an airdrop round.
- No paid moderation bot is needed until the server passes ~1,000 members.

## Growth — free only

- Cross-post every X announcement into `#📢-announcements` (copy/paste is fine at this size).
- Weekly **live demo** in `#🖥️-live-demo`: 10 minutes, screen-share the dashboard, invoice → pay → reconcile live. Record it, post the clip on X.
- Invite link: a **permanent, never-expiring** invite posted on X bio, Telegram channel, and the dashboard. Track joins per week in `../acquisition/leads-tracker.csv`.
