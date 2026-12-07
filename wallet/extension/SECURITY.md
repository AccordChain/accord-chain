# Accord Wallet — Security

## How keys are handled

- Your keypair is generated **inside the extension** with
  `crypto.getRandomValues` (32-byte Ed25519 seed). The seed is stored only
  in `chrome.storage.local` on your own machine.
- The private key / seed is **never sent anywhere**. The only thing that
  leaves the browser is a *signed transaction* (public key, address, amount,
  signature, hash) sent to the node URL you entered.
- The key file you download (`accord-wallet-key.json`) uses the same format
  as the Go CLI: `{"private_key_hex": <seed hex>, "public_key_hex": ...,
  "address": "accord1..."}`. It works with `accord` CLI commands too.

## Backup — do this first

1. Create the wallet, then immediately click **Download key file**.
2. Copy that file to **two separate safe places** (e.g. encrypted USB +
   password manager). A paper copy of the 64-char seed hex also works.
3. **"Forget wallet" erases the key from the browser.** Without the key
   file or seed, the funds in that address are gone forever. There is no
   "forgot password" and nobody can recover it for you.

## Never share

- **Never share your seed / private key / key file** with anyone — not
  support, not a "validator", not a Telegram admin, not us. Anyone with the
  seed controls the funds.
- Accord staff will never ask for your seed. Anyone who does is a scammer.
- Your **address and public key are safe to share** — they are how people
  pay you.

## Risks you should know

- **No audit yet.** Neither the mainnet v1 chain nor this wallet has had an
  independent security audit. The signing code was verified against Go's
  own `crypto/ed25519` (RFC 8032 vectors + a Go-verified signature), but
  verification is not an audit.
- **Browser risk.** A malicious extension, malware on your computer, or a
  compromised browser profile could read `chrome.storage.local`. Keep your
  machine and browser clean, and keep large holdings offline (e.g. a key
  generated on an offline machine, used only to sign).
- **Node risk.** The wallet trusts the node URL you enter for balances and
  for submitting transactions. A malicious node can lie about your balance
  or refuse transactions — it cannot forge your signature or spend your
  funds. Only connect to nodes you run or trust, and use HTTPS where
  possible (local `http://127.0.0.1:8001` is safe because it never leaves
  your machine).
- **Demo mode is not real.** Demo balances and confirmations are simulated
  in the browser. They have no value and cannot be moved to a real chain.
- **Testnet vs mainnet.** This wallet targets mainnet v1
  (`accord-mainnet-1`). Testnet ACRD (`accord-testnet-1`) has no value.

## Reporting a problem

If you find a security issue, do not post the details publicly. Tell the
Accord Chain team privately first, with steps to reproduce, so it can be
fixed before anyone else is affected.
