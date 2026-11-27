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

// maxLabelFieldBytes bounds one label's open-vocabulary value and its
// free-text reason at the ingest seam (the sweep's security H3, ticket
// 01's parse-side half). A label value is unbounded attacker text: the
// l tag and the content both land verbatim in durable rows, and a row
// per label per post is the exact growth a byte cap bounds. One KiB
// holds every value this substrate's vocabulary uses with room for a
// substantive reason.
const maxLabelFieldBytes = 1 << 10

// WithinBudget reports whether a label's value and reason fit the
// ingest byte cap. Callers at the ingest seam reject the whole event
// when this fails: a label whose value or reason exceeds the cap is
// attacker bulk, not prose, and no part of it should land.
func WithinBudget(value, reason string) bool {
	return len(value) <= maxLabelFieldBytes && len(reason) <= maxLabelFieldBytes
}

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
	// revision — anything addressable by event id). Empty for a
	// profile label.
	TargetID string
	// TargetPubkey is the labelled person's pubkey (a profile label,
	// NIP-32's p-tag form — block-and-report ticket 02). Empty for an
	// event or media label.
	TargetPubkey string
	// TargetSHA256 is the labelled attachment's content hash, NIP-92 imeta's
	// x field. Empty for event and profile labels.
	TargetSHA256 string
	// TargetURL is the labelled link object (the objects feature), the
	// note's own "r" tag form. Empty for every other label shape.
	TargetURL string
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

// BuildForProfile constructs the unsigned kind:1985 event carrying one
// profile label (block-and-report ticket 02): NIP-32's own p-tag target
// form — the labelled thing is a person, not an event. Same L/l pair,
// same closed namespaces, same open vocabulary; only the target tag
// differs, so a standard client renders it as an ordinary label.
func BuildForProfile(pubkey, subjectPubkey, namespace, value, reason string, createdAt time.Time) nostr.Event {
	return nostr.Event{
		PubKey:    pubkey,
		Kind:      Kind,
		Content:   reason,
		CreatedAt: nostr.Timestamp(createdAt.Unix()),
		Tags: nostr.Tags{
			{"p", subjectPubkey},
			{"L", namespace},
			{"l", value, namespace},
		},
	}
}

// BuildForURL constructs the unsigned kind:1985 event carrying one link
// label (the objects feature, grilling Q10). The note's own "r" tag
// names the target; the L/l pair and vocabulary are unchanged.
func BuildForURL(pubkey, targetURL, namespace, value, reason string, createdAt time.Time) nostr.Event {
	return nostr.Event{
		PubKey:    pubkey,
		Kind:      Kind,
		Content:   reason,
		CreatedAt: nostr.Timestamp(createdAt.Unix()),
		Tags: nostr.Tags{
			{"r", targetURL},
			{"L", namespace},
			{"l", value, namespace},
		},
	}
}

// BuildForMedia constructs the unsigned kind:1985 event carrying one
// attachment label (media-flags ticket 01). NIP-92 imeta's x field names the
// content hash; the L/l pair and vocabulary are unchanged.
func BuildForMedia(pubkey, sha256, namespace, value, reason string, createdAt time.Time) nostr.Event {
	return nostr.Event{
		PubKey:    pubkey,
		Kind:      Kind,
		Content:   reason,
		CreatedAt: nostr.Timestamp(createdAt.Unix()),
		Tags: nostr.Tags{
			{"x", sha256},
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
//
// Multiple target tags are the poster's ambiguity. The last e, p, or x tag
// wins and clears both other targets, so exactly one ingest route fires. This
// is deliberately the same last-occurrence rule as the other repeated tags.
func Parse(evt nostr.Event) Label {
	var target, targetPubkey, targetSHA256, targetURL, namespace, value string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			target = tag[1]
			targetPubkey = ""
			targetSHA256 = ""
			targetURL = ""
		case "p":
			target = ""
			targetPubkey = tag[1]
			targetSHA256 = ""
			targetURL = ""
		case "x":
			target = ""
			targetPubkey = ""
			targetSHA256 = tag[1]
			targetURL = ""
		case "r":
			target = ""
			targetPubkey = ""
			targetSHA256 = ""
			targetURL = tag[1]
		case "L":
			namespace = tag[1]
		case "l":
			// A bare l value without its namespace annotation still names
			// a label; the L tag decides which namespace it belongs to.
			value = tag[1]
		}
	}
	return Label{
		TargetID:      target,
		TargetPubkey:  targetPubkey,
		TargetSHA256:  targetSHA256,
		TargetURL:     targetURL,
		LabelerPubkey: evt.PubKey,
		Namespace:     namespace,
		Value:         value,
		Reason:        evt.Content,
		CreatedAt:     int64(evt.CreatedAt),
	}
}
