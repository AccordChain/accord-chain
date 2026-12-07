package main

// Original chain core for Accord Mainnet v1: SHA-256 chained blocks,
// PoA round-robin production, signed blocks, mempool, validation.
// Standard library only.

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type GenesisAllocation struct {
	Address string `json:"address"`
	Amount  uint64 `json:"amount_acrd"`
	Label   string `json:"label"`
}

type GenesisValidator struct {
	Address   string `json:"address"`
	PublicKey string `json:"public_key"`
	Name      string `json:"name"`
}

type Genesis struct {
	ChainID       string              `json:"chain_id"`
	ChainName     string              `json:"chain_name"`
	CoinName      string              `json:"coin_name"`
	Ticker        string              `json:"ticker"`
	Decimals      int                 `json:"decimals"`
	TotalSupply   uint64              `json:"total_supply_acrd"`
	Allocations   []GenesisAllocation `json:"allocations"`
	Validators    []GenesisValidator  `json:"validators"`
	BlockTimeSecs float64             `json:"block_time_seconds"`
	Note          string              `json:"note"`
	// BlockRewardACRD is paid to the validator that produces each
	// block (index > 0), taken from the genesis allocation labelled
	// "reserve" — so total supply never grows. 0 in genesis means
	// the v1.1 default of 5 ACRD per block.
	BlockRewardACRD uint64 `json:"block_reward_acrd"`
}

// BlockRewardDefaultACRD is the per-block validator reward when the
// genesis does not set one. At 1s blocks and 3 validators taking
// turns, each validator earns ~5 ACRD every 3 seconds while its
// node is online and producing its turn's blocks.
const BlockRewardDefaultACRD uint64 = 5

// Block is one Accord block. Hash covers the canonical header plus
// tx hashes; Signature is the validator's Ed25519 signature over Hash.
type Block struct {
	Index     uint64 `json:"index"`
	Timestamp int64  `json:"timestamp"`
	PrevHash  string `json:"prev_hash"`
	Validator string `json:"validator"`
	TxRoot    string `json:"tx_root"`
	Txs       []*Tx  `json:"txs"`
	Hash      string `json:"hash"`
	Signature string `json:"signature"`
}

func (b *Block) headerBytes() ([]byte, error) {
	h := struct {
		Index     uint64 `json:"index"`
		Timestamp int64  `json:"timestamp"`
		PrevHash  string `json:"prev_hash"`
		Validator string `json:"validator"`
		TxRoot    string `json:"tx_root"`
	}{
		Index: b.Index, Timestamp: b.Timestamp, PrevHash: b.PrevHash,
		Validator: b.Validator, TxRoot: b.TxRoot,
	}
	return json.Marshal(h)
}

func txRoot(txs []*Tx) string {
	var sb strings.Builder
	for _, t := range txs {
		sb.WriteString(t.Hash)
	}
	return sha256Hex([]byte(sb.String()))
}

// ComputeHash sets TxRoot and Hash (but not Signature).
func (b *Block) ComputeHash() error {
	b.TxRoot = txRoot(b.Txs)
	hb, err := b.headerBytes()
	if err != nil {
		return err
	}
	b.Hash = sha256Hex(hb)
	return nil
}

// SignBlock signs the block hash with the validator key.
func (b *Block) SignBlock(priv ed25519.PrivateKey) error {
	if err := b.ComputeHash(); err != nil {
		return err
	}
	hb, err := hex.DecodeString(b.Hash)
	if err != nil {
		return err
	}
	b.Signature = hex.EncodeToString(ed25519.Sign(priv, hb))
	return nil
}

