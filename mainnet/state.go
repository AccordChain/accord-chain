package main

// Original state model for Accord Mainnet v1.
// State is derived by replaying the chain from genesis, so the
// audit trail IS the chain. Balances, nonces, invoices, expenses
// and payroll batches live here.

import (
	"fmt"
)

type InvoiceStatus string

const (
	InvoicePending    InvoiceStatus = "pending"
	InvoicePaid       InvoiceStatus = "paid"
	InvoiceReconciled InvoiceStatus = "reconciled"
)

type Invoice struct {
	ID     string        `json:"id"`
	Issuer string        `json:"issuer"`
	Payer  string        `json:"payer"`
	Amount uint64        `json:"amount"`
	Memo   string        `json:"memo,omitempty"`
	Status InvoiceStatus `json:"status"`
}

type Expense struct {
	ID       string `json:"id"`
	Employee string `json:"employee"`
	Amount   uint64 `json:"amount"`
	Memo     string `json:"memo,omitempty"`
}

type PayrollBatch struct {
	ID         string      `json:"id"`
	Employer   string      `json:"employer"`
	Recipients []Recipient `json:"recipients"`
	Total      uint64      `json:"total"`
}

// State is the full ledger state at a given height.
type State struct {
	Balances map[string]uint64       `json:"balances"`
	Nonces   map[string]uint64       `json:"nonces"`
	Invoices map[string]Invoice      `json:"invoices"`
	Expenses map[string]Expense      `json:"expenses"`
	Payroll  map[string]PayrollBatch `json:"payroll"`
	// Rewards tracks total block rewards earned per validator address.
	Rewards map[string]uint64 `json:"rewards"`
}

func NewState() *State {
	return &State{
		Balances: map[string]uint64{},
		Nonces:   map[string]uint64{},
		Invoices: map[string]Invoice{},
		Expenses: map[string]Expense{},
		Payroll:  map[string]PayrollBatch{},
		Rewards:  map[string]uint64{},
	}
}

func (s *State) Clone() *State {
	c := NewState()
	for k, v := range s.Balances {
		c.Balances[k] = v
	}
	for k, v := range s.Nonces {
		c.Nonces[k] = v
	}
	for k, v := range s.Invoices {
		c.Invoices[k] = v
	}
	for k, v := range s.Expenses {
		c.Expenses[k] = v
	}
	for k, v := range s.Payroll {
		c.Payroll[k] = v
	}
	for k, v := range s.Rewards {
		c.Rewards[k] = v
	}
	return c
}

