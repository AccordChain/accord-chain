package main

// Accord Mainnet v1 CLI — original Go implementation, stdlib only.
//
//   accord keygen --out keys/alice.key
//   accord init --data-dir ./data [--validators 3] [--block-time 1]
//   accord node --data-dir ./data --port 8001 --validator validator1.key [--peers ...]
//   accord balance --node http://127.0.0.1:8001 --address accord1...
//   accord transfer --key keys/alice.key --node ... --to accord1... --amount 100
//   accord create-invoice / pay-invoice / reconcile / payroll / expense
//   accord status --node ...   /   accord validate --node ...
//
// Every mutating command signs locally with --key. The private key
// never leaves this machine.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "keygen":
		err = cmdKeygen(args)
	case "init":
		err = cmdInit(args)
	case "node":
		err = cmdNode(args)
	case "balance":
		err = cmdBalance(args)
	case "status":
		err = cmdStatus(args)
	case "validate":
		err = cmdValidate(args)
	case "transfer":
		err = cmdTransfer(args)
	case "create-invoice":
		err = cmdCreateInvoice(args)
	case "pay-invoice":
		err = cmdPayInvoice(args)
	case "reconcile":
		err = cmdReconcile(args)
	case "payroll":
		err = cmdPayroll(args)
	case "expense":
		err = cmdExpense(args)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		usage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`accord — Accord Chain mainnet v1 (original Go implementation)
Commands: keygen, init, node, balance, status, validate,
  transfer, create-invoice, pay-invoice, reconcile, payroll, expense`)
}

// parseAmount converts a decimal ACRD string ("25000", "0.5") to base units.
func parseAmount(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty amount")
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("bad amount %q", s)
	}
	whole, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("bad amount %q: %w", s, err)
	}
	base := whole * UnitPerACRD
	if len(parts) == 2 {
		frac := parts[1]
		if len(frac) > 6 {
			return 0, fmt.Errorf("amount %q has more than 6 decimal places", s)
		}
		for len(frac) < 6 {
			frac += "0"
		}
		f, err := strconv.ParseUint(frac, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("bad amount %q: %w", s, err)
		}
		base += f
	}
	return base, nil
}

func cmdKeygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	out := fs.String("out", "", "output key file")
	fs.Parse(args)
	if *out == "" {
		return fmt.Errorf("--out is required")
	}
	priv, pub, addr, err := GenerateKey()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0755); err != nil && filepath.Dir(*out) != "." {
		return err
	}
	if err := SaveKeyFile(*out, priv, pub); err != nil {
		return err
	}
	fmt.Printf("address: %s\npublic key: %s\nsaved: %s (0600 — keep it secret)\n", addr, fmt.Sprintf("%x", []byte(pub)), *out)
	return nil
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dataDir := fs.String("data-dir", "./data", "data directory")
	nval := fs.Int("validators", 3, "number of validators (1 or 3)")
	blockTime := fs.Float64("block-time", 1, "target block time in seconds")
	fs.Parse(args)
	if *nval != 1 && *nval != 3 {
		return fmt.Errorf("--validators must be 1 or 3")
	}
	if err := os.MkdirAll(filepath.Join(*dataDir, "keys"), 0755); err != nil {
		return err
	}
	genKey := func(name string) (string, string, error) {
		priv, pub, addr, err := GenerateKey()
		if err != nil {
			return "", "", err
		}
		if err := SaveKeyFile(filepath.Join(*dataDir, "keys", name+".key"), priv, pub); err != nil {
			return "", "", err
		}
		return addr, fmt.Sprintf("%x", []byte(pub)), nil
	}
	type named struct {
		addr, pub string
	}
	treasuryAddr, _, err := genKey("treasury")
	if err != nil {
		return err
	}
	ecoAddr, _, err := genKey("ecosystem")
	if err != nil {
		return err
	}
	commAddr, _, err := genKey("community")
	if err != nil {
		return err
	}
	reserveAddr, _, err := genKey("reserve")
	if err != nil {
		return err
	}
	var validators []GenesisValidator
	var allocs []GenesisAllocation
	allocs = append(allocs,
		GenesisAllocation{Address: treasuryAddr, Amount: 500_000_000, Label: "treasury"},
		GenesisAllocation{Address: ecoAddr, Amount: 250_000_000, Label: "pilot / ecosystem"},
		GenesisAllocation{Address: commAddr, Amount: 100_000_000, Label: "community / airdrop"},
		GenesisAllocation{Address: reserveAddr, Amount: 120_000_000, Label: "reserve"},
	)
	for i := 1; i <= *nval; i++ {
		addr, pub, err := genKey(fmt.Sprintf("validator%d", i))
		if err != nil {
			return err
		}
		validators = append(validators, GenesisValidator{Address: addr, PublicKey: pub, Name: fmt.Sprintf("validator-%d", i)})
		allocs = append(allocs, GenesisAllocation{Address: addr, Amount: 10_000_000, Label: fmt.Sprintf("validator-%d", i)})
	}
	g := &Genesis{
		ChainID: "accord-mainnet-1", ChainName: "Accord Chain", CoinName: "Accord",
		Ticker: "ACRD", Decimals: 6, TotalSupply: 1_000_000_000,
		Allocations: allocs, Validators: validators, BlockTimeSecs: *blockTime,
		Note: "LOCAL v1 genesis. Keys in data/keys/ are for local testing only — never reuse them for a real network. Real validators generate keys offline and submit only public keys. Allocations are v1 local defaults, not final mainnet economics.",
	}
	if err := saveGenesis(filepath.Join(*dataDir, "genesis.json"), g); err != nil {
		return err
	}
	fmt.Printf("initialised %s\n  chain: accord-mainnet-1, 1B ACRD, %d validator(s), %.1fs blocks\n  genesis: %s\n  keys: %s (0600, local only)\n  treasury: %s\n",
		*dataDir, *nval, *blockTime, filepath.Join(*dataDir, "genesis.json"), filepath.Join(*dataDir, "keys"), treasuryAddr)
	return nil
}

func cmdNode(args []string) error {
	fs := flag.NewFlagSet("node", flag.ContinueOnError)
	dataDir := fs.String("data-dir", "./data", "data directory")
	host := fs.String("host", "127.0.0.1", "bind address: 127.0.0.1 = local only, 0.0.0.0 = public (use only on a server you control)")
	port := fs.Int("port", 8001, "HTTP port")
	validator := fs.String("validator", "validator1.key", "validator key file (in data-dir/keys, or a path)")
	peers := fs.String("peers", "", "comma-separated peer URLs")
	blockTime := fs.Float64("block-time", 0, "target block time seconds (0 = use genesis)")
	fs.Parse(args)
	keyPath := *validator
	if !filepath.IsAbs(keyPath) && !strings.Contains(keyPath, string(os.PathSeparator)) {
		keyPath = filepath.Join(*dataDir, "keys", keyPath)
	}
	priv, _, addr, err := LoadKeyFile(keyPath)
	if err != nil {
		return fmt.Errorf("load validator key: %w", err)
	}
	bt := time.Duration(*blockTime * float64(time.Second))
	if bt == 0 {
		g, err := loadGenesis(filepath.Join(*dataDir, "genesis.json"))
		if err != nil {
			return err
		}
		bt = time.Duration(g.BlockTimeSecs * float64(time.Second))
	}
	var peerList []string
	if *peers != "" {
		peerList = strings.Split(*peers, ",")
	}
	n, err := NewNode(*dataDir, *port, peerList, bt, priv, addr)
	if err != nil {
		return err
	}
	n.Host = *host
	fmt.Printf("Accord node %s listening on %s:%d (validator %s, block time %.1fs)\n", n.Chain.Genesis.ChainID, *host, *port, addr, bt.Seconds())
	// v1.3 production: graceful shutdown on Ctrl-C / SIGTERM so the
	// node stops cleanly instead of being killed mid-write.
	errCh := make(chan error, 1)
	go func() { errCh <- n.Serve() }()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		return err
	case sig := <-sigCh:
		fmt.Printf("received %s, shutting down...\n", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := n.Shutdown(ctx); err != nil {
			return err
		}
		fmt.Println("node stopped cleanly")
		return nil
	}
}