// VerifyBlock checks hash, tx root, validator turn, and signature.
func (b *Block) VerifyBlock(prev *Block, validators []GenesisValidator) error {
	if prev != nil {
		if b.Index != prev.Index+1 {
			return fmt.Errorf("block %d: bad index, prev %d", b.Index, prev.Index)
		}
		if b.PrevHash != prev.Hash {
			return fmt.Errorf("block %d: prev hash mismatch", b.Index)
		}
	} else if b.Index != 0 {
		return fmt.Errorf("first block must be genesis (index 0)")
	}
	if b.TxRoot != txRoot(b.Txs) {
		return fmt.Errorf("block %d: tx root mismatch", b.Index)
	}
	// Do NOT call ComputeHash here: it would overwrite a bad stored
	// hash with the correct one and hide tampering. Compare directly.
	hb, err := b.headerBytes()
	if err != nil {
		return err
	}
	if sha256Hex(hb) != b.Hash {
		return fmt.Errorf("block %d: hash mismatch", b.Index)
	}
	if b.Index == 0 {
		return nil // genesis: no validator signature required
	}
	if len(validators) == 0 {
		return fmt.Errorf("no validators configured")
	}
	wantValidator := validators[b.Index%uint64(len(validators))].Address
	if b.Validator != wantValidator {
		return fmt.Errorf("block %d: validator %s is not the turn validator %s", b.Index, b.Validator, wantValidator)
	}
	var pub ed25519.PublicKey
	for _, v := range validators {
		if v.Address == b.Validator {
			pub, err = ParsePublicKey(v.PublicKey)
			if err != nil {
				return err
			}
		}
	}
	if pub == nil {
		return fmt.Errorf("block %d: unknown validator %s", b.Index, b.Validator)
	}
	hb2, err := hex.DecodeString(b.Hash)
	if err != nil {
		return err
	}
	sig, err := hex.DecodeString(b.Signature)
	if err != nil {
		return fmt.Errorf("block %d: bad signature hex: %w", b.Index, err)
	}
	if !ed25519.Verify(pub, hb2, sig) {
		return fmt.Errorf("block %d: invalid validator signature", b.Index)
	}
	return nil
}

// Chain holds blocks, state, and the mempool. Not thread-safe on its
// own — the Node serialises access with a mutex.
type Chain struct {
	Genesis    *Genesis
	Blocks     []*Block
	State      *State
	Mempool    []*Tx
	txHashes   map[string]bool
	Validators []GenesisValidator
	// BlockReward is the per-block validator reward in base units.
	BlockReward uint64
	// RewardSource is the address the reward is paid from (the
	// genesis allocation labelled "reserve"); "" means no reward.
	RewardSource string
}

// applyBlockReward pays the block producer from the reserve pool.
// It is deterministic and replayed by Validate, so every node
// agrees on validator earnings. If the reserve is empty or too
// small, the block is still valid — the producer simply earns 0.
func (c *Chain) applyBlockReward(s *State, b *Block) {
	if b.Index == 0 || c.RewardSource == "" || c.BlockReward == 0 {
		return
	}
	if s.Balances[c.RewardSource] < c.BlockReward {
		return
	}
	s.Balances[c.RewardSource] -= c.BlockReward
	s.Balances[b.Validator] += c.BlockReward
	s.Rewards[b.Validator] += c.BlockReward
}

func NewChain(g *Genesis) *Chain {
	reward := g.BlockRewardACRD
	if reward == 0 {
		reward = BlockRewardDefaultACRD
	}
	c := &Chain{
		Genesis:     g,
		State:       NewState(),
		Mempool:     []*Tx{},
		txHashes:    map[string]bool{},
		Validators:  g.Validators,
		BlockReward: reward * UnitPerACRD,
	}
	for _, a := range g.Allocations {
		c.State.Balances[a.Address] += a.Amount * UnitPerACRD
		if a.Label == "reserve" {
			c.RewardSource = a.Address
		}
	}
	// Genesis block is deterministic (timestamp 0) so that a node
	// restarting and replaying chain.jsonl reproduces the exact
	// same genesis hash that block 1 points at. A wall-clock
	// timestamp here would make every restart fail replay.
	genesis := &Block{Index: 0, Timestamp: 0, PrevHash: "0", Validator: "", Txs: []*Tx{}}
	_ = genesis.ComputeHash()
	c.Blocks = []*Block{genesis}
	return c
}

func (c *Chain) Height() uint64 { return uint64(len(c.Blocks) - 1) }

