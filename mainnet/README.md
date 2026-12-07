# Accord Chain — Mainnet v1 (original, from scratch)

**Accord Chain (`accord-mainnet-1`) · native coin Accord (ACRD, 6 decimals) ·
1,000,000,000 ACRD total supply**

A blockchain for multi-billion companies' accounts offices: invoices &
payments, reconciliation & audit, payroll & expenses — in 1–2 clicks,
on one ledger.

> **Cost: $0 to run.** Go 1.23+ (free, open-source), standard library
> only — no third-party dependencies, no paid cloud, no paid services.
> Everything runs locally on your own machine.
>
> **⚠️ Not production-ready. Not audited. No real money.**
> This is Mainnet **v1 code**, built from scratch and tested locally.
> It is **not** a launched public mainnet, it has no exchange listing,
> and ACRD here has no monetary value. Do **not** use it for real
> company funds until an independent security audit, legal review,
> and validator onboarding are complete (see the readiness checklist
> below).

## What this is — and what it is not

- **Original code, from scratch.** Written in Go, stdlib only. Not a
  fork of Cosmos SDK, Substrate, Ethereum, or any other chain, and
  not a copy of the Python testnet prototype
  (`~/workspace/accord-chain/`). The prototype was used only as a
  reference for the *transaction types*.
- **Every transaction is signed.** Ed25519, with nonce anti-replay.
  This was the testnet prototype's biggest gap — there, addresses
  were just identifiers and transactions were unsigned.
- **Persistent storage.** `chain.jsonl` (append-only blocks) +
  atomic `state.json` snapshot, replayed on startup. Restarting a
  node keeps its height, balances, and invoices (verified live).
- **No faucet on mainnet.** There is deliberately no `/faucet`
  endpoint — an open faucet on a real chain is a money printer.
  Free testnet ACRD lives on the Python testnet only.

Read the full spec first: [MAINNET_SPEC.md](MAINNET_SPEC.md).

## Quick start — $0, local

```bash
cd ~/workspace/accord-mainnet

# Go 1.23+ is required (free from https://go.dev/dl/ — on this
# machine it was installed to /usr/local/go; add it to PATH if needed):
#   export PATH=$PATH:/usr/local/go/bin
#   go version   # go1.23.4 or later

# Single node (1 validator — see the note below)
./run_single.sh
# API: http://127.0.0.1:8001/status

# 3-node local network (3 validators, ports 8001/8002/8003)
./run_testnet.sh
./stop_testnet.sh
```

**Important — validator count matters:** a node only produces blocks
on its own turn. A single node with a 3-validator genesis will stall
waiting for the other two validators. So: single node = `init
--validators 1` (what `run_single.sh` does); 3-node = all three
nodes running (what `run_testnet.sh` does).

### Try the accounts flow (signed, from the CLI)

```bash
# Keys (private key files are 0600, local only — never share them)
./accord keygen --out /tmp/alice.key
./accord keygen --out /tmp/bob.key
ALICE=$(python3 -c "import json;print(json.load(open('/tmp/alice.key'))['address'])")
TREAS=./data/keys/treasury.key   # after ./run_single.sh created ./data

# Fund Alice from the treasury (treasury key is local-only, for testing)
./accord transfer --key $TREAS --to $ALICE --amount 5000

# Invoice -> pay -> reconcile (all signed)
./accord create-invoice --key /tmp/alice.key --payer <treasury-address> --amount 2500 --id INV-001 --desc "Q4 audit services"
./accord pay-invoice --key $TREAS --id INV-001 --amount 2500
./accord reconcile --key $TREAS --id INV-001

# Payroll + expense
./accord payroll --key $TREAS --pay "$ALICE:100,$BOB:50" --id PAY-001
./accord expense --key /tmp/alice.key --amount 120 --id EXP-001 --desc "Travel"
./accord balance --address $ALICE
curl -s http://127.0.0.1:8001/validate
```

## Files

| File | What it is |
|---|---|
| [MAINNET_SPEC.md](MAINNET_SPEC.md) | Full v1 spec: consensus, crypto, tx types, genesis, what is NOT in v1 |
| `go.mod` | Go module `accord`, Go 1.23, **no dependencies** |
| `crypto.go` | Ed25519 keys, `accord1...` addresses, key files (0600) |
| `tx.go` | Signed transaction model, canonical signing bytes, verification |
| `state.go` | Balances, nonces, invoices, expenses, payroll; apply/validate rules |
| `chain.go` | SHA-256 blocks, PoA round-robin, mempool, full-chain validation |
| `store.go` | `genesis.json`, `chain.jsonl`, atomic `state.json`, replay on startup |
| `node.go` | Node, 1s block production, peer sync, REST API (no faucet) |
| `main.go` | CLI: `keygen`, `init`, `node`, `balance`, `transfer`, `create-invoice`, `pay-invoice`, `reconcile`, `payroll`, `expense`, `status`, `validate` |
| `chain_test.go` | Unit tests: signing/tamper, invoice flow, double-spend, nonce replay, payroll, chain validation |
| `e2e_test.go` | End-to-end test: real node, signed invoice → pay → reconcile → payroll |
| `run_single.sh`, `run_testnet.sh`, `stop_testnet.sh` | Local run scripts ($0) |

