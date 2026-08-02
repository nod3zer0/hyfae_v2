package swarm

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type EmitFunc func(typ, mod, op string, payload []byte)

// UploadRequestHandler is set by the volunteer service when active.
// When non-nil, incoming Kind 20096 events are routed to it.
var activeUploadHandler struct {
	sync.RWMutex
	handler func(ctx context.Context, db *store.DB, req *UploadRequest)
}

// SetUploadRequestHandler registers a callback for handling incoming upload requests.
func SetUploadRequestHandler(h func(ctx context.Context, db *store.DB, req *UploadRequest)) {
	activeUploadHandler.Lock()
	activeUploadHandler.handler = h
	activeUploadHandler.Unlock()
}

// ClearUploadRequestHandler removes the upload request handler.
func ClearUploadRequestHandler() {
	activeUploadHandler.Lock()
	activeUploadHandler.handler = nil
	activeUploadHandler.Unlock()
}

// rateLimiter tracks announcement rates per pubkey.
type rateLimiter struct {
	mu     sync.Mutex
	counts map[string]int
	window time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		counts: make(map[string]int),
		window: time.Now(),
	}
}

const maxAnnouncementsPerMinute = 10

func (rl *rateLimiter) allow(pubkey string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if time.Since(rl.window) > time.Minute {
		rl.counts = make(map[string]int)
		rl.window = time.Now()
	}

	rl.counts[pubkey]++
	return rl.counts[pubkey] <= maxAnnouncementsPerMinute
}