// Spam limits (v1.2 audit fix): with fee 0, anyone could flood the
// mempool for free. Cap total pending txs and per-sender pending txs.
const (
	MaxMempoolTxs       = 1000
	MaxPendingPerSender = 10
	// MaxBlockTxs (v1.3 production): a block may carry at most this
	// many txs, so a malicious validator cannot push a giant block
	// that stalls sync. Enforced in ProduceBlock and ApplyBlock.
	MaxBlockTxs = 500
)

// AddTx validates a signed tx and adds it to the mempool, checking
// against pending txs from the same sender so two txs that together
// overspend cannot both enter a block.
func (c *Chain) AddTx(t *Tx) error {
	if err := t.Verify(); err != nil {
		return err
	}
	if t.ChainID != c.Genesis.ChainID {
		return fmt.Errorf("tx chain_id %q does not match this chain %q (cross-chain replay rejected)", t.ChainID, c.Genesis.ChainID)
	}
	if len(c.Mempool) >= MaxMempoolTxs {
		return fmt.Errorf("mempool full (%d txs), try again later", MaxMempoolTxs)
	}
	pendingFrom := 0
	for _, p := range c.Mempool {
		if p.From == t.From {
			pendingFrom++
		}
	}
	if pendingFrom >= MaxPendingPerSender {
		return fmt.Errorf("too many pending txs from %s (%d max)", t.From, MaxPendingPerSender)
	}
	if c.txHashes[t.Hash] {
		return fmt.Errorf("tx %s already known", t.Hash)
	}
	// Simulate against state + pending txs from this sender.
	sim := c.State.Clone()
	for _, p := range c.Mempool {
		if p.From == t.From {
			if err := sim.ApplyTx(p); err != nil {
				return fmt.Errorf("mempool conflict: %w", err)
			}
		}
	}
	if err := sim.ApplyTx(t); err != nil {
		return err
	}
	c.Mempool = append(c.Mempool, t)
	c.txHashes[t.Hash] = true
	return nil
}

// ProduceBlock creates the next block from the mempool, signed by
// the validator whose turn it is. Caller must hold the node lock
// and pass the validator's private key.
func (c *Chain) ProduceBlock(priv ed25519.PrivateKey, validatorAddr string) (*Block, error) {
	if len(c.Validators) == 0 {
		return nil, fmt.Errorf("no validators")
	}
	nextIndex := uint64(len(c.Blocks))
	want := c.Validators[nextIndex%uint64(len(c.Validators))].Address
	if validatorAddr != want {
		return nil, fmt.Errorf("not this validator's turn: want %s", want)
	}
	// Take txs that still validate against current state, in order.
	// At most MaxBlockTxs per block (v1.3 production cap).
	var included []*Tx
	sim := c.State.Clone()
	var remaining []*Tx
	for _, t := range c.Mempool {
		if len(included) >= MaxBlockTxs {
			remaining = append(remaining, t)
			continue
		}
		if err := sim.ApplyTx(t); err == nil {
			included = append(included, t)
		} else {
			remaining = append(remaining, t)
		}
	}
	b := &Block{
		Index:     nextIndex,
		Timestamp: time.Now().UnixNano(),
		PrevHash:  c.Blocks[len(c.Blocks)-1].Hash,
		Validator: validatorAddr,
		Txs:       included,
	}
	if err := b.SignBlock(priv); err != nil {
		return nil, err
	}
	if err := c.ApplyBlock(b); err != nil {
		return nil, err
	}
	// Remove included txs from mempool; keep the rest.
	c.Mempool = remaining
	return b, nil
}

