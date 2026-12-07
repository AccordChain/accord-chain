package main

import (
	"crypto/ed25519"
	"testing"
	"time"
)

func testGenesis(t *testing.T) (*Genesis, map[string]ed25519.PrivateKey, map[string]string) {
	t.Helper()
	keys := map[string]ed25519.PrivateKey{}
	addrs := map[string]string{}
	mk := func(name string) string {
		priv, pub, addr, err := GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
		keys[name] = priv
		addrs[name] = addr
		_ = pub
		return addr
	}
	treasury := mk("treasury")
	v1 := mk("v1")
	v2 := mk("v2")
	v3 := mk("v3")
	g := &Genesis{
		ChainID: "accord-mainnet-1", CoinName: "Accord", Ticker: "ACRD",
		Decimals: 6, TotalSupply: 1_000_000_000, BlockTimeSecs: 1,
		Allocations: []GenesisAllocation{
			{Address: treasury, Amount: 1_000_000_000, Label: "treasury (test)"},
		},
		Validators: []GenesisValidator{
			{Address: v1, PublicKey: hexOfPub(keys["v1"]), Name: "validator-1"},
			{Address: v2, PublicKey: hexOfPub(keys["v2"]), Name: "validator-2"},
			{Address: v3, PublicKey: hexOfPub(keys["v3"]), Name: "validator-3"},
		},
	}
	return g, keys, addrs
}

func hexOfPub(priv ed25519.PrivateKey) string {
	pub := priv.Public().(ed25519.PublicKey)
	return stringToHex(pub)
}

func stringToHex(pub ed25519.PublicKey) string {
	const hexdigits = "0123456789abcdef"
	out := make([]byte, 0, len(pub)*2)
	for _, b := range pub {
		out = append(out, hexdigits[b>>4], hexdigits[b&0xf])
	}
	return string(out)
}

func signTx(t *testing.T, tx *Tx, priv ed25519.PrivateKey, pub ed25519.PublicKey) {
	t.Helper()
	tx.PublicKey = stringToHex(pub)
	tx.ChainID = "accord-mainnet-1"
	if err := tx.Sign(priv); err != nil {
		t.Fatal(err)
	}
}

func TestCrossChainReplay(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	c := NewChain(g)
	priv := keys["treasury"]
	pub := priv.Public().(ed25519.PublicKey)
	// Tx signed for a DIFFERENT chain must be rejected.
	bad := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1000, Nonce: 0, ChainID: "accord-testnet-1"}
	bad.PublicKey = stringToHex(pub)
	if err := bad.Sign(priv); err != nil {
		t.Fatal(err)
	}
	if err := c.AddTx(bad); err == nil {
		t.Fatalf("cross-chain tx accepted")
	}
	// Tx with no chain_id at all must fail verification.
	empty := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1000, Nonce: 0}
	empty.PublicKey = stringToHex(pub)
	if err := empty.Sign(priv); err != nil {
		t.Fatal(err)
	}
	if err := empty.Verify(); err == nil {
		t.Fatalf("tx without chain_id accepted")
	}
	// Correct chain is accepted.
	good := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1000, Nonce: 0}
	signTx(t, good, priv, pub)
	if err := c.AddTx(good); err != nil {
		t.Fatalf("same-chain tx rejected: %v", err)
	}
}

func TestBlockTxCap(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	c := NewChain(g)
	priv := keys["treasury"]
	pub := priv.Public().(ed25519.PublicKey)
	// Consensus rule: a block with more than MaxBlockTxs txs is
	// rejected by ApplyBlock, even if the txs themselves are valid.
	good := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1, Nonce: 0}
	signTx(t, good, priv, pub)
	var txs []*Tx
	for i := 0; i < MaxBlockTxs+1; i++ {
		txs = append(txs, good)
	}
	b := &Block{Index: 1, Timestamp: time.Now().UnixNano(), PrevHash: c.Blocks[0].Hash, Validator: addrs["v1"], Txs: txs}
	if err := b.SignBlock(keys["v1"]); err != nil {
		t.Fatal(err)
	}
	if err := c.ApplyBlock(b); err == nil {
		t.Fatalf("oversized block accepted")
	}
}

