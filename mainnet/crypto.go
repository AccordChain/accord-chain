package main

// Original cryptography for Accord Mainnet v1.
// Ed25519 signatures (Go standard library only) and addresses derived
// from the public key. No code is copied from any other chain.

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// AddressFor returns the Accord address for a public key:
// "accord1" + hex(first 20 bytes of SHA-256(pubkey)).
func AddressFor(pub ed25519.PublicKey) string {
	h := sha256.Sum256(pub)
	return "accord1" + hex.EncodeToString(h[:20])
}

// KeyFile is the on-disk format for a private key. Mode 0600.
// The private key never leaves the operator's machine.
type KeyFile struct {
	PrivateKeyHex string `json:"private_key_hex"`
	PublicKeyHex  string `json:"public_key_hex"`
	Address       string `json:"address"`
}

// GenerateKey creates a fresh Ed25519 keypair from crypto/rand.
func GenerateKey() (ed25519.PrivateKey, ed25519.PublicKey, string, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, "", err
	}
	return priv, pub, AddressFor(pub), nil
}

// SaveKeyFile writes a keypair to path with mode 0600.
func SaveKeyFile(path string, priv ed25519.PrivateKey, pub ed25519.PublicKey) error {
	kf := KeyFile{
		PrivateKeyHex: hex.EncodeToString(priv.Seed()),
		PublicKeyHex:  hex.EncodeToString(pub),
		Address:       AddressFor(pub),
	}
	b, err := json.MarshalIndent(kf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0600)
}

// LoadKeyFile reads a keypair from path.
func LoadKeyFile(path string) (ed25519.PrivateKey, ed25519.PublicKey, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, "", err
	}
	var kf KeyFile
	if err := json.Unmarshal(b, &kf); err != nil {
		return nil, nil, "", err
	}
	seed, err := hex.DecodeString(kf.PrivateKeyHex)
	if err != nil {
		return nil, nil, "", fmt.Errorf("bad private key hex: %w", err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, nil, "", fmt.Errorf("private key seed must be %d bytes", ed25519.SeedSize)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	if AddressFor(pub) != kf.Address {
		return nil, nil, "", fmt.Errorf("key file address does not match public key")
	}
	return priv, pub, kf.Address, nil
}

// ParsePublicKey decodes a hex Ed25519 public key.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("public key must be %d bytes", ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}

// IsValidAddress reports whether s looks like an Accord address.
func IsValidAddress(s string) bool {
	if !strings.HasPrefix(s, "accord1") || len(s) != 7+40 {
		return false
	}
	_, err := hex.DecodeString(s[7:])
	return err == nil
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
