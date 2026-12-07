# Accord Chain — Whitepaper (v1.1, 5 Dec 2026)

**Accord Chain — the accounts-office chain.** Native coin: **Accord (ACRD)**.

> Status: **mainnet v1.1 code built and tested locally. Not audited. Not listed.
> ACRD has no price or monetary value yet.** This paper describes what was
> built, honestly — not a promise of returns.

## 1. The problem

A multi-billion company's accounts office runs invoices, payments,
reconciliation, audit, payroll and expenses on separate systems. Each step
is manual, slow, and hard to prove afterwards. Settling one invoice can take
days of emails, spreadsheets and bank checks.

## 2. The idea

One ledger for the whole accounts office. An invoice is created on-chain,
paid on-chain, and reconciled on-chain — in 1–2 clicks. Payroll and expenses
use the same ledger, so the audit trail is automatic, not assembled later.

## 3. The original mainnet (built from scratch)

- **Own chain, original code:** written from scratch in Go, standard library
  only. No Cosmos SDK, no Substrate, no Ethereum fork, no copied testnet code.
  Chain ID: `accord-mainnet-1`.
- **Consensus:** Proof-of-Authority, round-robin block production, 1-second
  blocks. Only genesis-listed validators can produce blocks.
- **Transactions:** every transaction is Ed25519-signed, with a nonce so it
  cannot be replayed. Blocks are SHA-256 chained; storage is `chain.jsonl`
  + atomic `state.json`, replayed on restart.
- **Transaction types:** `payment`, `create_invoice`, `pay_invoice`,
  `payroll_batch`, `submit_expense`, `reconcile` (auto-matches paid invoices).
- **Fees:** 0 in v1. Transactions pay no fee.
- **No mint, no tax, no pause, no blacklist** on the chain. Supply is fixed
  at genesis (see §5).
- **Code:** public at https://github.com/AccordChain/accord-chain
  (mainnet code in `mainnet/`).

## 4. The BSC token (separate)

- A standard BEP-20 ACRD (OpenZeppelin ERC-20 base), 1,000,000,000 supply,
  **18 decimals** — for wallets, DEXes and explorers on BNB Smart Chain.
- **NOT deployed yet.** There is no contract address, no BscScan listing,
  and no way to buy it today.
- **BSC ACRD is a separate token from mainnet ACRD** (mainnet ACRD has
  6 decimals). They are **not 1:1 interchangeable — no bridge exists yet.**
- The BSC contract has no mint function, no tax, no pause, no blacklist.
  Verified: `npx hardhat compile` OK, `npx hardhat test` **5/5 passed**,
  local deploy smoke test OK (1B supply, allocations correct).

## 5. Tokenomics — 1,000,000,000 ACRD (both chains, same allocations)

| Allocation | Amount | Purpose |
|---|---|---|
| Treasury | 500,000,000 | Operations, future validators, partnerships |
| Pilot / ecosystem | 250,000,000 | Pilot clients, integrations, grants |
| Community / airdrop | 100,000,000 | Airdrop, tasks, community rewards |
| Reserve | 120,000,000 | Long-term reserve, emergencies, block rewards |
| Validators (3 × 10M) | 30,000,000 | Validator incentives |

Mainnet ACRD: 6 decimals. BSC ACRD: 18 decimals. Fixed supply on both —
no mint function on the BSC contract, no faucet on mainnet.

## 6. Validator rewards (v1.1)

- Each block pays its producer **5 ACRD**.
- The reward is paid from the **reserve pool** (120,000,000 ACRD, §5) —
  total supply never grows past 1,000,000,000 ACRD. No new coins are minted.
- At 1-second blocks with 3 validators taking turns, each validator earns
  about 5 ACRD every 3 seconds while its node is online — roughly
  **~144,000 ACRD per day** per validator at full uptime. A validator that
  is offline misses its turns and earns 0 for those blocks.
- Earnings are tracked in chain state (rewards per validator), reproduced
  on replay by every node, and shown in the node's `/status` endpoint
  (`block_reward_acrd`, `rewards_earned_acrd`).
- The reserve funds about 24,000,000 blocks (~277 days of continuous
  1-second blocks). When the reserve runs out, blocks keep working but pay 0
  until a future upgrade decides the next funding.
- Only genesis-listed validators can produce blocks (permissioned PoA).
  A non-validator node earns 0 — it only relays.
- Verified: `go vet` clean, `go test` **9/9 passed** (including the new
  `TestBlockReward`, which checks that 3 blocks pay 5 ACRD each and the
  reserve drops by exactly 15 ACRD).

## 7. Running a node

Anyone can run a node; only validators earn. Full guide:
`mainnet/RUN_NODE.md` in the repo.

1. Install Go 1.23+, clone https://github.com/AccordChain/accord-chain,
   build the node (`go build -o accord .` in `mainnet/`).
2. Generate keys offline (`./accord keygen`). Keep the private key secret —
   never send it to anyone, including the team.
3. To become a validator, send **only your public key and address** to the
   AccordChain team and get added to the validator set.
4. Start the node (`./accord node --host 0.0.0.0 --port 8001`) and keep it
   online — uptime is what earns rewards.

### Node pricing (managed hosting, per month, by speed)

Self-hosting on a free Oracle Always Free VPS costs **$0**. If you want
Accord to host the node for you, managed node hosting is:

| Plan | Price | Specs | Speed | Uptime |
|---|---|---|---|---|
| Node Starter | $5/mo | 1 vCPU, 2 GB RAM, 50 GB SSD | up to 100 tx/s (relay node) | 99% |
| Node Plus | $25/mo | 2 vCPU, 4 GB RAM, 100 GB SSD | up to 500 tx/s | 99.5% |
| Node Pro | $50/mo | 4 vCPU, 8 GB RAM, 200 GB SSD | up to 1,000 tx/s, validator-ready | 99.9% |
| Node Max | $100/mo | 8 vCPU, 16 GB RAM, 400 GB NVMe | fastest sync, priority support | 99.9% |

