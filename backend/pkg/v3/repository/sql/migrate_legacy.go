package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// MigrateLegacyP2P carries the pre-v3 libp2p plane forward from the legacy
// hyfae.db into this store (v2-retirement ticket 03). It exists so the
// upgrade keeps, in order of how badly a node would miss them:
//
//  1. p2p_identity -- the libp2p keypair. Lost, the node silently re-keys
//     on next start, changing its PeerID and orphaning every announced
//     address and route pointing at the old one.
//  2. The user-intent config keys (ygg seed, swarm.enabled/port/role,
//     blossom.enabled), adopted only when the v3 settings row is absent.
//     The write-only diagnostic keys (swarm.peer_id/multiaddr/data_dir/
//     gateway_url) are deliberately not carried: start rewrites them, and
//     importing stale ones would lie until then.
//  3. The swarm tables (peers, peer addrs, routes, blocks, seeders,
//     reputation) as plain upserts -- "a peer that had routes before the
//     upgrade still has them after". p2p_ledger rows are NOT carried: that
//     table's writer was never wired (census T1), so the only possible
//     contents is zeros other nodes never saw.
//
// Idempotent by construction: identity and settings adopt only into an
// absent v3 row, the table upserts conflict-merge (routes keep MAX
// confidence, attestations keep the newest updated_at), so a second run
// is a no-op. One caveat: SavePeer/SavePeerAddr stamp last_seen/
// updated_at as now() by design, so migrated rows' freshness clock
// restarts at migration time; the TTL that matters (expires_at) is
// preserved verbatim.
//
// The legacy database is opened READ-ONLY and never deleted: it is the
// user's own pre-upgrade data directory content, and ticket 04's decision
// is that the migrator stays permanently as the back-up path -- it no-ops
// in milliseconds when hyfae.db is absent, so there is no reason to give
// the copy step a sunset date. A missing or unreadable legacy file is not
// an error: there was simply nothing to carry forward. The migrator reads
// it via raw database/sql (the pkg/store that used to own it is gone) and
// survives absent legacy tables per-table.
func MigrateLegacyP2P(ctx context.Context, store *SQLStore, legacyPath string) error {
	if _, err := os.Stat(legacyPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("stat legacy db: %w", err)
	}

	legacy, err := sql.Open("sqlite3", "file:"+legacyPath+"?mode=ro")
	if err != nil {
		return fmt.Errorf("open legacy db: %w", err)
	}
	defer legacy.Close()
	if err := legacy.PingContext(ctx); err != nil {
		// An unreadable file at the path (not a sqlite database) must not
		// abort boot -- it just isn't a legacy plane to carry forward.
		log.Printf("[migrate] legacy db %s unreadable, skipping: %v", legacyPath, err)
		return nil
	}

	p2p := store.P2P()

	if err := migrateLegacyIdentity(ctx, legacy, p2p); err != nil {
		return err
	}
	if err := migrateLegacySettings(ctx, legacy, store.Settings()); err != nil {
		return err
	}
	for _, step := range []struct {
		name string
		run  func(context.Context, *sql.DB, repository.P2PRepository) error
	}{
		{"p2p_block", migrateLegacyBlocks},
		{"p2p_peer", migrateLegacyPeers},
		{"p2p_peer_addr", migrateLegacyPeerAddrs},
		{"p2p_route", migrateLegacyRoutes},
		{"p2p_seeder", migrateLegacySeeders},
		{"p2p_reputation", migrateLegacyReputation},
	} {
		if err := step.run(ctx, legacy, p2p); err != nil {
			if isMissingTable(err) {
				continue
			}
			return fmt.Errorf("migrate %s: %w", step.name, err)
		}
	}
	return nil
}

// errMissingTable spots the "no such table" error a legacy database from
// before the p2p plane existed would produce.
var errMissingTable = errors.New("no such table")

