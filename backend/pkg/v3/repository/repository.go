// Package repository defines the storage interfaces for the v3 domain.
//
// Usage pattern:
//
//	store, err := sql.NewStore("path/to/app.db")
//	defer store.Close()
//
//	node, err := store.Nodes().Get(ctx, pubkey)
//
// Transactions:
//
//	err = store.WithTx(ctx, func(tx repository.Store) error {
//	    if err := tx.Nodes().Save(ctx, node); err != nil { return err }
//	    return tx.Notes().Save(ctx, note)
//	})
package repository

import (
	"context"
	"errors"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// ErrNotFound is returned by Get operations when the entity does not exist.
var ErrNotFound = errors.New("not found")

// ErrAlreadyResolved is returned by DisputeRepository.Resolve when the
// dispute is not currently pending — resolution is a one-way, terminal
// transition, so resolving twice (which would compound a trust penalty)
// or flipping an already-resolved verdict (without reversing its effect)
// are both rejected rather than silently applied.
var ErrAlreadyResolved = errors.New("dispute already resolved")

// NodeRepository persists social nodes (user profiles).
type NodeRepository interface {
	// Save inserts or updates a node (upsert by pubkey).
	Save(ctx context.Context, node social.Node) error
	// Get returns a node by pubkey. Returns ErrNotFound if absent.
	Get(ctx context.Context, pubkey string) (social.Node, error)
	// Delete removes a node by pubkey. No-ops if absent.
	Delete(ctx context.Context, pubkey string) error
	// List returns all stored nodes.
	List(ctx context.Context) ([]social.Node, error)
}

// NoteRepository persists network notes (posts/events).
type NoteRepository interface {
	// Save inserts or updates a note (upsert by ID), replacing its tag set
	// atomically with note.Tags.
	Save(ctx context.Context, note network.Note) error
	// Get returns a note by ID, tags included. Returns ErrNotFound if absent.
	Get(ctx context.Context, id string) (network.Note, error)
	// Delete removes a note by ID (and its tags). No-ops if absent.
	Delete(ctx context.Context, id string) error
	// List returns all stored notes ordered by timestamp descending.
	List(ctx context.Context) ([]network.Note, error)
	// ListByAuthor returns notes by a specific author pubkey.
	ListByAuthor(ctx context.Context, pubkey string) ([]network.Note, error)
	// ListByKind returns notes of a specific kind.
	ListByKind(ctx context.Context, kind int) ([]network.Note, error)
	// ListByTag returns every note of the given kind carrying tag, most
	// recently updated first — the storage behind a tag feed. Tags are
	// flat (ADR 0010): this is a plain membership lookup, never a
	// hierarchy walk. Scoped to kind (ticket 11): a comment copies its
	// root's tags for rating credit, so a tag-only lookup would otherwise
	// mix comments in with whatever kind the caller actually wants.
	ListByTag(ctx context.Context, tag string, kind int) ([]network.Note, error)
	// ListByRoot returns every note in a thread (a comment at any nesting
	// depth whose ReplyTo.Root is rootID), oldest first — the storage
	// behind reading a discussion (ticket 11).
	ListByRoot(ctx context.Context, rootID string) ([]network.Note, error)
}

// WoTRepository persists Web-of-Trust ratings.
//
// Separation of concerns:
//   - Self vector  (t): the local user's own direct ratings.
//   - Peer matrix (M): gossip ratings received from the network.
//   - Computed scores are never stored; they are always derived at runtime.
type WoTRepository interface {
	// --- Self vector ---

	// SaveSelfRating upserts the local user's rating for targetID under tag.
	SaveSelfRating(ctx context.Context, tag, targetID string, score float64) error
	// DeleteSelfRating removes the local user's rating for targetID under tag.
	DeleteSelfRating(ctx context.Context, tag, targetID string) error
	// LoadSelfVector loads the full self vector: tag → targetID → score.
	LoadSelfVector(ctx context.Context) (map[string]map[string]float64, error)

	// --- Peer matrix ---

	// SavePeerRating upserts a single peer rating.
	SavePeerRating(ctx context.Context, senderID, tag, targetID string, score float64) error
	// BatchSavePeerRatings persists a bulk payload atomically (maps to IngestBulk batches).
	// updates: tag → targetID → score
	BatchSavePeerRatings(ctx context.Context, senderID string, updates map[string]map[string]float64) error
	// DeletePeerRating removes a single peer rating.
	DeletePeerRating(ctx context.Context, senderID, tag, targetID string) error
	// LoadPeerMatrix loads the full peer matrix: tag → senderID → targetID → score.
	LoadPeerMatrix(ctx context.Context) (map[string]map[string]map[string]float64, error)
}

// FriendshipStatus is the state of a friendship record from this node's
// own point of view.
type FriendshipStatus string

const (
	FriendshipPending  FriendshipStatus = "pending"
	FriendshipAccepted FriendshipStatus = "accepted"
	FriendshipRejected FriendshipStatus = "rejected"
)

// FriendshipDirection records who initiated the request.
type FriendshipDirection string

const (
	// FriendshipOutgoing means this node sent the request.
	FriendshipOutgoing FriendshipDirection = "outgoing"
	// FriendshipIncoming means this node received the request.
	FriendshipIncoming FriendshipDirection = "incoming"
)

// Friendship is a friend request/relationship record with one specific
// peer, from this node's own point of view — one row per peer, not one
// row per party to the relationship (there is no shared/global table;
// each node keeps only its own view).
type Friendship struct {
	PeerPubkey string
	Direction  FriendshipDirection
	Status     FriendshipStatus
	// UpdatedAt is unix seconds.
	UpdatedAt int64
}

// FriendshipRepository persists friend request/relationship state. This
// is deliberately narrow — just what the friendship module needs — not a
// generic cross-entity relationship/edge table.
type FriendshipRepository interface {
	// Upsert saves or updates the friendship record for f.PeerPubkey.
	Upsert(ctx context.Context, f Friendship) error
	// Get returns the friendship record for peerPubkey. Returns
	// ErrNotFound if absent.
	Get(ctx context.Context, peerPubkey string) (Friendship, error)
	// List returns every friendship record, most recently updated first.
	List(ctx context.Context) ([]Friendship, error)
	// ListByStatus returns every friendship record with the given
	// status, most recently updated first.
	ListByStatus(ctx context.Context, status FriendshipStatus) ([]Friendship, error)
	// Delete removes the friendship record for peerPubkey. No-ops if absent.
	Delete(ctx context.Context, peerPubkey string) error
}

// Rating is one rater's two-axis judgement of one post (ADR 0008): quality
// (unsigned — how well-made) is what person-trust derives from; agreement
// (signed — do I agree) is stored and shown but never aggregated into
// trust (ADR 0009 — agreement is never derived or propagated, not even
// one hop, not even locally).
type Rating struct {
	PostID       string
	RaterPubkey  string
	AuthorPubkey string
	Agreement    float64 // signed, e.g. -1..+1
	Quality      float64 // unsigned, e.g. 0..1
	// CreatedAt is unix seconds.
	CreatedAt int64
}

// RatingRepository persists individual ratings — the raw material
// person-trust is aggregated from. Computed trust itself is never stored
// here; that lives in WoTRepository's self vector.
type RatingRepository interface {
	// Save upserts rater's rating of a post (upsert by PostID+RaterPubkey
	// — a rater has at most one rating per post, revisable).
	Save(ctx context.Context, r Rating) error
	// Get returns rater's rating of a post. Returns ErrNotFound if absent.
	Get(ctx context.Context, postID, raterPubkey string) (Rating, error)
	// AverageQualityForAuthorTag averages the quality axis across every
	// rating rater has given to a post by author carrying tag — the
	// aggregate person-trust derives from. n is the number of ratings
	// averaged; n == 0 means rater has never rated author under tag.
	AverageQualityForAuthorTag(ctx context.Context, rater, author, tag string) (avg float64, n int, err error)
}

// DisputeStatus is where a tag-repair dispute stands.
type DisputeStatus string

const (
	DisputePending DisputeStatus = "pending"
	DisputeValid   DisputeStatus = "valid"
	DisputeInvalid DisputeStatus = "invalid"
)

// TagDispute is a claim that tag is irrelevant to a specific post
// (tag-repair, ADR 0008). Resolving one invalid is what costs the
// disputer trust in that tag.
type TagDispute struct {
	PostID         string
	Tag            string
	DisputerPubkey string
	Status         DisputeStatus
	// CreatedAt is unix seconds.
	CreatedAt int64
}

// DisputeRepository persists tag-repair disputes.
type DisputeRepository interface {
	// Save upserts a dispute (upsert by PostID+Tag+DisputerPubkey);
	// re-disputing refreshes CreatedAt but never resets an existing
	// resolution.
	Save(ctx context.Context, d TagDispute) error
	// Get returns one dispute. Returns ErrNotFound if absent.
	Get(ctx context.Context, postID, tag, disputerPubkey string) (TagDispute, error)
	// Resolve marks a pending dispute valid or invalid. Returns
	// ErrAlreadyResolved if the dispute is not currently pending.
	Resolve(ctx context.Context, postID, tag, disputerPubkey string, valid bool) error
	// List returns every dispute, most recently raised first.
	List(ctx context.Context) ([]TagDispute, error)
}

// Store is the top-level storage abstraction.
// Obtain one from a concrete constructor (e.g. sql.NewStore).
type Store interface {
	Nodes() NodeRepository
	Notes() NoteRepository
	WoT() WoTRepository
	Friendship() FriendshipRepository
	Ratings() RatingRepository
	Disputes() DisputeRepository

	// WithTx runs fn inside a single atomic transaction.
	// The Store passed to fn shares the same transaction scope.
	// fn returning a non-nil error causes a rollback; nil commits.
	WithTx(ctx context.Context, fn func(Store) error) error

	// Close releases any underlying resources (connections, file handles).
	Close() error
}