Every tier earns the same block reward (5 ACRD per block produced) when the
node is a validator. Faster tiers sync faster, handle more transactions and
stay up more reliably, so they miss fewer turns and earn more consistently.
Payment is arranged directly with the team; **no payment is collected on
the website**.

### Node limits

- Minimum **1 node per person**.
- Maximum **5 nodes per person** — and at most **1 of those 5 can be a
  validator node** that earns block rewards; the rest are relay nodes.
- This is so no single person can control the chain.

## 8. Wallet

- **Web wallet:** https://accordchain.github.io/accord-chain/wallet/ —
  create/import an Accord wallet, send ACRD, create/pay/reconcile invoices,
  payroll and expenses, plus an EVM mode for BSC (secp256k1 keypair, 0x
  address, BNB and BEP-20 ACRD balances, signed transfers).
- **Chrome extension:** load-unpacked from the repo's wallet folder; same
  Accord wallet in the browser toolbar.
- **Keys stay in the user's browser.** They are never sent to any server,
  never stored on GitHub, and the team cannot see or recover them. Lose your
  seed and the wallet is gone — back it up.

## 9. What is proven (verified 5 Dec 2026)

- Go mainnet: `go vet` clean, `gofmt` clean, `go test` **9/9 passed** —
  signing/tamper, double-spend, nonce replay, invoice→pay→reconcile,
  payroll, chain validation, block rewards.
- Live local run: 3 nodes, 1s blocks, signed 5,000 ACRD transfer confirmed
  in block 4 on all 3 nodes, chain valid.
- Testnet: 23/23 end-to-end checks; invoice→pay→reconcile 3.9s in fast mode.
- BSC token: `npx hardhat compile` OK, `npx hardhat test` **5/5 passed**,
  local deploy smoke test OK.
- Telegram airdrop bot: **11/11 tests passed**; live claim of 100 testnet ACRD
  verified earlier against the testnet node. Rewards: base 100, +50 per referral
  (no cap), +10 daily login, paid earn packs from $5.
- Wallet: Ed25519 signing verified byte-for-byte against Go; EVM address
  derivation verified against known vectors; live node end-to-end run
  confirmed transfers, invoice, pay, reconcile, payroll and expense in
  blocks 1–6.

## 10. What is NOT true yet — honest limits

- **No independent security audit** (chain or BSC contract). No real company
  money until one is done.
- **BSC token not deployed.** No contract address, no BscScan page.
- **No exchange listing, no liquidity, no price.** A token with no liquidity
  pool cannot be bought or sold.
- **No public mainnet yet.** The public node still needs a free Oracle VPS.
- **No clients, no partners claimed.** Nobody is named as a user or partner.
- **No privacy yet** — invoices and payroll amounts are visible on-chain.
  Decision open: permissioned access, private amounts, or hash-only.
- **No settlement decision yet** — ACRD only, or a stablecoin for
  invoice/payroll amounts?
- Trademark/domain clearance for "Accord"/ACRD not checked; X handle
  availability not checked.

## 10. Telegram airdrop — free and paid

The Telegram bot can go live **even before the coin launches**. Free airdrop: base claim 100 testnet ACRD, referral +50 per claiming friend — NO LIMIT, har referral par 50 milta rahega — High Reward +500 bonus for all tasks + 5 referrals, and daily login +10 ACRD har din (`/daily`). Task rewards max 600 ACRD; referrals and daily login have no cap.

After the free max, further earning is **paid, from $5**: Starter $5 → 1,000 ACRD, Plus $10 → 2,500, Pro $25 → 7,500, Max $100 → 50,000. Payment buys a **mainnet launch allocation**, paid out at the coin launch. Payment safety: pay only in USDT (BEP-20) to the address the bot shows, keep the tx hash — no credit is given without a verified BSC transaction, and the bot never asks for a seed phrase or private key. Money collected goes into the **launch fund** (liquidity, listing, audit). If the coin does not launch within 90 days of payment, the user gets a full refund. The payment address is the team's MetaMask BEP-20 address, added at the end.

## 11. User protection — so nobody loses money

- **No payment is ever collected on the website.** There is no checkout,
  no card form, no crypto payment button on the site.
- **Node hosting payment is arranged directly with the team only after
  the node is confirmed running.** You pay for a node that exists and
  works — not for a promise.
- **Downtime credit:** if a paid managed node is down more than 24 hours
  in a month, the user gets a **pro-rata credit/refund for the downtime**.
- **Never-activated refund:** if a paid node never activates within
  **7 days**, the user gets a **full refund**.
- **Earned ACRD has no price, no listing and no liquidity yet**, so it
  **cannot be sold for money today**. Do not pay for a node expecting
  immediate cash returns from rewards.
- **The chain is not audited yet — do not put real company money on it.**
- **Never share your private key or seed phrase with anyone, including
  the team.** The team will never ask for it. Anyone who asks is a scammer.
- The pilot path is honest: a real accounts office tries Accord free for
  2 weeks, then pays in USD for the pilot/licence. ACRD is for the
  ecosystem later — not the first invoice.

## 12. Roadmap (honest, no dates promised)

1. Public node on a free Oracle VPS; public chain data anyone can verify.
2. BSC Testnet deploy of the BEP-20 token; then BSC mainnet when gas (BNB)
   is available.
3. Telegram / Discord / X communities live; first pilot client.
4. Independent security audit before any real company money moves.
5. Exchange listing and liquidity — only after audit, pilots and trust.