func isMissingTable(err error) bool {
	return errors.Is(err, errMissingTable) || containsNoSuchTable(err)
}

// scanTable runs query (with an ordering clause the caller includes) and
// calls fn per row. "no such table" becomes errMissingTable.
func scanTable(ctx context.Context, db *sql.DB, query string, scan func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		if containsNoSuchTable(err) {
			return errMissingTable
		}
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		if containsNoSuchTable(err) {
			return errMissingTable
		}
		return err
	}
	return nil
}

func containsNoSuchTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}

func migrateLegacyIdentity(ctx context.Context, legacy *sql.DB, p2p repository.P2PRepository) error {
	var peerID string
	var privKey, yggKey []byte
	err := legacy.QueryRowContext(ctx,
		"SELECT peer_id, private_key, ygg_private_key FROM p2p_identity LIMIT 1",
	).Scan(&peerID, &privKey, &yggKey)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows), containsNoSuchTable(err):
		return nil
	default:
		return fmt.Errorf("read legacy identity: %w", err)
	}

	// Adopt only into an empty slot: an existing v3 identity (this node
	// already re-keyed, deliberately or not) is never overwritten.
	if _, err := p2p.GetIdentity(ctx); err == nil {
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("read v3 identity: %w", err)
	}

	if err := p2p.SaveIdentity(ctx, repository.P2PIdentity{
		PeerID:        peerID,
		PrivateKey:    privKey,
		YggPrivateKey: yggKey,
	}); err != nil {
		return fmt.Errorf("save migrated identity: %w", err)
	}
	log.Printf("[migrate] carried p2p_identity forward (peer %s)", peerID[:min(12, len(peerID))])
	return nil
}

// migrateLegacyKeys are the legacy config keys that carry user intent
// across the upgrade. The diagnostics swarm.* keys (peer_id, multiaddr,
// data_dir, gateway_url) are excluded -- start rewrites them.
var migrateLegacyKeys = []string{
	"ygg.ed25519_seed",
	"swarm.enabled",
	"swarm.port",
	"swarm.role",
	"blossom.enabled",
}

func migrateLegacySettings(ctx context.Context, legacy *sql.DB, settings repository.SettingsRepository) error {
	for _, key := range migrateLegacyKeys {
		// Never clobber a key the v3 store already holds -- a setting the
		// user changed post-upgrade must win over the legacy value.
		if _, err := settings.Get(ctx, key); err == nil {
			continue
		} else if !errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("read setting %s: %w", key, err)
		}

		var value string
		err := legacy.QueryRowContext(ctx, "SELECT value FROM config WHERE key = ?", key).Scan(&value)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows), containsNoSuchTable(err):
			continue
		default:
			return fmt.Errorf("read legacy config %s: %w", key, err)
		}
		if err := settings.Save(ctx, key, value); err != nil {
			return fmt.Errorf("save migrated setting %s: %w", key, err)
		}
		log.Printf("[migrate] carried config %s forward", key)
	}
	return nil
}

func migrateLegacyBlocks(ctx context.Context, legacy *sql.DB, p2p repository.P2PRepository) error {
	n := 0
	err := scanTable(ctx, legacy,
		"SELECT cid, sha256_hash, data_path, size_bytes, pinned, created_at FROM p2p_block",
		func(rows *sql.Rows) error {
			var b repository.P2PBlock
			var pinned int64
			if err := rows.Scan(&b.CID, &b.SHA256, &b.DataPath, &b.Size, &pinned, &b.CreatedAt); err != nil {
				return err
			}
			b.Pinned = pinned != 0
			if err := p2p.PutBlock(ctx, b); err != nil {
				return err
			}
			n++
			return nil
		})
	if err == nil && n > 0 {
		log.Printf("[migrate] carried %d p2p_block rows forward", n)
	}
	return err
}

