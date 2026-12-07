# Run an Accord Node and Earn ACRD

**Short answer: run a validator node, keep it online, and you earn 5 ACRD for every block your node produces. Non-validator nodes earn nothing — they only relay.**

## How earning works (v1.1)

- Every block pays its producer **5 ACRD** (default; set in genesis as `block_reward_acrd`).
- The reward is paid from the **reserve pool** (the genesis allocation labelled `"reserve"`, 120,000,000 ACRD in the v1 genesis) — total supply never grows past 1,000,000,000 ACRD.
- At 1-second blocks the reserve funds ~24,000,000 blocks (~277 days of continuous blocks). When the reserve runs out, blocks keep working but pay 0 — a future upgrade must decide the next funding.
- With 3 validators taking turns, each validator produces about 1 block every 3 seconds while online — roughly **5 ACRD every 3 seconds, ~144,000 ACRD per day** per validator at full uptime (1s blocks). Your real earnings depend on uptime: a validator that is offline misses its turn and earns 0 for those blocks.
- Check your earnings any time: `curl http://<node>:8001/status` shows `block_reward_acrd` and `rewards_earned_acrd` for that node. Your balance is at `/balance/<your-address>`.
- There are **no transaction fees in v1.1** (fee must be 0). Rewards come only from block production.

## Node pricing — $5 to $100/month by speed

Running a node yourself on a free Oracle VPS costs **$0**. If you want Accord to host the node for you, managed node hosting is priced by speed:

| Plan | Price | Specs | Speed | Uptime |
|---|---|---|---|---|
| Node Starter | $5/mo | 1 vCPU, 2 GB RAM, 50 GB SSD | up to 100 tx/s (relay node) | 99% |
| Node Plus | $25/mo | 2 vCPU, 4 GB RAM, 100 GB SSD | up to 500 tx/s | 99.5% |
| Node Pro | $50/mo | 4 vCPU, 8 GB RAM, 200 GB SSD | up to 1,000 tx/s, validator-ready | 99.9% |
| Node Max | $100/mo | 8 vCPU, 16 GB RAM, 400 GB NVMe | fastest sync, priority support | 99.9% |

Every tier earns the same block reward — 5 ACRD per block produced — when the node is a validator. Faster tiers sync faster, handle more transactions and stay up more reliably, so they miss fewer turns and earn more consistently. Payment is arranged directly with the AccordChain team; no payment is collected on the website.

**Node limits:** minimum **1 node per person**, maximum **5 nodes per person** — and at most **1 of those 5 can be a validator node** that earns block rewards; the rest are relay nodes. This is so no single person can control the chain.

## Who can earn

Accord is **permissioned Proof-of-Authority**: only addresses listed as validators in the genesis can produce blocks. Anyone can run a node, but only validators earn.

- **To become a validator:** generate your keys offline (`./accord keygen --out keys/validator.key`), send **only your public key and address** to the chain operator (AccordChain team), and get added to the validator set in a genesis update. Never send your private key to anyone.
- **To run a non-validator node:** clone the repo, build, and run with any key — you relay blocks and transactions and can use the wallet, but you earn 0.

## Run a node (free, ~15 minutes)

```bash
# 1. Install Go 1.23+ and clone the code
git clone https://github.com/AccordChain/accord-chain.git
cd accord-chain/mainnet
go build -o accord .

# 2. Create your keys (offline, keep the .key file secret, mode 0600)
./accord keygen --out keys/myvalidator.key

# 3. Start the node (public: --host 0.0.0.0, local only: leave the default)
./accord node --data-dir ./data --host 0.0.0.0 --port 8001 \
  --validator keys/myvalidator.key --block-time 1

# 4. Check it
curl http://127.0.0.1:8001/status
curl http://127.0.0.1:8001/balance/accord1<your-address>
```

For a public node that earns 24/7, use a free Oracle Always Free VPS (see `PUBLIC_LAUNCH_FREE.md` Step 3 and `../accord-sprint/vps/setup-oracle-vps.sh`), open port 8001, and run the node as a systemd service so it restarts on reboot.

## What a node needs to keep earning

- **Uptime:** a validator that is offline misses its turns — no blocks, no rewards.
- **One validator key per node:** never run the same validator key on two nodes at once.
- **Port 8001 open** so peers can reach you.
- **Disk:** the chain file grows with blocks; a few GB is plenty for v1.1.

## Honest limits

- ACRD has **no price, no listing and no liquidity** yet — earned ACRD cannot be sold for money today. Rewards are real on-chain balances; their money value is zero until a listing and liquidity exist.
- The chain is **not audited yet** — do not put real company money on it.
- Validator onboarding is manual in v1.1 (genesis update). Automatic staking/delegation is not built yet.

## Optional: protect POST /tx with an API token

Start the node with `ACCORD_API_TOKEN=<secret> ./accord node ...`. Then only requests with header `X-API-Key: <secret>` can submit transactions. The CLI reads the same env var automatically. Keep the token secret; GET endpoints stay open so clients can check node status.