// RegisterSync registers Nostr subscriptions for P2P peer discovery events.
// Must be called before relay.StartupSync.
func RegisterSync(ctx context.Context, db *store.DB, onUiEvent EmitFunc) {
	rl := newRateLimiter()

	relay.Register(relay.Subscription{
		Name:    "swarm/nip94",
		Filters: nostr.Filters{{Kinds: []int{KindNIP94FileMetadata}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeNIP94Manifest(ctx, db, ev)
		},
	})

	relay.Register(relay.Subscription{
		Name:    "swarm/seeder",
		Filters: nostr.Filters{{Kinds: []int{KindSeederAnnouncement}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			if !rl.allow(ev.PubKey) {
				log.Printf("[swarm] Rate-limited seeder announcement from %s", ev.PubKey[:8])
				return
			}
			storeSeederAnnouncement(ctx, db, ev)
		},
	})

	relay.Register(relay.Subscription{
		Name:    "swarm/attestation",
		Filters: nostr.Filters{{Kinds: []int{KindSeedingReport}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storePeerAttestation(ctx, db, ev)
		},
	})

	relay.Register(relay.Subscription{
		Name:    "swarm/volunteer",
		Filters: nostr.Filters{{Kinds: []int{KindVolunteerOffer}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeVolunteerOffer(ctx, db, ev)
		},
	})

	relay.Register(relay.Subscription{
		Name:    "swarm/upload-request",
		Filters: nostr.Filters{{Kinds: []int{KindUploadRequest}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			handleUploadRequest(ctx, db, ev)
		},
	})

	relay.Register(relay.Subscription{
		Name:    "swarm/upload-accept",
		Filters: nostr.Filters{{Kinds: []int{KindUploadAccept}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			handleUploadAccept(ctx, db, ev)
		},
	})

	relay.Register(relay.Subscription{
		Name:    "swarm/peer-addr",
		Filters: nostr.Filters{{Kinds: []int{KindPeerAddress}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storePeerAddress(ctx, db, ev)
		},
	})

	go seederPruneLoop(ctx, db)
	go routePruneLoop(ctx, db)

	log.Println("[swarm] Registered P2P subscriptions (Kind 1063/10094/20094/20095/20096/20097/30094).")
}

func storeNIP94Manifest(ctx context.Context, db *store.DB, ev *nostr.Event) {
	m, err := ParseNIP94Event(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse NIP-94 event: %v", err)
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[swarm] Failed to insert NIP-94 author node: %v", err)
	}

	sha256Short := m.SHA256
	if len(sha256Short) > 8 {
		sha256Short = sha256Short[:8]
	}
	log.Printf("[swarm] Stored NIP-94 manifest: sha256=%s url=%s from=%s", sha256Short, m.URL, ev.PubKey[:8])
}

func storeSeederAnnouncement(ctx context.Context, db *store.DB, ev *nostr.Event) {
	// Only trust announcements from nodes in our social graph
	if _, err := db.Q.GetNodeByPub(ctx, ev.PubKey); err != nil {
		return
	}

	a, err := ParseSeederAnnouncement(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse seeder announcement: %v", err)
		return
	}

	if a.ExpiresAt > 0 && a.ExpiresAt < time.Now().Unix() {
		return
	}

	expiresAt := a.ExpiresAt
	if expiresAt == 0 {
		expiresAt = time.Now().Add(SeederAnnounceTTL).Unix()
	}

	if a.PeerID != "" {
		db.Q.UpsertP2PPeer(ctx, dbgen.UpsertP2PPeerParams{
			PeerID:      a.PeerID,
			NostrPub:    ev.PubKey,
			Multiaddr:   a.Multiaddr,
			HttpGateway: a.HTTPGateway,
			Role:        "desktop",
		})
	}

	cidStr := a.CID
	if cidStr == "" {
		cidStr = a.SHA256
	}

	db.Q.UpsertP2PSeeder(ctx, dbgen.UpsertP2PSeederParams{
		Cid:         cidStr,
		PeerID:      a.PeerID,
		HttpGateway: a.HTTPGateway,
		AnnouncedAt: int64(ev.CreatedAt),
		ExpiresAt:   expiresAt,
	})

	db.Q.UpsertP2PRoute(ctx, dbgen.UpsertP2PRouteParams{
		Sha256Hash: a.SHA256,
		PeerPub:    ev.PubKey,
		Source:     "gossip",
		Confidence: 0.5,
		ExpiresAt:  expiresAt,
	})

	log.Printf("[swarm] Stored seeder: peer=%s cid=%s gateway=%s expires=%d",
		a.PeerID[:min(8, len(a.PeerID))], cidStr[:min(8, len(cidStr))], a.HTTPGateway, expiresAt)
}

func storePeerAttestation(ctx context.Context, db *store.DB, ev *nostr.Event) {
	a, err := ParsePeerAttestation(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse peer attestation: %v", err)
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[swarm] Failed to insert attester node: %v", err)
	}
	if err := db.Q.InsertNode(ctx, a.SubjectPub); err != nil {
		log.Printf("[swarm] Failed to insert subject node: %v", err)
	}

	db.Q.UpsertP2PReputation(ctx, dbgen.UpsertP2PReputationParams{
		SubjectPub:     a.SubjectPub,
		AttesterPub:    ev.PubKey,
		BytesReceived:  a.BytesReceived,
		BlocksReceived: a.BlocksReceived,
		EventID:        ev.ID,
	})

	log.Printf("[swarm] Stored peer attestation from %s about %s: %d bytes, %d blocks",
		ev.PubKey[:8], a.SubjectPub[:min(8, len(a.SubjectPub))], a.BytesReceived, a.BlocksReceived)
}

func storeVolunteerOffer(ctx context.Context, db *store.DB, ev *nostr.Event) {
	v, err := ParseVolunteerOffer(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse volunteer offer: %v", err)
		return
	}

	if v.ExpiresAt > 0 && v.ExpiresAt < time.Now().Unix() {
		return
	}

	if v.PeerID != "" {
		db.Q.UpsertP2PPeer(ctx, dbgen.UpsertP2PPeerParams{
			PeerID:      v.PeerID,
			NostrPub:    ev.PubKey,
			Multiaddr:   "",
			HttpGateway: v.HTTPGateway,
			Role:        "desktop",
		})
	}

	log.Printf("[swarm] Received volunteer offer from %s (peer=%s gateway=%s)",
		ev.PubKey[:min(8, len(ev.PubKey))], v.PeerID[:min(8, len(v.PeerID))], v.HTTPGateway)
}

func handleUploadRequest(ctx context.Context, db *store.DB, ev *nostr.Event) {
	activeUploadHandler.RLock()
	handler := activeUploadHandler.handler
	activeUploadHandler.RUnlock()

	if handler == nil {
		return
	}

	me, err := db.Q.GetUser(ctx)
	if err != nil {
		return
	}
	if ev.PubKey == me.NostrPub {
		return
	}

	req, err := ParseUploadRequest(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse upload request: %v", err)
		return
	}

	if req.TargetPub != "" && req.TargetPub != me.NostrPub {
		return
	}

	log.Printf("[swarm] Received upload request %s from %s (sha256=%s)",
		req.UploadID, ev.PubKey[:min(8, len(ev.PubKey))], req.SHA256[:min(8, len(req.SHA256))])
	handler(ctx, db, req)
}

func handleUploadAccept(ctx context.Context, db *store.DB, ev *nostr.Event) {
	a, err := ParseUploadAccept(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse upload accept: %v", err)
		return
	}

	me, meErr := db.Q.GetUser(ctx)
	if meErr != nil {
		return
	}
	if a.TargetPub != "" && a.TargetPub != me.NostrPub {
		return
	}

	DeliverAccept(a)
	log.Printf("[swarm] Received upload accept for %s from %s", a.UploadID, ev.PubKey[:min(8, len(ev.PubKey))])
}

func storePeerAddress(ctx context.Context, db *store.DB, ev *nostr.Event) {
	if _, err := db.Q.GetNodeByPub(ctx, ev.PubKey); err != nil {
		return
	}

	p, err := ParsePeerAddress(ev)
	if err != nil {
		log.Printf("[swarm] Failed to parse peer address: %v", err)
		return
	}

	if p.ExpiresAt > 0 && p.ExpiresAt < time.Now().Unix() {
		return
	}

	expiresAt := p.ExpiresAt
	if expiresAt == 0 {
		expiresAt = time.Now().Add(PeerAddressTTL).Unix()
	}

	multiaddrsJSON, _ := json.Marshal(p.Multiaddrs)

	db.Q.UpsertPeerAddr(ctx, dbgen.UpsertPeerAddrParams{
		NostrPub:    ev.PubKey,
		PeerID:      p.PeerID,
		Multiaddrs:  string(multiaddrsJSON),
		HttpGateway: p.HTTPGateway,
		YggAddr:     p.YggAddr,
		ExpiresAt:   expiresAt,
	})

	log.Printf("[swarm] Stored peer address from %s (peer=%s gateway=%s)",
		ev.PubKey[:min(8, len(ev.PubKey))], p.PeerID[:min(8, len(p.PeerID))], p.HTTPGateway)
}

func routePruneLoop(ctx context.Context, db *store.DB) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := db.Q.DeleteExpiredRoutes(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired routes: %v", err)
			}
			if err := db.Q.DeleteExpiredPeerAddrs(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired peer addrs: %v", err)
			}
		}
	}
}

// seederPruneLoop periodically removes expired seeder records.
func seederPruneLoop(ctx context.Context, db *store.DB) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := db.Q.DeleteExpiredSeeders(ctx); err != nil {
				log.Printf("[swarm] Failed to prune expired seeders: %v", err)
			}
		}
	}
}
