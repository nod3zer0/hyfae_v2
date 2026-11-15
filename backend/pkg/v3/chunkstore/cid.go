//go:build !nop2p

package chunkstore

import (
	"encoding/hex"
	"fmt"

	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"
)

// SHA256ToCID returns a v1 raw-content CID for exactly 32 bytes of
// SHA-256 digest. It is a local content-addressing primitive only.
func SHA256ToCID(hexHash string) (cid.Cid, error) {
	hashBytes, err := hex.DecodeString(hexHash)
	if err != nil {
		return cid.Undef, fmt.Errorf("invalid hex hash: %w", err)
	}
	if len(hashBytes) != 32 {
		return cid.Undef, fmt.Errorf("expected 32 bytes for SHA256, got %d", len(hashBytes))
	}
	mh, err := multihash.Encode(hashBytes, multihash.SHA2_256)
	if err != nil {
		return cid.Undef, fmt.Errorf("multihash encode: %w", err)
	}
	return cid.NewCidV1(cid.Raw, mh), nil
}

// CIDToSHA256 returns the SHA-256 digest encoded by a raw local CID,
// rejecting incompatible metadata instead of guessing at an identity.
func CIDToSHA256(c cid.Cid) (string, error) {
	decoded, err := multihash.Decode(c.Hash())
	if err != nil {
		return "", fmt.Errorf("multihash decode: %w", err)
	}
	if decoded.Code != multihash.SHA2_256 {
		return "", fmt.Errorf("expected SHA2-256 multihash, got code %d", decoded.Code)
	}
	return hex.EncodeToString(decoded.Digest), nil
}
