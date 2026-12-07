# Accord Chain — Mainnet v1 Specification

**Status:** v1 implementation, local-only. **Not audited. Not production-ready.
No real money until an independent security audit, legal review, and
validator onboarding are complete.**

This is an original implementation, written from scratch in Go (standard
library only). It is **not** a fork of Cosmos SDK, Substrate, Ethereum,
or any other chain, and it does not copy the Python testnet prototype
(`~/workspace/accord-chain/`). The prototype was used only as a
reference for the *transaction types* — the code, cryptography, storage,
and consensus here are new.

## 1. Identity

| Field | Value |
|---|---|
| Chain | Accord Chain |
| Chain ID | `accord-mainnet-1` |
| Native coin | Accord |
| Ticker | ACRD |
| Decimals | 6 (1 ACRD = 1,000,000 base units) |
| Total supply | 1,000,000,000 ACRD = 1,000,000,000,000,000 base units |
| Consensus | Proof-of-Authority (PoA), round-robin |
| Target block time | 1 second |
| Language | Go 1.23+, standard library only — no third-party dependencies |

## 2. Why PoA, why 1s blocks

Accord is an enterprise accounts chain, not a permissionless
proof-of-work network. Its first users are known companies' accounts
offices, so the v1 trust model is explicit: a small set of named,
accountable validators produces blocks in turn. That gives:

- **1-second finality for the demo flows** — invoice → pay → reconcile
  in ~3 seconds, matching the "1–2 clicks" promise.
- **No mining cost** — $0 to run, consistent with the project's budget.
- **Accountability** — a validator that signs a bad block is
  identifiable by its public key and can be removed by governance
  (governance itself is *not* in v1 — see §9).

Why not faster than 1s? Below ~1s, the round-robin turn, the 1s peer
sync loop, and HTTP overhead start to dominate, and a missed turn
stalls the chain until the next validator's slot. 1s is the measured
sweet spot for this implementation (the Python prototype measured the
same). A future version with real BFT consensus could go faster; v1
does not pretend to.

## 3. Cryptography

- **Signatures:** Ed25519 (Go `crypto/ed25519`, standard library).
  Every transaction is signed by the sender's private key. Unsigned
  transactions are rejected — this was the Python testnet's biggest gap.
- **Key generation:** `accord keygen` generates a fresh Ed25519 keypair
  from `crypto/rand`. Private keys are stored as a JSON file with
  mode `0600` (`{"private_key_hex": "...", "public_key_hex": "...",
  "address": "..."}`), never transmitted to a node, never logged.
- **Addresses:** `accord1` + hex of the first 20 bytes of
  `SHA-256(public_key)`. Example: `accord1` + 40 hex characters.
  The address is *derived* from the public key, so a node can verify
  that a transaction's `from` address matches its `public_key` field
  without trusting the sender.
- **Transaction hash:** `SHA-256` of the canonical signing bytes
  (see §5). The hash is the transaction ID.
- **Block hash:** `SHA-256` of the canonical block header +
  transaction hashes. Each block also carries the validator's Ed25519
  signature over its hash; `Validate()` checks it.
- **Key management (warning):** v1 key files are plain JSON on disk.
  That is acceptable for local testing only. Production needs hardware
  wallets / HSMs / proper custody, key rotation, and a recovery
  procedure — none of which are in v1.

## 4. Blocks

```
Block {
  index        uint64
  timestamp    int64   // Unix nanoseconds, validator's clock
  prev_hash    string  // hex SHA-256 of previous block; "0" for genesis
  validator    string  // address of the block producer
  tx_root      string  // SHA-256 of concatenated tx hashes
  txs          []Tx
  hash         string  // SHA-256 of canonical header + tx hashes
  signature    string  // validator's Ed25519 signature over hash
}
```

- Genesis block (index 0) has no transactions; state is initialised
  from the genesis allocations in `genesis.json`.
- The validator for block `n` (n ≥ 1) is `validators[n % len(validators)]`.
  A block from any other validator is invalid.
- Empty blocks are produced when the mempool is empty (after a short
  idle timeout), so the chain keeps ticking and height is a liveness
  signal. This matches the prototype's behaviour and keeps the
  3-node sync test meaningful.
- **No reorgs in v1:** the longest valid chain wins on sync; a node
  only replaces its chain with a strictly longer, fully-validated one.

## 5. Transactions

All amounts are integer base units (1 ACRD = 1,000,000). Decimal
amounts are parsed by the CLI only.