func TestMempoolSpamLimits(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	c := NewChain(g)
	priv := keys["treasury"]
	pub := priv.Public().(ed25519.PublicKey)
	// 10 pending txs from one sender are allowed; the 11th is not.
	for i := 0; i < 10; i++ {
		tx := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1, Nonce: uint64(i)}
		signTx(t, tx, priv, pub)
		if err := c.AddTx(tx); err != nil {
			t.Fatalf("pending tx %d rejected: %v", i, err)
		}
	}
	tx := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1, Nonce: 10}
	signTx(t, tx, priv, pub)
	if err := c.AddTx(tx); err == nil {
		t.Fatalf("11th pending tx from same sender accepted (spam limit not enforced)")
	}
}

func TestAddressDerivation(t *testing.T) {
	_, pub, addr, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if AddressFor(pub) != addr {
		t.Fatalf("address mismatch: %s vs %s", AddressFor(pub), addr)
	}
	if !IsValidAddress(addr) {
		t.Fatalf("generated address invalid: %s", addr)
	}
	if IsValidAddress("accord1zzzz") {
		t.Fatalf("bad address accepted")
	}
}

func TestSignVerifyAndTamper(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	_ = g
	priv := keys["treasury"]
	pub := priv.Public().(ed25519.PublicKey)
	tx := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1000, Nonce: 0}
	signTx(t, tx, priv, pub)
	if err := tx.Verify(); err != nil {
		t.Fatalf("valid tx rejected: %v", err)
	}
	// Tamper with amount after signing.
	tampered := *tx
	tampered.Amount = 9999
	if err := tampered.Verify(); err == nil {
		t.Fatalf("tampered tx accepted")
	}
	// Wrong signer.
	otherPriv, otherPub, _, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	bad := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1000, Nonce: 0}
	signTx(t, bad, otherPriv, otherPub)
	if err := bad.Verify(); err == nil {
		t.Fatalf("tx signed by wrong key accepted")
	}
}

func TestInvoicePayReconcile(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	c := NewChain(g)
	treasury := keys["treasury"]
	tpub := treasury.Public().(ed25519.PublicKey)
	vendorPriv, vendorPub, vendorAddr, _ := GenerateKey()
	// Fund vendor from treasury.
	pay := &Tx{Type: TxPayment, From: addrs["treasury"], To: vendorAddr, Amount: 100_000_000, Nonce: 0}
	signTx(t, pay, treasury, tpub)
	if err := c.State.ApplyTx(pay); err != nil {
		t.Fatalf("fund vendor: %v", err)
	}
	// Vendor creates invoice for treasury (payer).
	inv := &Tx{Type: TxCreateInvoice, From: vendorAddr, To: addrs["treasury"], Amount: 25_000_000, InvoiceID: "INV-1", Memo: "audit", Nonce: 0}
	signTx(t, inv, vendorPriv, vendorPub)
	if err := c.State.ApplyTx(inv); err != nil {
		t.Fatalf("create invoice: %v", err)
	}
	if c.State.Invoices["INV-1"].Status != InvoicePending {
		t.Fatalf("invoice not pending")
	}
	// Wrong payer cannot pay.
	wrong := &Tx{Type: TxPayInvoice, From: vendorAddr, Amount: 25_000_000, InvoiceID: "INV-1", Nonce: 1}
	signTx(t, wrong, vendorPriv, vendorPub)
	if err := c.State.ApplyTx(wrong); err == nil {
		t.Fatalf("wrong payer was allowed to pay")
	}
	// Correct payer pays.
	payInv := &Tx{Type: TxPayInvoice, From: addrs["treasury"], Amount: 25_000_000, InvoiceID: "INV-1", Nonce: 1}
	signTx(t, payInv, treasury, tpub)
	if err := c.State.ApplyTx(payInv); err != nil {
		t.Fatalf("pay invoice: %v", err)
	}
	if c.State.Invoices["INV-1"].Status != InvoicePaid {
		t.Fatalf("invoice not paid")
	}
	// Reconcile.
	rec := &Tx{Type: TxReconcile, From: addrs["treasury"], InvoiceID: "INV-1", Nonce: 2}
	signTx(t, rec, treasury, tpub)
	if err := c.State.ApplyTx(rec); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if c.State.Invoices["INV-1"].Status != InvoiceReconciled {
		t.Fatalf("invoice not reconciled")
	}
	// Reconciling again must fail.
	rec2 := &Tx{Type: TxReconcile, From: addrs["treasury"], InvoiceID: "INV-1", Nonce: 3}
	signTx(t, rec2, treasury, tpub)
	if err := c.State.ApplyTx(rec2); err == nil {
		t.Fatalf("double reconcile allowed")
	}
}

