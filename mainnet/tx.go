package main

// Original transaction model for Accord Mainnet v1.
// Every transaction is Ed25519-signed; unsigned or replayed
// transactions are rejected. Amounts are integer base units
// (1 ACRD = 1,000,000 base units, 6 decimals).

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

const (
	UnitPerACRD uint64 = 1_000_000
	TotalSupply uint64 = 1_000_000_000_000_000 // 1B ACRD in base units
)

const (
	TxPayment       = "payment"
	TxCreateInvoice = "create_invoice"
	TxPayInvoice    = "pay_invoice"
	TxPayrollBatch  = "payroll_batch"
	TxSubmitExpense = "submit_expense"
	TxReconcile     = "reconcile"
)

type Recipient struct {
	Address string `json:"address"`
	Amount  uint64 `json:"amount"`
}

// Tx is a signed Accord transaction. Signing bytes are the JSON
// encoding of this struct with Signature and Hash omitted; Go
// marshals struct fields in declaration order, so the encoding
// is deterministic across nodes.
type Tx struct {
	Type       string      `json:"type"`
	From       string      `json:"from"`
	To         string      `json:"to,omitempty"`
	Amount     uint64      `json:"amount,omitempty"`
	InvoiceID  string      `json:"invoice_id,omitempty"`
	Memo       string      `json:"memo,omitempty"`
	Recipients []Recipient `json:"recipients,omitempty"`
	Nonce      uint64      `json:"nonce"`
	Fee        uint64      `json:"fee"`
	PublicKey  string      `json:"public_key"`
	// ChainID binds the signature to one chain (v1.2 audit fix): a tx
	// signed for accord-mainnet-1 cannot be replayed on the testnet
	// or any other Accord chain. It is part of the signed payload.
	ChainID   string `json:"chain_id,omitempty"`
	Signature string `json:"signature,omitempty"`
	Hash      string `json:"hash,omitempty"`
}

// signingPayload returns the canonical bytes that are signed / hashed.
func (t *Tx) signingPayload() ([]byte, error) {
	c := *t
	c.Signature = ""
	c.Hash = ""
	return json.Marshal(c)
}

// Sign computes Hash and Signature with priv. PublicKey and From
// must already be set correctly by the caller.
func (t *Tx) Sign(priv ed25519.PrivateKey) error {
	payload, err := t.signingPayload()
	if err != nil {
		return err
	}
	t.Hash = sha256Hex(payload)
	t.Signature = hex.EncodeToString(ed25519.Sign(priv, payload))
	return nil
}

// Verify checks: public key derives From, hash matches the payload,
// and the signature is valid. It does NOT check nonce/balance —
// that is state validation in state.go.
func (t *Tx) Verify() error {
	if t.Type != TxPayment && t.Type != TxCreateInvoice && t.Type != TxPayInvoice &&
		t.Type != TxPayrollBatch && t.Type != TxSubmitExpense && t.Type != TxReconcile {
		return fmt.Errorf("unknown tx type %q", t.Type)
	}
	if !IsValidAddress(t.From) {
		return fmt.Errorf("invalid from address %q", t.From)
	}
	pub, err := ParsePublicKey(t.PublicKey)
	if err != nil {
		return fmt.Errorf("invalid public key: %w", err)
	}
	if AddressFor(pub) != t.From {
		return fmt.Errorf("public key does not match from address")
	}
	if t.Fee != 0 {
		return fmt.Errorf("fee must be 0 in mainnet v1")
	}
	if t.ChainID == "" {
		return fmt.Errorf("chain_id is required (v1.2): tx must be signed for one chain")
	}
	payload, err := t.signingPayload()
	if err != nil {
		return err
	}
	if sha256Hex(payload) != t.Hash {
		return fmt.Errorf("tx hash mismatch")
	}
	sig, err := hex.DecodeString(t.Signature)
	if err != nil {
		return fmt.Errorf("invalid signature hex: %w", err)
	}
	if !ed25519.Verify(pub, payload, sig) {
		return fmt.Errorf("invalid signature")
	}
	return nil
}
