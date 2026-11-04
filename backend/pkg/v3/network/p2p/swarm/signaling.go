package swarm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// PublishNIP94 creates and publishes a Kind 1063 file metadata event
// for a media file that this node is seeding.
func PublishNIP94(ctx context.Context, store repository.Store, signer identity.Signer, mgr *relay.Manager, manifest NIP94Manifest) error {
	evt := BuildNIP94Event(manifest)
	if err := signer.Sign(&evt); err != nil {
		return err
	}

	relay.PublishToRelays(ctx, mgr, &evt)
	log.Printf("[swarm] Published NIP-94 manifest for sha256=%s", manifest.SHA256[:min(8, len(manifest.SHA256))])
	return nil
}

// FindSeeders queries the local database for active seeders of a given SHA256 hash.
func FindSeeders(ctx context.Context, store repository.Store, sha256Hex string) ([]SeederInfo, error) {
	seeders, err := store.P2P().GetSeedersForCID(ctx, sha256Hex)
	if err != nil {
		return nil, err
	}

	result := make([]SeederInfo, 0, len(seeders))
	for _, s := range seeders {
		peer, err := store.P2P().GetPeer(ctx, s.PeerID)
		if err != nil {
			result = append(result, SeederInfo{
				PeerID:      s.PeerID,
				HTTPGateway: s.HTTPGateway,
			})
			continue
		}
		result = append(result, SeederInfo{
			PeerID:      s.PeerID,
			NostrPub:    peer.NostrPub,
			Multiaddr:   peer.Multiaddr,
			HTTPGateway: s.HTTPGateway,
			Role:        peer.Role,
		})
	}
	return result, nil
}

// SeederInfo combines seeder and peer data for the caller.
type SeederInfo struct {
	PeerID      string `json:"peerId"`
	NostrPub    string `json:"nostrPub,omitempty"`
	Multiaddr   string `json:"multiaddr,omitempty"`
	HTTPGateway string `json:"httpGateway,omitempty"`
	Role        string `json:"role,omitempty"`
}

// CacheAndAnnounce stores media data in the blockstore and records a
// routing table entry so we know we have this block locally.
func CacheAndAnnounce(ctx context.Context, store repository.Store, signer identity.Signer, dataDir, sha256Hex string, data []byte) error {
	hash := sha256.Sum256(data)
	actual := hex.EncodeToString(hash[:])
	if actual != sha256Hex {
		return fmt.Errorf("sha256 mismatch: expected %s, got %s", sha256Hex, actual)
	}

	blockDir := filepath.Join(dataDir, "blocks")
	os.MkdirAll(blockDir, 0o755)
	blockPath := filepath.Join(blockDir, sha256Hex)

	if err := os.WriteFile(blockPath, data, 0o644); err != nil {
		return fmt.Errorf("write block: %w", err)
	}

	// This block sits under its sha256 hex as the CID (CacheAndAnnounce is the
	// non-IPLD cache path), pinned=0.
	if err := store.P2P().PutBlock(ctx, repository.P2PBlock{
		CID:      sha256Hex,
		SHA256:   sha256Hex,
		DataPath: blockPath,
		Size:     int64(len(data)),
	}); err != nil {
		os.Remove(blockPath)
		return fmt.Errorf("index block: %w", err)
	}

	store.P2P().SaveRoute(ctx, repository.P2PRoute{
		SHA256:     sha256Hex,
		PeerPub:    signer.Pubkey(),
		Source:     "download",
		Confidence: 1.0,
		ExpiresAt:  time.Now().Add(24 * time.Hour).Unix(),
	})

	log.Printf("[swarm] Cached block: sha256=%s (%d bytes)", sha256Hex[:min(8, len(sha256Hex))], len(data))
	return nil
}