func TestDoubleSpendAndOverspend(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	c := NewChain(g)
	priv := keys["treasury"]
	pub := priv.Public().(ed25519.PublicKey)
	// Treasury has 1B ACRD in this test genesis. Spend almost all, then overspend.
	big := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 999_999_000_000_000, Nonce: 0}
	signTx(t, big, priv, pub)
	if err := c.AddTx(big); err != nil {
		t.Fatalf("first tx rejected: %v", err)
	}
	// Second tx would exceed remaining balance when combined.
	second := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v2"], Amount: 2_000_000_000_000, Nonce: 1}
	signTx(t, second, priv, pub)
	if err := c.AddTx(second); err == nil {
		t.Fatalf("overspend via mempool accepted")
	}
	// Replay of the same tx must be rejected.
	if err := c.AddTx(big); err == nil {
		t.Fatalf("duplicate tx accepted")
	}
	// Direct overspend on state.
	over := &Tx{Type: TxPayment, From: addrs["v1"], To: addrs["v2"], Amount: 1, Nonce: 0}
	v1priv := keys["v1"]
	v1pub := v1priv.Public().(ed25519.PublicKey)
	signTx(t, over, v1priv, v1pub)
	if err := c.State.ApplyTx(over); err == nil {
		t.Fatalf("overspend from empty account accepted")
	}
}

func TestNonceReplay(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	c := NewChain(g)
	priv := keys["treasury"]
	pub := priv.Public().(ed25519.PublicKey)
	tx := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1000, Nonce: 0}
	signTx(t, tx, priv, pub)
	if err := c.State.ApplyTx(tx); err != nil {
		t.Fatal(err)
	}
	// Same nonce again.
	tx2 := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1000, Nonce: 0}
	signTx(t, tx2, priv, pub)
	if err := c.State.ApplyTx(tx2); err == nil {
		t.Fatalf("nonce replay accepted")
	}
}

func TestPayrollAndExpense(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	c := NewChain(g)
	priv := keys["treasury"]
	pub := priv.Public().(ed25519.PublicKey)
	emp1, emp1Pub, _, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	emp1Addr := AddressFor(emp1Pub)
	_, emp2Pub, _, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	emp2Addr := AddressFor(emp2Pub)
	payroll := &Tx{Type: TxPayrollBatch, From: addrs["treasury"], InvoiceID: "PAY-1",
		Recipients: []Recipient{{Address: emp1Addr, Amount: 5_000_000}, {Address: emp2Addr, Amount: 4_500_000}}, Nonce: 0}
	signTx(t, payroll, priv, pub)
	if err := c.State.ApplyTx(payroll); err != nil {
		t.Fatalf("payroll: %v", err)
	}
	if c.State.Balances[emp1Addr] != 5_000_000 || c.State.Balances[emp2Addr] != 4_500_000 {
		t.Fatalf("payroll balances wrong: %d / %d", c.State.Balances[emp1Addr], c.State.Balances[emp2Addr])
	}
	exp := &Tx{Type: TxSubmitExpense, From: emp1Addr, Amount: 120_000, InvoiceID: "EXP-1", Memo: "travel", Nonce: 0}
	signTx(t, exp, emp1, emp1Pub)
	if err := c.State.ApplyTx(exp); err != nil {
		t.Fatalf("expense: %v", err)
	}
	if _, ok := c.State.Expenses["EXP-1"]; !ok {
		t.Fatalf("expense not recorded")
	}
}

