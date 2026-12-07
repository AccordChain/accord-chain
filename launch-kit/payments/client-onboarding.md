# Payments & client onboarding — Accord Chain

**Cost: $0 for the pilot.** The pilot runs on testnet, with testnet ACRD only — no real money moves, so no payment gateway is needed at all for the pilot. Do **not** set up a paid gateway, merchant account, or exchange listing for the testnet. The paid options below are for *later*, after an audit and legal review, and are listed only so you know the path — do not open them now.

## 1. Demo request form — copy (use Google Forms, free)

Create a free Google Form titled **"Accord Chain — request a demo"** with these fields:

1. Your name
2. Work email
3. Company name
4. Company size (drop-down: under $100M / $100M–$1B / $1B–$10B / $10B+)
5. Your role (CFO / Controller / Head of Accounts / Finance Ops / Other)
6. Biggest accounts headache (drop-down: Invoicing & payments / Reconciliation & audit / Payroll & expenses / All of them)
7. How long does month-end reconciliation take today? (drop-down: hours / days / over a week)
8. How many invoices does your team process a month? (optional, number)
9. Two times that work for a 10-minute demo (with timezone)
10. Anything we should show with your kind of numbers? (short text)

Form confirmation message (copy):
> Thank you — we'll reply within 1 working day with a demo time. The demo is 10 minutes, on testnet, with your kind of numbers. No real money, no sign-up, no card.

Link the form from: X bio, Telegram channel pinned post, Discord `#🏢-pilot-program`, and the Accord dashboard.

## 2. How a client tries the testnet demo (the 3-minute path)

No install, no account, no payment — this is the path you walk a client through on a call, or they follow alone:

1. **You** start the node: `cd ~/workspace/accord-chain && ./run_single.sh` — dashboard at `http://127.0.0.1:8001/` (for a remote demo, share your screen; do not expose the node to the public internet).
2. **Client watches / clicks:** dashboard → Step 1 create invoice (Globex → Acme, 25,000 ACRD) → Step 2 pay it (1 click) → Step 3 reconcile (1 click) → audit trail shows the full history.
3. **Bonus:** payroll batch pays a whole team in one transaction; `GET /validate` proves the chain's hashes and links.
4. End with the pilot question: *"If this ran with your invoice shapes, what would you test first?"*

## 3. Pilot onboarding checklist (2-week, free, testnet only)

**Before the pilot:**
- [ ] Signed (even by email) pilot note: testnet only, no real money, data is anonymised, either side can stop any time.
- [ ] One named contact on the client side (Head of Accounts / Controller) + one on Accord's side (david).
- [ ] Agree the test data: 5–10 real invoice *shapes* (amounts, vendors, terms) with names/amounts anonymised — never real bank details.
- [ ] Agree success criteria in writing, e.g. "reconcile 10 test invoices in under 5 minutes" and "audit trail shows every step".

**During the pilot (30 min/week):**
- [ ] Week 1: demo with their shapes → they try invoice → pay → reconcile themselves.
- [ ] Week 2: payroll + expenses with their shapes → they try a payroll batch.
- [ ] Collect feedback in writing: what saved time, what was confusing, what would stop them using it.

**After the pilot:**
- [ ] Honest verdict, in writing: "Would you pay for this? What would it need first?"
- [ ] If yes: discuss a paid pilot / mainnet plan *with legal and audit advice first* — do not take real money before then.
- [ ] If no: record why, thank them, keep the relationship — a "no, because X" is the most valuable feedback.

## 4. $0 payment path — now and later

**Now (testnet pilot): no payment path needed.** The client pays nothing, Accord charges nothing, no money moves. Say this explicitly in every pilot message — it removes the biggest objection.

**Later (only after audit + legal review — do not do this now):**
- Free-to-open options to evaluate then, not now: Stripe (no monthly fee, per-transaction fee only, for card payments), bank transfer / invoicing for enterprise pilots (no gateway needed), and crypto payment only on mainnet with proper custody and compliance advice.
- Never: paid payment gateways, paid invoicing tools, or exchange listings before the chain is audited and the legal position is clear in each jurisdiction.

## 5. What to say about price (pilot stage)

> "The pilot is free, on testnet, and no real money moves. If it works for you, we'll talk about pricing *after* the pilot, based on what it actually saved you — and only after the chain is audited. Right now I'm not selling you anything; I'm asking you to test it."
