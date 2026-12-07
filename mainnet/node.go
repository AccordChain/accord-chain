package main

// Original node + REST API for Accord Mainnet v1.
// PoA block production, peer sync, persistent storage.
// Standard library only. No faucet endpoint — mainnet has none.

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Node struct {
	Chain     *Chain
	DataDir   string
	Host      string // bind address; "127.0.0.1" = local only (default), "0.0.0.0" = public
	Port      int
	Peers     []string
	BlockTime time.Duration
	Priv      ed25519.PrivateKey
	Address   string
	// APIToken, when set (env ACCORD_API_TOKEN), is required as the
	// X-API-Key header on POST /tx (v1.2 audit fix). GET endpoints
	// (status, balance, validate) stay open so clients can verify.
	APIToken   string
	srv        *http.Server
	mu         sync.Mutex
	httpClient *http.Client
	stop       chan struct{}
}

func NewNode(dataDir string, port int, peers []string, blockTime time.Duration, priv ed25519.PrivateKey, addr string) (*Node, error) {
	g, err := loadGenesis(filepath.Join(dataDir, "genesis.json"))
	if err != nil {
		return nil, err
	}
	c, err := loadChain(dataDir, g)
	if err != nil {
		return nil, err
	}
	return &Node{
		Chain: c, DataDir: dataDir, Host: "127.0.0.1", Port: port, Peers: peers,
		BlockTime: blockTime, Priv: priv, Address: addr,
		APIToken:   os.Getenv("ACCORD_API_TOKEN"),
		httpClient: &http.Client{Timeout: 5 * time.Second},
		stop:       make(chan struct{}),
	}, nil
}

// Start runs block production and peer sync in the background.
func (n *Node) Start() {
	go n.produceLoop()
	go n.syncLoop()
}

func (n *Node) Stop() { close(n.stop) }

func (n *Node) isMyTurn() bool {
	if len(n.Chain.Validators) == 0 {
		return false
	}
	next := uint64(len(n.Chain.Blocks))
	return n.Chain.Validators[next%uint64(len(n.Chain.Validators))].Address == n.Address
}

func (n *Node) produceLoop() {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	lastBlock := time.Now()
	for {
		select {
		case <-n.stop:
			return
		case <-ticker.C:
			n.mu.Lock()
			hasTx := len(n.Chain.Mempool) > 0
			due := time.Since(lastBlock) >= n.BlockTime
			idleDue := time.Since(lastBlock) >= 30*time.Second
			if n.isMyTurn() && (hasTx && due || idleDue) {
				if b, err := n.Chain.ProduceBlock(n.Priv, n.Address); err == nil {
					lastBlock = time.Now()
					_ = appendBlock(n.DataDir, b)
					_ = saveState(n.DataDir, n.Chain.State)
				}
			}
			n.mu.Unlock()
		}
	}
}

func (n *Node) syncLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-n.stop:
			return
		case <-ticker.C:
			n.syncOnce()
		}
	}
}