```
Tx {
  type       string   // payment | create_invoice | pay_invoice |
                     // payroll_batch | submit_expense | reconcile
  from       string   // accord1... address (must match public_key)
  to         string   // recipient, or "" where not applicable
  amount     uint64   // base units; 0 where not applicable
  invoice_id string   // create_invoice / pay_invoice / reconcile
  memo       string   // description / expense description
  recipients []Recipient{address, amount} // payroll_batch only
  nonce      uint64   // sender's next nonce; prevents replay
  fee        uint64   // must be 0 in v1 (see below)
  public_key string   // hex Ed25519 public key
  signature  string   // hex Ed25519 signature over signing bytes
  hash       string   // hex SHA-256 of signing bytes
}
```

**Signing bytes** are the JSON encoding of the transaction with
`signature` and `hash` omitted, fields in struct order. Go's
`encoding/json` marshals struct fields in declaration order, so this
is deterministic across nodes.

**Fees:** `fee` must be 0 in v1. A fee market is future work; charging
fees before the economics are decided would silently change balances
in the demo. The field exists so the format does not have to change
when fees arrive.

### Transaction types

| Type | Effect | Validation |
|---|---|---|
| `payment` | `from` → `to`, `amount` | signed, nonce, balance ≥ amount, amount > 0 |
| `create_invoice` | Creates invoice `invoice_id` (issuer=`from`, payer=`to`, amount, memo), status `pending` | signed, nonce, invoice ID unused, amount > 0, payer ≠ issuer |
| `pay_invoice` | Payer pays issuer the invoice amount; invoice → `paid` | signed, nonce, invoice exists and is `pending`, `from` == invoice payer, amount == invoice amount, balance sufficient |
| `payroll_batch` | Employer (`from`) pays each recipient in `recipients` | signed, nonce, batch ID in `memo` or `invoice_id` unused as batch ID, total > 0, balance ≥ total, no duplicate recipient, no zero amounts |
| `submit_expense` | Records expense `invoice_id` as expense ID (employee=`from`, amount, memo) | signed, nonce, expense ID unused, amount > 0. No funds move — approval/payment is a separate `payment` tx. |
| `reconcile` | Paid invoice → `reconciled`; or, with empty `invoice_id`, all `paid` invoices for `from` | signed, nonce, invoice exists and is `paid` (single mode) |

**Nonce / replay:** each account has a nonce starting at 0. A tx is
valid only if `nonce == account.nonce`, and applying it increments
the nonce. A replayed tx therefore fails, as does any tx with a
future nonce. **Double-spend / overspend:** balances are checked
against the *current* state at apply time, and the mempool also
checks against pending txs from the same sender, so two txs that
together exceed the balance cannot both enter a block.

## 6. State model

State is derived by replaying the chain from genesis, so the audit
trail *is* the chain:

```
State {
  balances map[address]uint64
  nonces   map[address]uint64
  invoices map[id]Invoice{ID, Issuer, Payer, Amount, Memo, Status}
  expenses map[id]Expense{ID, Employee, Amount, Memo}
  payroll  map[id]PayrollBatch{ID, Employer, Recipients, Total}
}
```

Invoice status: `pending` → `paid` → `reconciled`. No other
transitions are allowed. Payroll batches and expenses are append-only
records; they are never deleted.

## 7. Genesis — `accord-mainnet-1` (real genesis, distinct from testnet)

Total supply 1,000,000,000 ACRD. The *local* genesis generated by
`accord init` allocates:

| Allocation | ACRD |
|---|---|
| Treasury | 500,000,000 |
| Pilot / ecosystem | 250,000,000 |
| Community / airdrop | 100,000,000 |
| Reserve | 120,000,000 |
| Validators (3 × 10,000,000) | 30,000,000 |
| **Total** | **1,000,000,000** |

These are the *v1 local* allocations. They are **not** final
mainnet economics: the treasury key, the pilot/ecosystem split, and
any team allocation are decisions for david + legal review before
any real genesis is published. The testnet's demo allocations
(Acme Corp 100M, Globex 50M, payroll pool 100M) are **not** carried
over — mainnet genesis has no demo companies in it.

`accord init` generates fresh validator keys locally and writes
`genesis.json` with their *public* keys / addresses. Private keys
stay in `data/keys/` on the operator's machine. **Never publish a
genesis that contains private keys, and never reuse the local
`init` keys for a real network** — real validators generate their
own keys offline and submit only public keys.

## 8. Storage, API, peers

