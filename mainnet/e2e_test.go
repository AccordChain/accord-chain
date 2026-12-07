package main

// End-to-end test for Accord Mainnet v1.
// Starts a real node (in-process HTTP server, 200ms blocks) on a
// temp data dir, then runs the full accounts flow with signed
// transactions: fund -> invoice -> pay -> reconcile -> payroll.
// The live node uses a 1-validator genesis so it produces every
// block; the 3-validator round-robin turn logic is covered by
// TestChainValidationAndTamper and the unit tests.
// Run: go test -run TestE2EFlow -v

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestE2EFlow(t *testing.T) {
	start := time.Now()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "keys"), 0755); err != nil {
		t.Fatal(err)
	}
	treasuryPriv, treasuryPub, treasuryAddr, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	vendorPriv, vendorPub, vendorAddr, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	emp1Priv, emp1Pub, emp1Addr, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	_, _, emp2Addr, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	valPriv, valPub, valAddr, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	g := &Genesis{
		ChainID: "accord-mainnet-1", CoinName: "Accord", Ticker: "ACRD",
		Decimals: 6, TotalSupply: 1_000_000_000, BlockTimeSecs: 0.2,
		Allocations: []GenesisAllocation{
			{Address: treasuryAddr, Amount: 500_000_000, Label: "treasury"},
			{Address: vendorAddr, Amount: 50_000_000, Label: "vendor"},
		},
		Validators: []GenesisValidator{
			{Address: valAddr, PublicKey: fmt.Sprintf("%x", []byte(valPub)), Name: "validator-1"},
		},
	}
	if err := saveGenesis(filepath.Join(dir, "genesis.json"), g); err != nil {
		t.Fatal(err)
	}
	if err := SaveKeyFile(filepath.Join(dir, "keys", "validator1.key"), valPriv, valPub); err != nil {
		t.Fatal(err)
	}
	node, err := NewNode(dir, 0, nil, 200*time.Millisecond, valPriv, valAddr)
	if err != nil {
		t.Fatal(err)
	}
	node.Start()
	defer node.Stop()
	srv := httptest.NewServer(node)
	defer srv.Close()
	base := srv.URL

	getJSON := func(path string, out interface{}) {
		t.Helper()
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("GET %s: %s: %s", path, resp.Status, b)
		}
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	nonceOf := func(addr string) uint64 {
		t.Helper()
		var acc struct {
			Nonce uint64 `json:"nonce"`
		}
		getJSON("/account/"+addr, &acc)
		return acc.Nonce
	}
	balanceOf := func(addr string) uint64 {
		t.Helper()
		var acc struct {
			Balance uint64 `json:"balance_base_units"`
		}
		getJSON("/balance/"+addr, &acc)
		return acc.Balance
	}
	submit := func(tx *Tx, priv ed25519.PrivateKey, pub ed25519.PublicKey) {
		t.Helper()
		tx.PublicKey = fmt.Sprintf("%x", []byte(pub))
		tx.ChainID = "accord-mainnet-1"
		if err := tx.Sign(priv); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(tx)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.Post(base+"/tx", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("POST /tx %s: %s", resp.Status, body)
		}
		// Wait for confirmation.
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			var res struct {
				Confirmed bool `json:"confirmed"`
			}
			resp, err := http.Get(base + "/tx/" + tx.Hash)
			if err == nil {
				if resp.StatusCode == http.StatusOK {
					_ = json.NewDecoder(resp.Body).Decode(&res)
				}
				resp.Body.Close()
				if res.Confirmed {
					return
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("tx %s did not confirm", tx.Hash)
	}

	// 1. Treasury funds a new account (already funded by genesis, check).
	if got := balanceOf(treasuryAddr); got != 500_000_000*UnitPerACRD {
		t.Fatalf("treasury balance %d, want %d", got, 500_000_000*UnitPerACRD)
	}
	// 2. Vendor creates invoice INV-E2E-001 for treasury, 25,000 ACRD.
	submit(&Tx{Type: TxCreateInvoice, From: vendorAddr, To: treasuryAddr, Amount: 25_000 * UnitPerACRD, InvoiceID: "INV-E2E-001", Memo: "Q4 audit services", Nonce: nonceOf(vendorAddr)}, vendorPriv, vendorPub)
	// 3. Treasury pays it.
	submit(&Tx{Type: TxPayInvoice, From: treasuryAddr, Amount: 25_000 * UnitPerACRD, InvoiceID: "INV-E2E-001", Nonce: nonceOf(treasuryAddr)}, treasuryPriv, treasuryPub)
	// 4. Reconcile it.
	submit(&Tx{Type: TxReconcile, From: treasuryAddr, InvoiceID: "INV-E2E-001", Nonce: nonceOf(treasuryAddr)}, treasuryPriv, treasuryPub)
	var inv Invoice
	getJSON("/invoices/INV-E2E-001", &inv)
	if inv.Status != InvoiceReconciled {
		t.Fatalf("invoice status %s, want reconciled", inv.Status)
	}
	if got := balanceOf(vendorAddr); got != 50_025_000*UnitPerACRD {
		t.Fatalf("vendor balance %d, want %d", got, 50_025_000*UnitPerACRD)
	}
	// 5. Payroll: treasury pays two employees.
	submit(&Tx{Type: TxPayrollBatch, From: treasuryAddr, InvoiceID: "PAY-E2E-001",
		Recipients: []Recipient{{Address: emp1Addr, Amount: 5_000 * UnitPerACRD}, {Address: emp2Addr, Amount: 4_500 * UnitPerACRD}},
		Nonce:      nonceOf(treasuryAddr)}, treasuryPriv, treasuryPub)
	if got := balanceOf(emp1Addr); got != 5_000*UnitPerACRD {
		t.Fatalf("emp1 balance %d, want %d", got, 5_000*UnitPerACRD)
	}
	if got := balanceOf(emp2Addr); got != 4_500*UnitPerACRD {
		t.Fatalf("emp2 balance %d, want %d", got, 4_500*UnitPerACRD)
	}
	// 6. Overspend must be rejected by the node (emp1 has only 5,000 ACRD).
	over := &Tx{Type: TxPayment, From: emp1Addr, To: emp2Addr, Amount: 999_000_000 * UnitPerACRD, Nonce: nonceOf(emp1Addr), ChainID: "accord-mainnet-1"}
	over.PublicKey = fmt.Sprintf("%x", []byte(emp1Pub))
	if err := over.Sign(emp1Priv); err != nil {
		t.Fatal(err)
	}
	overBody, _ := json.Marshal(over)
	resp, err := http.Post(base+"/tx", "application/json", bytes.NewReader(overBody))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("overspend tx was accepted by the node")
	}
	// 7. Chain still validates end-to-end.
	var valid struct {
		Valid bool `json:"valid"`
	}
	getJSON("/validate", &valid)
	if !valid.Valid {
		t.Fatalf("chain validation failed after e2e flow")
	}
	t.Logf("e2e flow completed in %s", time.Since(start))
}