func (n *Node) syncOnce() {
	for _, peer := range n.Peers {
		peer = strings.TrimRight(peer, "/")
		// Cheap height check first.
		resp, err := n.httpClient.Get(peer + "/height")
		if err != nil {
			continue
		}
		var hr struct {
			Height uint64 `json:"height"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&hr); err != nil {
			resp.Body.Close()
			continue
		}
		resp.Body.Close()
		n.mu.Lock()
		myHeight := n.Chain.Height()
		n.mu.Unlock()
		if hr.Height <= myHeight {
			// Still sync mempool every round.
			n.syncMempool(peer)
			continue
		}
		resp, err = n.httpClient.Get(peer + "/blocks")
		if err != nil {
			continue
		}
		var blocks []*Block
		if err := json.NewDecoder(resp.Body).Decode(&blocks); err != nil {
			resp.Body.Close()
			continue
		}
		resp.Body.Close()
		n.mu.Lock()
		if uint64(len(blocks)-1) > n.Chain.Height() {
			_ = replaceChain(n.DataDir, n.Chain, blocks)
		}
		n.mu.Unlock()
		n.syncMempool(peer)
	}
}

func (n *Node) syncMempool(peer string) {
	resp, err := n.httpClient.Get(peer + "/mempool")
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var txs []*Tx
	if err := json.NewDecoder(resp.Body).Decode(&txs); err != nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, t := range txs {
		_ = n.Chain.AddTx(t) // invalid / duplicate txs are ignored
	}
}

// --- HTTP API ---

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (n *Node) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// CORS: allow the public website and wallet (different origins)
	// to read node status/balance. No credentials, read-only GETs.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	path := r.URL.Path
	switch {
	case path == "/status" && r.Method == http.MethodGet:
		n.mu.Lock()
		defer n.mu.Unlock()
		writeJSON(w, map[string]interface{}{
			"chain_id": n.Chain.Genesis.ChainID, "height": n.Chain.Height(),
			"validators": len(n.Chain.Validators), "mempool": len(n.Chain.Mempool),
			"block_time_seconds": n.BlockTime.Seconds(), "validator": n.Address,
			"block_reward_acrd":   n.Chain.BlockReward / UnitPerACRD,
			"rewards_earned_acrd": n.Chain.State.Rewards[n.Address] / UnitPerACRD,
		})
	case path == "/height" && r.Method == http.MethodGet:
		n.mu.Lock()
		defer n.mu.Unlock()
		writeJSON(w, map[string]interface{}{"height": n.Chain.Height()})
	case path == "/blocks" && r.Method == http.MethodGet:
		n.mu.Lock()
		defer n.mu.Unlock()
		writeJSON(w, n.Chain.Blocks)
	case strings.HasPrefix(path, "/blocks/") && r.Method == http.MethodGet:
		var idx uint64
		if _, err := fmt.Sscanf(path, "/blocks/%d", &idx); err != nil {
			http.Error(w, "bad block index", http.StatusBadRequest)
			return
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		if idx >= uint64(len(n.Chain.Blocks)) {
			http.Error(w, "block not found", http.StatusNotFound)
			return
		}
		writeJSON(w, n.Chain.Blocks[idx])
	case path == "/validate" && r.Method == http.MethodGet:
		n.mu.Lock()
		defer n.mu.Unlock()
		if err := n.Chain.Validate(); err != nil {
			writeJSON(w, map[string]interface{}{"valid": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]interface{}{"valid": true, "height": n.Chain.Height()})
	case strings.HasPrefix(path, "/balance/") && r.Method == http.MethodGet:
		addr := strings.TrimPrefix(path, "/balance/")
		n.mu.Lock()
		defer n.mu.Unlock()
		writeJSON(w, map[string]interface{}{"address": addr, "balance_base_units": n.Chain.State.Balances[addr], "balance_acrd": float64(n.Chain.State.Balances[addr]) / float64(UnitPerACRD), "nonce": n.Chain.State.Nonces[addr]})
	case strings.HasPrefix(path, "/account/") && r.Method == http.MethodGet:
		addr := strings.TrimPrefix(path, "/account/")
		n.mu.Lock()
		defer n.mu.Unlock()
		invs := []Invoice{}
		for _, id := range n.Chain.SortedInvoiceIDs() {
			inv := n.Chain.State.Invoices[id]
			if inv.Issuer == addr || inv.Payer == addr {
				invs = append(invs, inv)
			}
		}
		writeJSON(w, map[string]interface{}{"address": addr, "balance_base_units": n.Chain.State.Balances[addr], "nonce": n.Chain.State.Nonces[addr], "invoices": invs})
	case path == "/invoices" && r.Method == http.MethodGet:
		n.mu.Lock()
		defer n.mu.Unlock()
		invs := []Invoice{}
		for _, id := range n.Chain.SortedInvoiceIDs() {
			invs = append(invs, n.Chain.State.Invoices[id])
		}
		writeJSON(w, invs)
	case strings.HasPrefix(path, "/invoices/") && r.Method == http.MethodGet:
		id := strings.TrimPrefix(path, "/invoices/")
		n.mu.Lock()
		defer n.mu.Unlock()
		inv, ok := n.Chain.State.Invoices[id]
		if !ok {
			http.Error(w, "invoice not found", http.StatusNotFound)
			return
		}
		writeJSON(w, inv)
	case strings.HasPrefix(path, "/tx/") && r.Method == http.MethodGet:
		hash := strings.TrimPrefix(path, "/tx/")
		n.mu.Lock()
		defer n.mu.Unlock()
		for _, b := range n.Chain.Blocks {
			for _, t := range b.Txs {
				if t.Hash == hash {
					writeJSON(w, map[string]interface{}{"tx": t, "block": b.Index, "confirmed": true})
					return
				}
			}
		}
		for _, t := range n.Chain.Mempool {
			if t.Hash == hash {
				writeJSON(w, map[string]interface{}{"tx": t, "confirmed": false})
				return
			}
		}
		http.Error(w, "tx not found", http.StatusNotFound)
	case path == "/mempool" && r.Method == http.MethodGet:
		n.mu.Lock()
		defer n.mu.Unlock()
		writeJSON(w, n.Chain.Mempool)
	case path == "/tx" && r.Method == http.MethodPost:
		if n.APIToken != "" && r.Header.Get("X-API-Key") != n.APIToken {
			http.Error(w, "missing or wrong X-API-Key", http.StatusUnauthorized)
			return
		}
		// v1.3 production: cap request bodies so a huge POST cannot
		// exhaust node memory.
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var t Tx
		if err := json.Unmarshal(body, &t); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		if err := n.Chain.AddTx(&t); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]interface{}{"hash": t.Hash, "status": "accepted"})
	default:
		http.NotFound(w, r)
	}
}

// Serve starts the HTTP server (blocking).
func (n *Node) Serve() error {
	n.Start()
	host := n.Host
	if host == "" {
		host = "127.0.0.1"
	}
	n.srv = &http.Server{Addr: fmt.Sprintf("%s:%d", host, n.Port), Handler: n}
	return n.srv.ListenAndServe()
}

// Shutdown stops block production and the HTTP server gracefully
// (v1.3 production): in-flight requests finish, state is already
// persisted per block, so no data is lost on restart.
func (n *Node) Shutdown(ctx context.Context) error {
	n.Stop()
	if n.srv != nil {
		return n.srv.Shutdown(ctx)
	}
	return nil
}
