# Accord Wallet — Chrome Extension (Manifest V3)

A wallet for **Accord Chain (ACRD)**, the original Accord mainnet v1 (Go, `accord-mainnet-1`).
Free, open, no accounts, no servers. Your keys are generated and stored only
in your own browser.

## What it does

- **Create wallet** — fresh Ed25519 keypair, generated in the extension.
  Address = `accord1` + hex of the first 20 bytes of SHA-256(public key),
  exactly as the Go mainnet derives it.
- **Import wallet** — paste a 64-char seed hex or a Go key-file JSON
  (`{"private_key_hex": ..., "public_key_hex": ..., "address": ...}`).
- **Download key file** — saves the Go-format JSON so the same key works
  with the Go CLI (`accord`).
- **Balance & nonce** — `GET /balance/<address>` and `GET /account/<address>`
  on the node URL you enter (default `http://127.0.0.1:8001`).
- **Send ACRD** — to any `accord1…` address, with an optional memo. Fee is
  always 0 in mainnet v1. 1 ACRD = 1,000,000 base units (6 decimals).
- **Invoices** — create invoice, pay invoice, reconcile (one invoice, or all
  paid invoices), plus a payroll batch (`address:amount` per line).
- **Activity** — every transaction you send, with its hash, block and status.
- **Demo mode** — a clearly labelled in-browser simulation (100,000 demo ACRD,
  fake blocks) for trying the wallet when no node is reachable. Demo ACRD is
  not real and cannot be sent to a real chain.

## How signing works (matches the Go mainnet exactly)

The signing payload is the Go `encoding/json` encoding of the transaction
(fields in order `type, from, to?, amount?, invoice_id?, memo?,
recipients?, nonce, fee, public_key`, with `signature` and `hash` omitted),
`hash` = SHA-256 hex of that payload, `signature` = Ed25519 over the
payload, hex encoded. The extension carries a vendored pure-JavaScript
Ed25519 implementation (`ed25519.js`, BigInt arithmetic, WebCrypto digests —
no remote code). It was verified against Go's own `crypto/ed25519`:
RFC 8032 test vectors 1 and 2 reproduce exactly, and Go verified a
signature produced by this JavaScript code (`ed25519.Verify` = true).
The signed transaction is POSTed to `/tx` and polled at `/tx/<hash>` until
the node confirms it in a block.

## Load it free (unpacked — $0)

1. Open Chrome (or any Chromium browser) and go to `chrome://extensions`.
2. Turn on **Developer mode** (top right).
3. Click **Load unpacked** and select the `extension/` folder in this
   repository (`~/workspace/accord-wallet/extension/`).
4. Click the **Accord Wallet** icon in the toolbar (pin it if needed).

To update after a code change: open `chrome://extensions` and click the
reload icon on the Accord Wallet card.

## Using it

1. **Start an Accord node first** — the wallet only works when a node is
   running and reachable from your browser:
   - Local: `cd ~/workspace/accord-mainnet && ./run_single.sh`
     (node at `http://127.0.0.1:8001`, the wallet's default), or
   - Public: an Oracle Always Free VPS node — enter its URL as
     `http://<VPS-public-IP>:8001` in the wallet's Node URL field.
   - No node yet? Turn on **Demo mode** in the wallet to try everything
     with simulated funds.
2. **Create a wallet** in the popup, then **Download key file** immediately
   and store it somewhere safe (USB stick, password manager, paper).
3. **Get ACRD**: on mainnet, ACRD only exists in the genesis allocations
   (treasury / ecosystem / community / reserve / validators). There is no
   faucet on mainnet. A transfer from an allocation holder is how a new
   wallet gets funded. On a local test node, fund it from the treasury with
   the Go CLI.
4. **Send / invoice / reconcile** from the popup tabs. Each action shows its
   transaction hash and the block it confirmed in.

## Publishing — NOT published (and why)

Publishing to the **Chrome Web Store costs a $5 one-time developer fee**
and needs a review, so this extension is **not published there**. Loading
unpacked (above) is the free route and works the same for personal use.
Do not pay anyone to publish it for you, and never install a copy of
"Accord Wallet" from an unknown source — verify the code here first.

## Files

| File | What it is |
| --- | --- |
| `manifest.json` | Manifest V3: popup action, `storage` permission, host access for node URLs |
| `popup.html` / `popup.css` / `popup.js` | The wallet popup (380px) |
| `ed25519.js` | Vendored pure-JS Ed25519 + Go-compatible tx signing (no remote code) |
| `icons/icon16.png`, `icon48.png`, `icon128.png` | Navy/gold Accord icons |
| `README.md` | This file |
| `SECURITY.md` | Key safety, backup, and audit status |

## Honest status

- Mainnet v1 code is original Go, `go test` 9/9 passing, re-verified
  5 Dec 2026 — but it has **no independent security audit yet**.
- The wallet has **no audit either**. Use it with small amounts first.
- Do not use it for real company money until the chain is audited and a
  public node, explorer and listing path exist. See `SECURITY.md`.