func migrateLegacyPeers(ctx context.Context, legacy *sql.DB, p2p repository.P2PRepository) error {
	n := 0
	err := scanTable(ctx, legacy,
		"SELECT peer_id, nostr_pub, multiaddr, http_gateway, role FROM p2p_peer",
		func(rows *sql.Rows) error {
			var p repository.P2PPeer
			if err := rows.Scan(&p.PeerID, &p.NostrPub, &p.Multiaddr, &p.HTTPGateway, &p.Role); err != nil {
				return err
			}
			if err := p2p.SavePeer(ctx, p); err != nil {
				return err
			}
			n++
			return nil
		})
	if err == nil && n > 0 {
		log.Printf("[migrate] carried %d p2p_peer rows forward", n)
	}
	return err
}

func migrateLegacyPeerAddrs(ctx context.Context, legacy *sql.DB, p2p repository.P2PRepository) error {
	n := 0
	err := scanTable(ctx, legacy,
		"SELECT nostr_pub, peer_id, multiaddrs, http_gateway, ygg_addr, expires_at FROM p2p_peer_addr",
		func(rows *sql.Rows) error {
			var a repository.P2PPeerAddr
			if err := rows.Scan(&a.NostrPub, &a.PeerID, &a.Multiaddrs, &a.HTTPGateway, &a.YggAddr, &a.ExpiresAt); err != nil {
				return err
			}
			if err := p2p.SavePeerAddr(ctx, a); err != nil {
				return err
			}
			n++
			return nil
		})
	if err == nil && n > 0 {
		log.Printf("[migrate] carried %d p2p_peer_addr rows forward", n)
	}
	return err
}

func migrateLegacyRoutes(ctx context.Context, legacy *sql.DB, p2p repository.P2PRepository) error {
	n := 0
	err := scanTable(ctx, legacy,
		"SELECT sha256_hash, peer_pub, source, confidence, expires_at FROM p2p_route",
		func(rows *sql.Rows) error {
			var r repository.P2PRoute
			if err := rows.Scan(&r.SHA256, &r.PeerPub, &r.Source, &r.Confidence, &r.ExpiresAt); err != nil {
				return err
			}
			if err := p2p.SaveRoute(ctx, r); err != nil {
				return err
			}
			n++
			return nil
		})
	if err == nil && n > 0 {
		log.Printf("[migrate] carried %d p2p_route rows forward", n)
	}
	return err
}

func migrateLegacySeeders(ctx context.Context, legacy *sql.DB, p2p repository.P2PRepository) error {
	n := 0
	err := scanTable(ctx, legacy,
		"SELECT cid, peer_id, http_gateway, announced_at, expires_at FROM p2p_seeder",
		func(rows *sql.Rows) error {
			var s repository.P2PSeeder
			if err := rows.Scan(&s.CID, &s.PeerID, &s.HTTPGateway, &s.AnnouncedAt, &s.ExpiresAt); err != nil {
				return err
			}
			if err := p2p.SaveSeeder(ctx, s); err != nil {
				return err
			}
			n++
			return nil
		})
	if err == nil && n > 0 {
		log.Printf("[migrate] carried %d p2p_seeder rows forward", n)
	}
	return err
}

func migrateLegacyReputation(ctx context.Context, legacy *sql.DB, p2p repository.P2PRepository) error {
	n := 0
	err := scanTable(ctx, legacy,
		"SELECT subject_pub, attester_pub, bytes_received, blocks_received, event_id, updated_at FROM p2p_reputation",
		func(rows *sql.Rows) error {
			var a repository.P2PAttestation
			if err := rows.Scan(&a.SubjectPub, &a.AttesterPub, &a.BytesReceived, &a.BlocksReceived, &a.EventID, &a.UpdatedAt); err != nil {
				return err
			}
			if err := p2p.SaveAttestation(ctx, a); err != nil {
				return err
			}
			n++
			return nil
		})
	if err == nil && n > 0 {
		log.Printf("[migrate] carried %d p2p_reputation rows forward", n)
	}
	return err
}
