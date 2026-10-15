package identity

import (
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/nbd-wtf/go-nostr/nip19"
	"github.com/tyler-smith/go-bip32"
	"github.com/tyler-smith/go-bip39"
)

const (
	coinTypeNostr  = uint32(1237)
	hardenedOffset = uint32(0x80000000)
)

// Identity is the result of generating or restoring: a usable Signer,
// plus the mnemonic if one was involved (empty when restored from a raw
// key with no mnemonic). Identity carries no storage of its own —
// persisting it is a caller's concern, not this package's.
//
// Signer is the interface, not *LocalSigner: the browser tier's
// extension identity (ADR 0027, NIP-07) substitutes its own signer at
// the composition root, and Generate/Restore* still always return a
// LocalSigner-backed Identity for every local-key path.
type Identity struct {
	Signer   Signer
	Mnemonic string
}

// Generate creates a brand new identity: a fresh 24-word mnemonic and the
// Nostr signing key deterministically derived from it.
func Generate() (*Identity, error) {
	entropy, err := bip39.NewEntropy(256)
	if err != nil {
		return nil, fmt.Errorf("identity: generate entropy: %w", err)
	}
	mnemonic, err := bip39.NewMnemonic(entropy)
	if err != nil {
		return nil, fmt.Errorf("identity: generate mnemonic: %w", err)
	}
	return RestoreMnemonic(mnemonic)
}

// RestoreMnemonic re-derives the same Nostr signing key a mnemonic
// generated originally, so restoring on a new device reproduces the same
// public key.
func RestoreMnemonic(mnemonic string) (*Identity, error) {
	if !bip39.IsMnemonicValid(mnemonic) {
		return nil, fmt.Errorf("identity: invalid mnemonic")
	}
	seed := bip39.NewSeed(mnemonic, "")

	priv, err := deriveSecp256k1(seed, 0)
	if err != nil {
		return nil, fmt.Errorf("identity: derive signing key: %w", err)
	}
	signer, err := NewLocalSigner(hex.EncodeToString(priv[:]))
	if err != nil {
		return nil, err
	}
	return &Identity{Signer: signer, Mnemonic: mnemonic}, nil
}

// RestoreKey restores an identity directly from a raw Nostr private key,
// hex-encoded or nsec-encoded, with no mnemonic — the case where only the
// key itself was kept.
func RestoreKey(key string) (*Identity, error) {
	privHex := key
	if strings.HasPrefix(key, "nsec1") {
		_, decoded, err := nip19.Decode(key)
		if err != nil {
			return nil, fmt.Errorf("identity: invalid nsec: %w", err)
		}
		s, ok := decoded.(string)
		if !ok {
			return nil, fmt.Errorf("identity: nsec did not decode to a private key")
		}
		privHex = s
	}
	signer, err := NewLocalSigner(privHex)
	if err != nil {
		return nil, err
	}
	return &Identity{Signer: signer}, nil
}

// deriveSecp256k1 derives a Nostr signing key via BIP32/BIP44, ported
// unchanged from the prior identity implementation (pkg/identity) — this
// is pure key-derivation math with no storage coupling, so it moves as-is.
func deriveSecp256k1(seed []byte, account uint32) (priv [32]byte, err error) {
	child, err := bip32.NewMasterKey(seed)
	if err != nil {
		return
	}
	for _, idx := range []uint32{
		44 + hardenedOffset,
		coinTypeNostr + hardenedOffset,
		account + hardenedOffset,
		0, 0,
	} {
		child, err = child.NewChildKey(idx)
		if err != nil {
			return
		}
	}
	copy(priv[:], child.Key)
	return
}