## REST API (port 8001 by default)

`GET /status`, `/height`, `/blocks`, `/blocks/{n}`, `/validate`,
`/balance/{addr}`, `/account/{addr}`, `/invoices`, `/invoices/{id}`,
`/tx/{hash}`, `/mempool`; `POST /tx` (signed transactions only).

## Tests — verified on this machine, 2026-12-04; block-reward test added 2026-12-05, now 9/9

```bash
go test ./...
# ok  accord  1.0s
#   TestAddressDerivation, TestSignVerifyAndTamper,
#   TestInvoicePayReconcile, TestDoubleSpendAndOverspend,
#   TestNonceReplay, TestPayrollAndExpense,
#   TestChainValidationAndTamper, TestE2EFlow, TestBlockReward — 9/9 passed
#   E2E flow (signed invoice -> pay -> reconcile -> payroll,
#   overspend rejected, chain validated) in 0.93s
```

Live CLI verification (also 2026-12-04, after the genesis fix below):

- Single node, 1s blocks: transfer → create invoice → pay → reconcile
  → payroll, all confirmed in blocks 1–5, invoice `reconciled`,
  chain `valid: true`. Restarted the node — height 4, balances and
  invoice survived replay, still `valid: true`.
- 3-node testnet: tx submitted to node 2 confirmed in block 1 on
  **all three nodes** (same height, same balance, `valid: true`).

**Bugs found and fixed during verification:**

1. *Genesis replay bug* — the genesis block used a wall-clock
   timestamp, so a restart created a different genesis hash and
   replay failed with "prev hash mismatch". Fixed: genesis block
   is now deterministic (timestamp 0).
2. *Single-node stall* — a single node with a 3-validator genesis
   waits forever for the other validators' turns. Not a code bug,
   but a trap: documented above, and `run_single.sh` now always
   uses 1 validator.

## How v1 differs from the Python testnet prototype

| | Testnet prototype | Mainnet v1 (this repo) |
|---|---|---|
| Language | Python, stdlib | Go, stdlib only |
| Signing | None | Ed25519, every tx signed, nonce anti-replay |
| Storage | Single JSON chain file, state in memory | `chain.jsonl` + atomic `state.json`, replay on startup |
| Faucet | Open `/faucet` | **None** |
| Genesis | `accord-testnet-1`, demo companies | `accord-mainnet-1`, real allocations, no demo companies |
| Code | Prototype | Original, from scratch |

## Mainnet readiness checklist — still to do before any real funds move

- [ ] **Independent security audit** of this code (signing, replay,
  consensus, storage, API) — not done, not claimed.
- [ ] **Legal review** — securities / accounting / tax rules by
  jurisdiction; final genesis allocations and any team allocation.
- [ ] **Validator onboarding** — real validators generate keys
  offline, submit only public keys; replace the local `init` keys.
  Agree the validator set, governance for adding/removing
  validators, and slashing (none in v1).
- [ ] **Key custody** — HSM / hardware wallets, rotation, recovery.
  v1 key files are plain JSON on disk (local testing only).
- [ ] **Privacy** — all invoices/payroll are visible on-chain in v1.
  Decide: permissioned access, private amounts, or hash-only.
- [ ] **Settlement asset** — ACRD only, or a stablecoin for
  invoice/payroll amounts? Undecided.
- [ ] **Fees** — 0 in v1; fee economics undecided.
- [ ] **Explorer, wallets, custody** for real users; a public
  testnet pilot with one real accounts office before mainnet launch.
- [ ] **Trademark/domain clearance** for "Accord" / ACRD — not checked.

## Genesis — `accord-mainnet-1` (local v1)

1,000,000,000 ACRD, generated by `accord init` with fresh local keys:
treasury 500M, pilot/ecosystem 250M, community/airdrop 100M,
reserve 120M, validators 10M each. **These are v1 local defaults,
not final mainnet economics** — see MAINNET_SPEC.md §7.
