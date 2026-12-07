# Accord Chain — Production Runbook (mainnet v1.3)

How to run accord-mainnet-1 in production, and what "production ready"
means for this chain. Honest version: the code is hardened, tested and
documented here; an independent security audit, a multi-organisation
validator set and an exchange listing are still external steps (see §7).

## 1. What changed for production (v1.3)

| Item | Status |
|---|---|
| Signed txs, 6 tx types, nonce anti-replay | Done, tested |
| Chain ID in signed payload (cross-chain replay rejected) | Done (v1.2), tested |
| Mempool spam caps (1,000 total / 10 per sender) | Done (v1.2), tested |
| Optional POST /tx auth (`ACCORD_API_TOKEN` + `X-API-Key`) | Done (v1.2), live-tested 401/200 |
| Block size cap (500 txs/block, consensus rule) | Done (v1.3), tested |
| POST /tx body limit (1 MB) | Done (v1.3) |
| Graceful shutdown (SIGINT/SIGTERM) | Done (v1.3) |
| CORS for website/wallet reads | Done |
| Validator rewards (5 ACRD/block from reserve) | Done |
| systemd service, backups, monitoring, TLS | Done (this runbook) |

## 2. Fresh production genesis — never reuse test keys/data

Production starts from a FRESH genesis on the production machine only.
Local test data (`data/`, `data3/`, `keys/`) must never be copied to a
production server — it contains test keys and test transactions.

On the production server:

```bash
git clone https://github.com/AccordChain/accord-chain.git
cd accord-chain/mainnet
./accord init --data-dir ./data --validators 3 --block-time 1
```

This creates fresh validator keys (0600) and a genesis with the real
allocations (treasury 500M, ecosystem 250M, community 100M, reserve
120M, validators 10M each). **Back up `data/keys/` offline immediately**
(encrypted USB / password manager). Anyone with a validator key can
produce blocks as that validator. Never publish keys, never commit them
(`.gitignore` blocks `*.key`, `data/`, `data3/`).

For a single-server start use `--validators 1` (a 3-validator genesis
stalls on one machine — round-robin needs all 3 online). Add the other
validators later per §5.

## 3. Running the node (systemd)

`../accord-sprint/vps/accord.service` is the service unit. Install:

```bash
sudo cp ../accord-sprint/vps/accord.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now accord
sudo journalctl -u accord -f   # logs
```

Set the API token for production (required — do not run a public node
without it):

```bash
# /etc/systemd/system/accord.service.d/token.conf
[Service]
Environment=ACCORD_API_TOKEN=<long-random-secret>
```

Then `sudo systemctl restart accord`. The CLI and wallets send the
token automatically when `ACCORD_API_TOKEN` is set in their environment;
the website/wallet only need GET endpoints, which stay open.

## 4. TLS (free, automatic HTTPS)

The node speaks plain HTTP on port 8001. In production, put Caddy in
front of it — Caddy gets a free Let's Encrypt certificate automatically:

```bash
sudo apt install caddy
# Caddyfile (in this repo): reverse-proxy your domain to 127.0.0.1:8001
sudo cp Caddyfile /etc/caddy/Caddyfile   # edit the domain first
sudo systemctl reload caddy
```

Then open only ports 80/443 in the firewall; port 8001 stays localhost-only.
Clients use `https://node.accordchain.example/status`.

## 5. Adding a validator (production procedure)

Accord is permissioned PoA: the validator set lives in genesis. Adding a
validator is a coordinated genesis update — plan a maintenance window:

1. New validator generates its own keypair on its own machine
   (`./accord keygen`) and sends ONLY its public address to the team.
2. Team edits `genesis.json` (add the validator, same allocations as
   other validators), increments nothing else, and shares the new
   genesis file + its hash out-of-band.
3. All nodes stop, replace `genesis.json`, restart at the same agreed
   height. Old chain data is kept as backup (§6) — the chain restarts
   from the new genesis; balances are carried in the new genesis file.
4. Verify: every node reports the same height on `/status` and
   `/validate` returns valid.

There is no in-chain validator voting yet — that is a future upgrade,
not a silent feature. Do not claim otherwise.

## 6. Backups & monitoring

Backup (hourly cron recommended):

```bash
./scripts/backup-chain.sh /home/ubuntu/accord-chain/data /var/backups/accord
```

The script stops nothing — chain data is append-only (`chain.jsonl` +
atomic `state.json`), so a copy is consistent. It keeps the last 7
snapshots. Store one copy off the server. Restore: stop the node,
replace `data/`, start, then `curl /validate` must return valid.

Monitor (every 5 minutes):

```bash
./scripts/monitor-node.sh http://127.0.0.1:8001
```

Checks `/status` (reachable) and `/validate`. Height check: the node
produces a block 1s after pending txs arrive, and an empty block every
30s when idle — so height must advance at least every 30s; the monitor
alerts only if height has not moved for over 90s. Exits non-zero and
logs on failure — wire it to any alerting you use. If height stalls for
more than 60s: check `journalctl -u accord`, check peers, restart the
service; if it does not recover, restore from the latest backup (§6).

## 7. What is still NOT production (do not claim otherwise)

- **No independent security audit.** v1.3 fixes known issues; an audit
  by an external firm has not been done. Budget and schedule it before
  handling real money.
- **No multi-organisation validator set.** All genesis validators are
  run by the team today. Real decentralisation needs independent
  operators running their own nodes (§5).
- **No listing, price or liquidity.** ACRD has no market price.
- **No privacy.** Invoices, amounts and addresses are visible on-chain.
  Enterprises needing confidentiality need the privacy design (Phase 3)
  before production use.
- **No bridge.** BSC ACRD (18 decimals) and mainnet ACRD (6 decimals)
  are separate tokens.
- **No in-chain governance / slashing.** Misbehaving validators are
  removed by the genesis-update procedure in §5, not automatically.

## 8. Incident response (short version)

1. Node down: `systemctl restart accord`; check logs; check disk space.
2. Node out of sync: stop, copy `chain.jsonl`+`state.json` from a healthy
   peer, start, `/validate`.
3. Suspect a bad block/tx: stop the node, do NOT delete data, copy the
   data dir aside for forensics, restore from the last good backup.
4. Validator key leaked: rotate that validator out via §5 immediately;
   the leaked key can produce blocks until removed.
5. Never pay a ransom, never share keys with anyone — including the team
   asking over chat. The team already has no need for your private key.