// --- HTTP helpers ---

func httpGetJSON(node, path string, out interface{}) error {
	resp, err := http.Get(strings.TrimRight(node, "/") + path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("GET %s: %s: %s", path, resp.Status, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func httpPostJSON(node, path string, body interface{}) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(node, "/")+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := os.Getenv("ACCORD_API_TOKEN"); tok != "" {
		req.Header.Set("X-API-Key", tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("POST %s: %s: %s", path, resp.Status, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func getNonceAndKey(node, keyPath string) (uint64, ed25519.PrivateKey, ed25519.PublicKey, string, error) {
	priv, pub, addr, err := LoadKeyFile(keyPath)
	if err != nil {
		return 0, nil, nil, "", err
	}
	var acc struct {
		Nonce uint64 `json:"nonce"`
	}
	if err := httpGetJSON(node, "/account/"+addr, &acc); err != nil {
		return 0, nil, nil, "", err
	}
	return acc.Nonce, priv, pub, addr, nil
}

// submitSigned signs tx, posts it, and waits for confirmation.
// It fetches the node's chain_id first and binds the signature to
// it (v1.2: cross-chain replay protection), and sends the API token
// (env ACCORD_API_TOKEN) when the node requires one.
func submitSigned(node string, t *Tx, priv ed25519.PrivateKey, pub ed25519.PublicKey) error {
	var status struct {
		ChainID string `json:"chain_id"`
	}
	if err := httpGetJSON(node, "/status", &status); err != nil {
		return fmt.Errorf("cannot read node chain_id: %w", err)
	}
	if status.ChainID == "" {
		return fmt.Errorf("node returned no chain_id")
	}
	t.ChainID = status.ChainID
	t.PublicKey = fmt.Sprintf("%x", []byte(pub))
	if err := t.Sign(priv); err != nil {
		return err
	}
	if _, err := httpPostJSON(node, "/tx", t); err != nil {
		return err
	}
	fmt.Printf("tx %s submitted, waiting for confirmation...\n", t.Hash)
	for i := 0; i < 100; i++ {
		time.Sleep(200 * time.Millisecond)
		var res struct {
			Confirmed bool   `json:"confirmed"`
			Block     uint64 `json:"block"`
		}
		if err := httpGetJSON(node, "/tx/"+t.Hash, &res); err == nil && res.Confirmed {
			fmt.Printf("confirmed in block %d\n", res.Block)
			return nil
		}
	}
	return fmt.Errorf("tx %s was accepted but did not confirm in time", t.Hash)
}

func cmdBalance(args []string) error {
	fs := flag.NewFlagSet("balance", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	addr := fs.String("address", "", "address")
	fs.Parse(args)
	if *addr == "" {
		return fmt.Errorf("--address is required")
	}
	var out struct {
		BalanceACRD float64 `json:"balance_acrd"`
		BalanceBase uint64  `json:"balance_base_units"`
		Nonce       uint64  `json:"nonce"`
	}
	if err := httpGetJSON(*node, "/balance/"+*addr, &out); err != nil {
		return err
	}
	fmt.Printf("%s: %.6f ACRD (%d base units), nonce %d\n", *addr, out.BalanceACRD, out.BalanceBase, out.Nonce)
	return nil
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	fs.Parse(args)
	var out map[string]interface{}
	if err := httpGetJSON(*node, "/status", &out); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	return nil
}

func cmdValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	fs.Parse(args)
	var out map[string]interface{}
	if err := httpGetJSON(*node, "/validate", &out); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	return nil
}

func cmdTransfer(args []string) error {
	fs := flag.NewFlagSet("transfer", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	key := fs.String("key", "", "sender key file")
	to := fs.String("to", "", "recipient address")
	amount := fs.String("amount", "", "amount in ACRD (decimal)")
	memo := fs.String("memo", "", "memo")
	fs.Parse(args)
	amt, err := parseAmount(*amount)
	if err != nil {
		return err
	}
	nonce, priv, pub, addr, err := getNonceAndKey(*node, *key)
	if err != nil {
		return err
	}
	return submitSigned(*node, &Tx{Type: TxPayment, From: addr, To: *to, Amount: amt, Memo: *memo, Nonce: nonce}, priv, pub)
}

func cmdCreateInvoice(args []string) error {
	fs := flag.NewFlagSet("create-invoice", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	key := fs.String("key", "", "issuer key file")
	payer := fs.String("payer", "", "payer address")
	amount := fs.String("amount", "", "amount in ACRD")
	id := fs.String("id", "", "invoice id")
	desc := fs.String("desc", "", "description")
	fs.Parse(args)
	amt, err := parseAmount(*amount)
	if err != nil {
		return err
	}
	nonce, priv, pub, addr, err := getNonceAndKey(*node, *key)
	if err != nil {
		return err
	}
	return submitSigned(*node, &Tx{Type: TxCreateInvoice, From: addr, To: *payer, Amount: amt, InvoiceID: *id, Memo: *desc, Nonce: nonce}, priv, pub)
}

func cmdPayInvoice(args []string) error {
	fs := flag.NewFlagSet("pay-invoice", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	key := fs.String("key", "", "payer key file")
	id := fs.String("id", "", "invoice id")
	amount := fs.String("amount", "", "amount in ACRD (must match invoice)")
	fs.Parse(args)
	amt, err := parseAmount(*amount)
	if err != nil {
		return err
	}
	nonce, priv, pub, addr, err := getNonceAndKey(*node, *key)
	if err != nil {
		return err
	}
	return submitSigned(*node, &Tx{Type: TxPayInvoice, From: addr, Amount: amt, InvoiceID: *id, Nonce: nonce}, priv, pub)
}

func cmdReconcile(args []string) error {
	fs := flag.NewFlagSet("reconcile", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	key := fs.String("key", "", "key file")
	id := fs.String("id", "", "invoice id (empty = all paid invoices for this account)")
	fs.Parse(args)
	nonce, priv, pub, addr, err := getNonceAndKey(*node, *key)
	if err != nil {
		return err
	}
	return submitSigned(*node, &Tx{Type: TxReconcile, From: addr, InvoiceID: *id, Nonce: nonce}, priv, pub)
}

func cmdPayroll(args []string) error {
	fs := flag.NewFlagSet("payroll", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	key := fs.String("key", "", "employer key file")
	pay := fs.String("pay", "", "comma list addr:amountACRD,addr:amountACRD")
	id := fs.String("id", "", "payroll batch id")
	fs.Parse(args)
	var recips []Recipient
	for _, part := range strings.Split(*pay, ",") {
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			return fmt.Errorf("bad --pay entry %q, want addr:amount", part)
		}
		amt, err := parseAmount(kv[1])
		if err != nil {
			return err
		}
		recips = append(recips, Recipient{Address: kv[0], Amount: amt})
	}
	nonce, priv, pub, addr, err := getNonceAndKey(*node, *key)
	if err != nil {
		return err
	}
	return submitSigned(*node, &Tx{Type: TxPayrollBatch, From: addr, Recipients: recips, InvoiceID: *id, Nonce: nonce}, priv, pub)
}

func cmdExpense(args []string) error {
	fs := flag.NewFlagSet("expense", flag.ContinueOnError)
	node := fs.String("node", "http://127.0.0.1:8001", "node URL")
	key := fs.String("key", "", "employee key file")
	amount := fs.String("amount", "", "amount in ACRD")
	id := fs.String("id", "", "expense id")
	desc := fs.String("desc", "", "description")
	fs.Parse(args)
	amt, err := parseAmount(*amount)
	if err != nil {
		return err
	}
	nonce, priv, pub, addr, err := getNonceAndKey(*node, *key)
	if err != nil {
		return err
	}
	return submitSigned(*node, &Tx{Type: TxSubmitExpense, From: addr, Amount: amt, InvoiceID: *id, Memo: *desc, Nonce: nonce}, priv, pub)
}