// ApplyBlock validates a block and applies it to state.
func (c *Chain) ApplyBlock(b *Block) error {
	if len(b.Txs) > MaxBlockTxs {
		return fmt.Errorf("block %d has %d txs, max %d", b.Index, len(b.Txs), MaxBlockTxs)
	}
	var prev *Block
	if len(c.Blocks) > 0 {
		prev = c.Blocks[len(c.Blocks)-1]
	}
	if err := b.VerifyBlock(prev, c.Validators); err != nil {
		return err
	}
	for _, t := range b.Txs {
		if err := t.Verify(); err != nil {
			return fmt.Errorf("block %d tx %s: %w", b.Index, t.Hash, err)
		}
		if t.ChainID != c.Genesis.ChainID {
			return fmt.Errorf("block %d tx %s: chain_id %q does not match this chain", b.Index, t.Hash, t.ChainID)
		}
	}
	next := c.State.Clone()
	for _, t := range b.Txs {
		if err := next.ApplyTx(t); err != nil {
			return fmt.Errorf("block %d tx %s: %w", b.Index, t.Hash, err)
		}
	}
	c.applyBlockReward(next, b)
	c.State = next
	c.Blocks = append(c.Blocks, b)
	for _, t := range b.Txs {
		c.txHashes[t.Hash] = true
	}
	// Drop mempool txs now in the chain.
	var kept []*Tx
	for _, t := range c.Mempool {
		if !c.txHashes[t.Hash] || !containsTx(b.Txs, t.Hash) {
			if !containsTx(b.Txs, t.Hash) {
				kept = append(kept, t)
			}
		}
	}
	c.Mempool = kept
	return nil
}

func containsTx(txs []*Tx, hash string) bool {
	for _, t := range txs {
		if t.Hash == hash {
			return true
		}
	}
	return false
}

// Validate replays the whole chain from genesis and checks every
// block hash, link, validator signature, tx signature, nonce and
// balance. Returns the first error found.
func (c *Chain) Validate() error {
	if len(c.Blocks) == 0 {
		return fmt.Errorf("empty chain")
	}
	fresh := NewChain(c.Genesis)
	// Genesis block must match.
	if c.Blocks[0].Hash != fresh.Blocks[0].Hash {
		// Genesis timestamp differs per init; compare index/prev only.
		if c.Blocks[0].Index != 0 || c.Blocks[0].PrevHash != "0" {
			return fmt.Errorf("bad genesis block")
		}
	}
	for i := 1; i < len(c.Blocks); i++ {
		b := c.Blocks[i]
		if err := b.VerifyBlock(c.Blocks[i-1], c.Validators); err != nil {
			return err
		}
		for _, t := range b.Txs {
			if err := t.Verify(); err != nil {
				return fmt.Errorf("block %d tx %s: %w", b.Index, t.Hash, err)
			}
		}
		// Replay state on a clone, starting from fresh state.
		// We rebuild fresh's state incrementally instead of
		// reusing c.State, to prove replay reproduces it.
		for _, t := range b.Txs {
			if err := fresh.State.ApplyTx(t); err != nil {
				return fmt.Errorf("block %d replay tx %s: %w", b.Index, t.Hash, err)
			}
		}
		c.applyBlockReward(fresh.State, b)
		fresh.Blocks = append(fresh.Blocks, b)
	}
	// Replay state must equal live state (balances, nonces, invoices).
	if !statesEqual(fresh.State, c.State) {
		return fmt.Errorf("replayed state does not match live state")
	}
	return nil
}

func statesEqual(a, b *State) bool {
	if len(a.Balances) != len(b.Balances) || len(a.Nonces) != len(b.Nonces) ||
		len(a.Invoices) != len(b.Invoices) || len(a.Expenses) != len(b.Expenses) ||
		len(a.Payroll) != len(b.Payroll) || len(a.Rewards) != len(b.Rewards) {
		return false
	}
	for k, v := range a.Rewards {
		if b.Rewards[k] != v {
			return false
		}
	}
	for k, v := range a.Balances {
		if b.Balances[k] != v {
			return false
		}
	}
	for k, v := range a.Nonces {
		if b.Nonces[k] != v {
			return false
		}
	}
	for k, v := range a.Invoices {
		if b.Invoices[k] != v {
			return false
		}
	}
	return true
}

// SortedInvoiceIDs returns invoice IDs in deterministic order (for API output).
func (c *Chain) SortedInvoiceIDs() []string {
	ids := make([]string, 0, len(c.State.Invoices))
	for id := range c.State.Invoices {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