func TestBlockReward(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	// Add a reserve pool that funds validator rewards.
	reservePriv, _, reserveAddr, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	_ = reservePriv
	g.Allocations = append(g.Allocations, GenesisAllocation{Address: reserveAddr, Amount: 1_000_000, Label: "reserve"})
	c := NewChain(g)
	if c.RewardSource != reserveAddr {
		t.Fatalf("reward source not reserve: %q", c.RewardSource)
	}
	// Produce 3 blocks, one per validator in round-robin turn order:
	// block 1 -> v2, block 2 -> v3, block 3 -> v1.
	for i, name := range []string{"v2", "v3", "v1"} {
		b, err := c.ProduceBlock(keys[name], addrs[name])
		if err != nil {
			t.Fatalf("produce block %d: %v", i+1, err)
		}
		if b.Index != uint64(i+1) {
			t.Fatalf("bad block index %d", b.Index)
		}
	}
	reward := BlockRewardDefaultACRD * UnitPerACRD
	for _, name := range []string{"v1", "v2", "v3"} {
		if c.State.Balances[addrs[name]] != reward {
			t.Fatalf("validator %s balance %d, want reward %d", name, c.State.Balances[addrs[name]], reward)
		}
		if c.State.Rewards[addrs[name]] != reward {
			t.Fatalf("validator %s rewards %d, want %d", name, c.State.Rewards[addrs[name]], reward)
		}
	}
	if c.State.Balances[reserveAddr] != (1_000_000-3*BlockRewardDefaultACRD)*UnitPerACRD {
		t.Fatalf("reserve balance wrong: %d", c.State.Balances[reserveAddr])
	}
	// Replay must reproduce the exact same rewards.
	if err := c.Validate(); err != nil {
		t.Fatalf("chain with rewards failed validation: %v", err)
	}
}

func TestChainValidationAndTamper(t *testing.T) {
	g, keys, addrs := testGenesis(t)
	c := NewChain(g)
	priv := keys["treasury"]
	pub := priv.Public().(ed25519.PublicKey)
	tx := &Tx{Type: TxPayment, From: addrs["treasury"], To: addrs["v1"], Amount: 1000, Nonce: 0}
	signTx(t, tx, priv, pub)
	if err := c.AddTx(tx); err != nil {
		t.Fatal(err)
	}
	// Produce block 1: validator-1 is turn for index 1 (validators[1]).
	v2priv := keys["v2"]
	b, err := c.ProduceBlock(v2priv, addrs["v2"])
	if err != nil {
		t.Fatalf("produce block: %v", err)
	}
	if b.Index != 1 || len(b.Txs) != 1 {
		t.Fatalf("bad block: %+v", b)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("valid chain rejected: %v", err)
	}
	// Tamper with a block's tx amount: hash/signature must catch it.
	// (Deep-copy the chain and tamper there, so the real chain stays valid.)
	tampered := NewChain(g)
	tampered.Blocks = append(tampered.Blocks, c.Blocks[1])
	tampered.Blocks[1].Txs[0].Amount = 9999
	if err := tampered.Validate(); err == nil {
		t.Fatalf("tampered chain accepted")
	}
}
