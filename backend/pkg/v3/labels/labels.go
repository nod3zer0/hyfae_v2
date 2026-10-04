// Package labels is the one place a kind:1985 NIP-32 label event is
// built or parsed (wayfinder ticket 02's extraction decision). Before
// this package the moderation module hand-rolled both halves; the other
// two hand-rolled constructions the decision named lived in the pre-v3
// pkg/wiki and pkg/twitter, which no longer build kind:1985 events at
// all (v3's wiki endorse/debunk is kind:8820 and tag-repair is rating's
// kind:8802 disputes), so moderation was the only live call site to
// migrate.
//
// The wire shape is NIP-32's labelled-event form: an e tag naming the
// target, an L tag carrying the namespace, and an l tag carrying the
// (value, namespace) pair. The namespace is the mechanism-level severity
// (ugc / annotation / appreciation, ADR 0022 as amended) — a closed set
// of exactly three, unlike the open value vocabulary under each.
package labels

import (
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// Kind is NIP-32's label kind — shared, like all NIP-32 usage, with any
// other label consumer, disambiguated by the L namespace tag. Deliberately
// reused rather than a custom kind (ADR 0011's reuse-by-default): a flag
// is a label, and standard clients can render it as one.
const Kind = 1985

// The three namespaces a label carries (the mechanism-level severity,
// ADR 0022 as amended): a warning, a neutral note, or a positive signal.
// Exactly these three — the namespace is a closed set, unlike the values
// under it.
const (
	NamespaceUGC          = "ugc"
	NamespaceAnnotation   = "annotation"
	NamespaceAppreciation = "appreciation"
)

// ValidNamespace reports whether ns is one of the three closed-set
// namespaces.
func ValidNamespace(ns string) bool {
	return ns == NamespaceUGC || ns == NamespaceAnnotation || ns == NamespaceAppreciation
}

// Label is the parsed form of one kind:1985 label event: what was
// labelled, by whom, with which namespace/value pair, and why.
type Label struct {
	// TargetID is the labelled event's id (a post, a comment, a wiki
	// revision — anything addressable by event id).
	TargetID string
	// LabelerPubkey is the label's author.
	LabelerPubkey string
	// Namespace is "ugc", "annotation", or "appreciation".
	Namespace string
	// Value is the open-vocabulary label under the namespace.
	Value string
	// Reason is optional prose (the event's content).
	Reason string
	// CreatedAt is unix seconds.
	CreatedAt int64
}

// Build constructs the unsigned kind:1985 event carrying one label, for
// the caller to sign. The shape is NIP-32's: e names the target, L the
// namespace, l the (value, namespace) pair.
func Build(pubkey, targetID, namespace, value, reason string, createdAt time.Time) nostr.Event {
	return nostr.Event{
		PubKey:    pubkey,
		Kind:      Kind,
		Content:   reason,
		CreatedAt: nostr.Timestamp(createdAt.Unix()),
		Tags: nostr.Tags{
			{"e", targetID},
			{"L", namespace},
			{"l", value, namespace},
		},
	}
}

// Parse extracts the Label a kind:1985 event carries. Resolved via a
// full loop rather than nostr.Tags.Find: a third-party client's event
// could carry more than one occurrence of a tag, and Find would silently
// take the first rather than the last. A tag this node never wrote can
// be absent; the corresponding field stays empty and the caller's own
// validity check decides what to do with it.
func Parse(evt nostr.Event) Label {
	var target, namespace, value string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			target = tag[1]
		case "L":
			namespace = tag[1]
		case "l":
			// A bare l value without its namespace annotation still names
			// a label; the L tag decides which namespace it belongs to.
			// Unconditional assignment, not a first-write-wins guard, so a
			// repeated l tag resolves the same last-wins way the e and L
			// branches above do.
			value = tag[1]
		}
	}
	return Label{
		TargetID:      target,
		LabelerPubkey: evt.PubKey,
		Namespace:     namespace,
		Value:         value,
		Reason:        evt.Content,
		CreatedAt:     int64(evt.CreatedAt),
	}
}
