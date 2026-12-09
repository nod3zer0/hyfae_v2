package main

import (
	"encoding/json"
	"log"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/topic"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Network-pooling ticket 11: the day-zero network-map backfill. Every
// knowledge-ingest path is live-only-on-connected-relays — the control
// plane's REQ starts at "one minute ago", the people-set fetch covers
// only follows — so a node whose follows publish no NIP-65 lists stays
// on the bootstrap seeds forever, and relay convergence never
// bootstraps. This is the missing half: ONE query per boot, on the
// fallback fleet, for the low-frequency knowledge kinds strangers
// published this month, delivered through the engine so every existing
// module handler fires — relay lists (rendezvous), monitor reports and
// topic→relay signals (topic). Bounded: one query per seed, a 30-day
// window, a 500-event cap, no standing subscription, no watermark
// interaction, best-effort throughout.

// bootNetworkBackfillKinds are the kinds the one-shot query asks for:
// the person-documents and network knowledge whose old editions the
// live pump can never see. 30002 rides along (the grilled Q2 addition):
// topic signals are session-only in memory, so a fresh hyfae node
// inherits the pooled tag→relay map this way — the most direct
// expression of "autoconfigure best relays by mapping the nostr
// network".
var bootNetworkBackfillKinds = []int{
	rendezvous.KindRelayList,
	topic.KindSignal,
	network.KindRelayDiscovery,
}

const (
	bootNetworkBackfillWindow = 30 * 24 * time.Hour
	bootNetworkBackfillLimit  = 500
)

// bootNetworkBackfill runs the one-shot query and delivers every distinct
// returned event into the engine. deliver is the engine's DeliverEvent —
// passed as a func so tests can collect instead. Failures log and return:
// the boot never depends on the network being up (the browser tier's
// cold boot, a VPN flap, a night-long outage are all legitimate).
func bootNetworkBackfill(conn *network.ConnectionManager, deliver func(*nostr.Event)) {
	notes, err := conn.Query(network.Filter{
		Kinds:               bootNetworkBackfillKinds,
		Since:               time.Now().Add(-bootNetworkBackfillWindow),
		Limit:               bootNetworkBackfillLimit,
		Mode:                network.QueryRecent,
		FallbackToBootstrap: true,
	})
	if err != nil {
		// Best-effort by design: an unreachable network degrades to
		// today's behavior (live-only learning), never a failed boot.
		log.Printf("network backfill: %v\n", err)
		return
	}
	// The fallback fleet overlaps: the same event on several seeds comes
	// back several times. Dedup by id — every handler here is
	// replaceable-semantics idempotent anyway, but delivery is the
	// module handlers' cost, and paying it five times for one event is
	// the noise the dedup exists to prevent.
	seen := make(map[string]struct{}, len(notes))
	delivered := 0
	// The yield: each deliver() holds the store's single pooled
	// connection for its writes, and database/sql does not guarantee a
	// waiting op wins the next release — a 500-event burst delivered
	// back-to-back can starve an op that timed out at 4 s into the
	// burst (live: the wasm tier's first-boot backfill held the conn
	// through every foreground op's budget; 'sqlite3: interrupted' and
	// Dart-side TimeoutExceptions rode the same storm). A short pause
	// every 50 events costs ~1 s across the whole burst and lets the
	// waiting ops actually run.
	for _, note := range notes {
		if note.ID == "" {
			continue
		}
		if _, dup := seen[note.ID]; dup {
			continue
		}
		seen[note.ID] = struct{}{}
		var evt nostr.Event
		if err := json.Unmarshal(note.Raw, &evt); err != nil {
			continue // not a signed event this engine could ever dispatch
		}
		// The foreground yield (the firehose-priority fix): between
		// notes, pause while a UI request's op is running so its store
		// reads win the single-connection pool at the boundary. The
		// check-then-sleep race is benign — the next boundary re-checks.
		maybeYieldForForeground()
		deliver(&evt)
		delivered++
		if delivered%50 == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if delivered > 0 {
		log.Printf("network backfill: delivered %d knowledge events through the engine\n", delivered)
	}
}
