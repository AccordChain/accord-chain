package main

// Persistent storage for Accord Mainnet v1.
// Data directory layout:
//   genesis.json   — chain genesis (allocations + validators)
//   chain.jsonl    — one JSON block per line, appended on commit
//   state.json     — atomic snapshot after each block
//   keys/*.key     — validator / operator key files (0600)

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func loadGenesis(path string) (*Genesis, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g Genesis
	if err := json.Unmarshal(b, &g); err != nil {
		return nil, err
	}
	if g.ChainID == "" || len(g.Validators) == 0 {
		return nil, fmt.Errorf("genesis must have a chain id and at least one validator")
	}
	return &g, nil
}

func saveGenesis(path string, g *Genesis) error {
	b, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0644)
}

// appendBlock appends one block to chain.jsonl.
func appendBlock(dataDir string, b *Block) error {
	f, err := os.OpenFile(filepath.Join(dataDir, "chain.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	enc, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = f.Write(append(enc, '\n'))
	return err
}

// saveState writes state.json atomically (temp file + rename).
func saveState(dataDir string, s *State) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dataDir, "state.json.tmp")
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dataDir, "state.json"))
}

// loadChain replays chain.jsonl from genesis to rebuild the chain.
// The genesis block (index 0) is recreated from the genesis file;
// its timestamp differs per init, so it is not compared by hash.
func loadChain(dataDir string, g *Genesis) (*Chain, error) {
	c := NewChain(g)
	path := filepath.Join(dataDir, "chain.jsonl")
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var b Block
		if err := json.Unmarshal(line, &b); err != nil {
			return nil, fmt.Errorf("corrupt chain file: %w", err)
		}
		if b.Index == 0 {
			continue // genesis is recreated from the genesis file
		}
		if err := c.ApplyBlock(&b); err != nil {
			return nil, fmt.Errorf("replay block %d: %w", b.Index, err)
		}
	}
	return c, sc.Err()
}

// replaceChain swaps in a longer, validated chain (peer sync) and
// rewrites chain.jsonl + state.json from scratch.
func replaceChain(dataDir string, c *Chain, blocks []*Block) error {
	fresh := NewChain(c.Genesis)
	for _, b := range blocks {
		if b.Index == 0 {
			continue
		}
		if err := fresh.ApplyBlock(b); err != nil {
			return err
		}
	}
	// Write new chain file atomically.
	tmp := filepath.Join(dataDir, "chain.jsonl.tmp")
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	for _, b := range fresh.Blocks[1:] {
		enc, err := json.Marshal(b)
		if err != nil {
			f.Close()
			return err
		}
		if _, err := f.Write(append(enc, '\n')); err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dataDir, "chain.jsonl")); err != nil {
		return err
	}
	c.Blocks = fresh.Blocks
	c.State = fresh.State
	c.Mempool = []*Tx{}
	c.txHashes = map[string]bool{}
	for _, b := range fresh.Blocks {
		for _, t := range b.Txs {
			c.txHashes[t.Hash] = true
		}
	}
	return saveState(dataDir, c.State)
}
