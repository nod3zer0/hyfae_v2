package network

import (
	"context"
	"time"
)

// TagActivityKindRelay and TagActivityKindPeer discriminate the durable
// atlas's two subject namespaces (network-resilience ticket 02): where
// a tag's content is observed to live (relay routing), and who is
// observed participating in a tag (the people-discovery follow-up —
// same atlas, different reader).
const (
	TagActivityKindRelay     = "relay"
	TagActivityKindPeer      = "peer"
	TagActivityKindPeerServe = "peer-serve"
)

// TagActivityEntry is one durable (tag, subject) observation row: how
// many times a tag was seen on the subject and when it was last seen.
// The type lives here rather than in repository because the network
// package sits below the store (the RequestHistory readout's own
// precedent) — repository's TagActivityRepository satisfies the
// TagActivityAtlas seam below structurally.
type TagActivityEntry struct {
	Tag          string `json:"tag"`
	Subject      string `json:"subject"` // relay ID or peer pubkey, per Kind
	Kind         string `json:"kind"`
	Observations int    `json:"observations"`
	LastSeen     int64  `json:"lastSeen"`
}

// TagActivityAtlas is the durable topic-activity seam
// (network-resilience ticket 02): the view flushes its deltas in and
// seeds its map back out through this, whatever store sits behind it.
type TagActivityAtlas interface {
	// RecordTagActivity upserts one observation: existing rows
	// increment and refresh last_seen, new rows insert.
	RecordTagActivity(ctx context.Context, entry TagActivityEntry) error
	// ListTagActivity returns every row of one kind, most observed
	// first within a tag — the boot seed reads it whole.
	ListTagActivity(ctx context.Context, kind string) ([]TagActivityEntry, error)
	// PruneTagActivity drops rows older than the horizon: a size
	// bound, not a scoring change.
	PruneTagActivity(ctx context.Context, olderThan int64) error
}

// TagActivityRetention is the durable atlas's horizon
// (network-resilience ticket 02): a relay that has not served a tag in
// a month is no longer where the tag lives, so pruning at thirty days
// is a size bound, not a scoring change. The in-memory view keeps no
// horizon of its own — it dies with the process, which is precisely
// what the durable half exists to survive.
const TagActivityRetention = 30 * 24 * time.Hour