// ValidateTx checks a signed tx against current state without mutating it.
// Callers must have already called tx.Verify().
func (s *State) ValidateTx(t *Tx) error {
	if s.Nonces[t.From] != t.Nonce {
		return fmt.Errorf("bad nonce for %s: got %d, want %d", t.From, t.Nonce, s.Nonces[t.From])
	}
	switch t.Type {
	case TxPayment:
		if t.Amount == 0 {
			return fmt.Errorf("payment amount must be > 0")
		}
		if !IsValidAddress(t.To) {
			return fmt.Errorf("invalid recipient address")
		}
		if s.Balances[t.From] < t.Amount {
			return fmt.Errorf("insufficient balance: have %d, need %d", s.Balances[t.From], t.Amount)
		}
	case TxCreateInvoice:
		if t.Amount == 0 {
			return fmt.Errorf("invoice amount must be > 0")
		}
		if t.InvoiceID == "" {
			return fmt.Errorf("invoice id required")
		}
		if _, ok := s.Invoices[t.InvoiceID]; ok {
			return fmt.Errorf("invoice %q already exists", t.InvoiceID)
		}
		if !IsValidAddress(t.To) {
			return fmt.Errorf("invalid payer address")
		}
		if t.To == t.From {
			return fmt.Errorf("issuer and payer must differ")
		}
	case TxPayInvoice:
		inv, ok := s.Invoices[t.InvoiceID]
		if !ok {
			return fmt.Errorf("invoice %q not found", t.InvoiceID)
		}
		if inv.Status != InvoicePending {
			return fmt.Errorf("invoice %q is %s, not pending", t.InvoiceID, inv.Status)
		}
		if t.From != inv.Payer {
			return fmt.Errorf("only the invoice payer can pay it")
		}
		if t.Amount != inv.Amount {
			return fmt.Errorf("payment %d does not match invoice amount %d", t.Amount, inv.Amount)
		}
		if s.Balances[t.From] < t.Amount {
			return fmt.Errorf("insufficient balance: have %d, need %d", s.Balances[t.From], t.Amount)
		}
	case TxPayrollBatch:
		if len(t.Recipients) == 0 {
			return fmt.Errorf("payroll batch needs at least one recipient")
		}
		if _, ok := s.Payroll[t.InvoiceID]; ok {
			return fmt.Errorf("payroll batch %q already exists", t.InvoiceID)
		}
		var total uint64
		seen := map[string]bool{}
		for _, r := range t.Recipients {
			if !IsValidAddress(r.Address) {
				return fmt.Errorf("invalid payroll recipient %q", r.Address)
			}
			if r.Amount == 0 {
				return fmt.Errorf("payroll amounts must be > 0")
			}
			if seen[r.Address] {
				return fmt.Errorf("duplicate payroll recipient %q", r.Address)
			}
			seen[r.Address] = true
			total += r.Amount
			if total < r.Amount {
				return fmt.Errorf("payroll total overflow")
			}
		}
		if total == 0 || s.Balances[t.From] < total {
			return fmt.Errorf("insufficient balance for payroll total %d", total)
		}
	case TxSubmitExpense:
		if t.Amount == 0 {
			return fmt.Errorf("expense amount must be > 0")
		}
		if t.InvoiceID == "" {
			return fmt.Errorf("expense id required")
		}
		if _, ok := s.Expenses[t.InvoiceID]; ok {
			return fmt.Errorf("expense %q already exists", t.InvoiceID)
		}
	case TxReconcile:
		if t.InvoiceID != "" {
			inv, ok := s.Invoices[t.InvoiceID]
			if !ok {
				return fmt.Errorf("invoice %q not found", t.InvoiceID)
			}
			if inv.Status != InvoicePaid {
				return fmt.Errorf("invoice %q is %s, not paid", t.InvoiceID, inv.Status)
			}
		}
		// Empty InvoiceID reconciles all paid invoices for From; always valid.
	default:
		return fmt.Errorf("unknown tx type %q", t.Type)
	}
	return nil
}

// ApplyTx validates and applies a tx, mutating state. It assumes
// Verify() has passed; it re-checks state validity.
func (s *State) ApplyTx(t *Tx) error {
	if err := s.ValidateTx(t); err != nil {
		return err
	}
	switch t.Type {
	case TxPayment:
		s.Balances[t.From] -= t.Amount
		s.Balances[t.To] += t.Amount
	case TxCreateInvoice:
		s.Invoices[t.InvoiceID] = Invoice{ID: t.InvoiceID, Issuer: t.From, Payer: t.To, Amount: t.Amount, Memo: t.Memo, Status: InvoicePending}
	case TxPayInvoice:
		inv := s.Invoices[t.InvoiceID]
		s.Balances[t.From] -= t.Amount
		s.Balances[inv.Issuer] += t.Amount
		inv.Status = InvoicePaid
		s.Invoices[t.InvoiceID] = inv
	case TxPayrollBatch:
		var total uint64
		for _, r := range t.Recipients {
			s.Balances[t.From] -= r.Amount
			s.Balances[r.Address] += r.Amount
			total += r.Amount
		}
		s.Payroll[t.InvoiceID] = PayrollBatch{ID: t.InvoiceID, Employer: t.From, Recipients: append([]Recipient(nil), t.Recipients...), Total: total}
	case TxSubmitExpense:
		s.Expenses[t.InvoiceID] = Expense{ID: t.InvoiceID, Employee: t.From, Amount: t.Amount, Memo: t.Memo}
	case TxReconcile:
		if t.InvoiceID != "" {
			inv := s.Invoices[t.InvoiceID]
			inv.Status = InvoiceReconciled
			s.Invoices[t.InvoiceID] = inv
		} else {
			for id, inv := range s.Invoices {
				if inv.Status == InvoicePaid && (inv.Payer == t.From || inv.Issuer == t.From) {
					inv.Status = InvoiceReconciled
					s.Invoices[id] = inv
				}
			}
		}
	}
	s.Nonces[t.From]++
	return nil
}