- **Storage (persistent, not in-memory only):** each node's data
  directory holds `genesis.json`, `chain.jsonl` (one JSON block per
  line, appended on commit), and `state.json` (atomic snapshot
  after each block, written via temp file + rename). On startup the
  node replays `chain.jsonl` from genesis to rebuild state, then
  verifies it against `state.json` if present. Deleting the data
  directory is a fresh start — there is no other copy.
- **REST API:** `GET /status`, `/height`, `/blocks`, `/blocks/{n}`,
  `/validate`, `/balance/{addr}`, `/account/{addr}`, `/invoices`,
  `/invoices/{id}`, `/tx/{hash}`, `/mempool`; `POST /tx` (signed tx
  only). **There is no `/faucet` endpoint on mainnet** — a faucet
  is a testnet-only concept, and an open faucet on a real chain is
  a money printer. Free testnet ACRD is available on the Python
  testnet only, via its faucet / Telegram airdrop.
- **Peer sync:** every 1s a node asks each peer for `/height`; if a
  peer is ahead it downloads `/blocks`, validates the full chain,
  and adopts it only if it is longer *and* valid. Mempool entries
  are synced every round, so a tx sent to any node reaches the turn
  validator.
- **CLI wallet (`accord` binary):** `keygen`, `init`, `node`,
  `balance`, `transfer`, `create-invoice`, `pay-invoice`,
  `reconcile`, `payroll`, `expense`, `status`. Every mutating
  command signs locally with `--key` — the private key never
  leaves the operator's machine.

## 9. What is NOT in v1 (open decisions)

- **Privacy:** all invoices, payroll amounts, and balances are
  visible on-chain. Enterprise payroll/invoices need permissioned
  access, private amounts, or hash-only on-chain records. Undecided.
- **Settlement asset:** ACRD only, or a stablecoin for invoice /
  payroll amounts? Undecided. v1 settles in ACRD.
- **Fees:** 0 in v1 (see §5). Fee economics undecided.
- **Governance / validator set changes:** the validator set is
  fixed at genesis in v1. Adding/removing validators needs a
  governance mechanism — not in v1.
- **Slashing:** a validator signing an invalid block is rejected,
  but there is no economic slashing in v1.
- **Audit, legal, explorer, custody:** none done. See README's
  readiness checklist — these must happen before any real funds move.
- **Exchange listing / real value:** ACRD on mainnet v1 has no
  listing and no price. Do not represent testnet or local v1 ACRD
  as having monetary value.

## 10. How v1 differs from the Python testnet prototype

| | Testnet prototype | Mainnet v1 (this repo) |
|---|---|---|
| Language | Python, stdlib | Go, stdlib only |
| Signing | None — addresses are identifiers | Ed25519, every tx signed, nonce anti-replay |
| Storage | Single JSON chain file, state in memory | `chain.jsonl` + atomic `state.json` snapshot, replay on startup |
| Faucet | Open `/faucet` endpoint | **None** — mainnet has no faucet |
| Genesis | `accord-testnet-1`, demo companies | `accord-mainnet-1`, real allocations, no demo companies |
| Code | Prototype | Original, from scratch |
| Audit | None | None yet — required before real funds |

## Validator rewards (v1.1)

- Each block (index > 0) pays its producer **5 ACRD** by default (`block_reward_acrd` in genesis).
- Paid from the genesis allocation labelled `"reserve"` (120M ACRD in v1) — total supply stays 1,000,000,000 ACRD, never inflated.
- If the reserve is empty, the block is still valid and pays 0.
- Earnings are tracked in state (`rewards` per validator) and reproduced on replay, so every node agrees on them. `/status` reports `block_reward_acrd` and `rewards_earned_acrd`.
- Only genesis-listed validators can produce blocks (permissioned PoA). See RUN_NODE.md for how to run a node and earn.

## v1.3 production hardening (Dec 2026)

- Block size cap: 500 txs/block, enforced as a consensus rule in
  ProduceBlock and ApplyBlock (oversized blocks rejected).
- POST /tx request body capped at 1 MB.
- Graceful shutdown: SIGINT/SIGTERM stops block production and the
  HTTP server cleanly; state is persisted per block, restart replays
  and validates.
- Block production: a block is produced 1s after pending txs arrive;
  when idle, an empty block is produced every 30s (saves disk).
- Production runbook: PRODUCTION.md — fresh genesis procedure, systemd,
  TLS via Caddy (free), backups (`scripts/backup-chain.sh`), monitoring
  (`scripts/monitor-node.sh`), validator-add procedure, incident response.
- Still external (not done by code): independent security audit,
  multi-organisation validator set, exchange listing, privacy design.
