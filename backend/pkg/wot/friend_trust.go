package wot

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// Entry is a single tag-scoped trust judgment in the wire format friendship's
// gift-wrapped trust-share messages use.
type Entry struct {
	SubjectPub string  `json:"subjectPub"`
	Tag        string  `json:"tag"`
	Weight     float64 `json:"weight"`
}

// MyEntries returns the local user's own trust evaluations in the wire shape
// used to bulk-share them with a friend (see friendship.ShareTrustData).
func MyEntries(ctx context.Context, db *store.DB) ([]Entry, error) {
	evals, err := MyEvaluations(ctx, db)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(evals))
	for _, e := range evals {
		entries = append(entries, Entry{SubjectPub: e.SubjectPub, Tag: e.Tag, Weight: e.Weight})
	}
	return entries, nil
}

// UpsertFriendTrust stores one trust evaluation a friend shared with us, for
// future transitive-trust calculation (trust(friend) * decay — not yet
// computed anywhere). Single-entry, not batch: friendship.handleIncomingTrustShare
// loops over an incoming batch and logs failures per-item rather than
// aborting the whole share on one bad entry.
func UpsertFriendTrust(ctx context.Context, db *store.DB, friendPub string, e Entry) error {
	return db.Q.UpsertFriendTrust(ctx, dbgen.UpsertFriendTrustParams{
		FriendPub:  friendPub,
		SubjectPub: e.SubjectPub,
		Tag:        e.Tag,
		Weight:     e.Weight,
	})
}

// FriendTrustFor returns everything a specific friend has shared trust-wise —
// the raw ingredient for a future transitive-trust calculation.
func FriendTrustFor(ctx context.Context, db *store.DB, friendPub string) ([]dbgen.FriendTrust, error) {
	return db.Q.GetFriendTrustByFriend(ctx, friendPub)
}
