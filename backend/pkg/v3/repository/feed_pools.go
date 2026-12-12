package repository

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

const (
	PoolTrusted  = "trusted"
	PoolRated    = "rated"
	PoolBoD      = "bod"
	PoolBackfill = "backfill"
	PoolAsks     = "asks"

	DefaultTrustedCutoff = 0.5
)

// Pool applies the shared first-match assignment. Neutral 0.5 is not earned
// trust: only a followed author or an in-graph author at the trust threshold
// enters Trusted. An unknown author reaches BoD before any quality floor can
// incorrectly demote them into the backfill tail.
func (r FeedPoolRow) Pool(qualityFloor, distrustFloor float64) string {
	switch {
	case r.Followed || (r.InGraph && r.Trust >= DefaultTrustedCutoff):
		return PoolTrusted
	case r.InGraph && r.Trust < distrustFloor:
		return PoolBackfill
	case r.Rated && r.Quality >= qualityFloor:
		return PoolRated
	case !r.Rated && r.Unknown:
		return PoolBoD
	default:
		return PoolBackfill
	}
}

// FeedPoolRow is the current projection of one kind-1 note. Ratings and tags
// remain normalized in their own tables; the row stores their current viewer-
// specific consequences so a feed read never rehydrates WoT or recomputes them.
type FeedPoolRow struct {
	Note              network.Note
	Rated             bool
	CrowdQuality      float64
	Quality           float64
	Lean              float64
	OwnRated          bool
	OwnAgreement      float64
	Trust             float64
	InGraph           bool
	Followed          bool
	Unknown           bool
	PostingRatePerDay float64
	CampaignKey       string
	// RaterPubkeys is the post's rater set (the endorsement set the 6c
	// bridge-agreement visibility term reads): who rated this post, as
	// the viewer's store saw it. Materialized beside the other
	// viewer-specific consequences; the rebuild collects them from the
	// ratings table like the quality/lean aggregates.
	RaterPubkeys []string
	// Reposts is the number of distinct reposters this store has seen
	// for the post — the materialized spread signal (W2's fix): a kind-6
	// repost creates no note row of its own, so without this field a
	// repost changes nothing the composed feeds can see and the
	// traction hot weave is its only consumer. The rebuild reads
	// post_reposts grouped by post; a repost save marks the projection
	// dirty like any other pool input.
	Reposts int
}

// FeedPoolRepository is the optional capability exposed by the SQL store. It
// stays outside Store so small non-feed test stores need not persist derived UI
// state; the real post feed requires it for composed reads.
type FeedPoolRepository interface {
	List(context.Context) ([]FeedPoolRow, error)
	Rebuild(context.Context) error
}

// FeedPoolProvisioner is the freshness bridge between a just-landed
// write and the next background pass over the materialized table: rows
// projected for notes the table does not hold yet. The composition
// layer merges them so a post created seconds ago is feed-visible
// without any foreground rebuild.
type FeedPoolProvisioner interface {
	Provisional(ctx context.Context, noteIDs []string) ([]FeedPoolRow, error)
}

type FeedPoolStore interface {
	FeedPools() FeedPoolRepository
}

// FeedAsk is one typed request for the viewer's input. Resolving an ask removes
// its row; a composed cursor separately remembers served rows across pages.
type FeedAsk struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	ReferenceID   string `json:"referenceId"`
	AskedAt       int64  `json:"askedAt"`
	SubjectPubkey string `json:"subjectPubkey,omitempty"`
	LabelerPubkey string `json:"labelerPubkey,omitempty"`
	Namespace     string `json:"namespace,omitempty"`
	Value         string `json:"value,omitempty"`
	Reason        string `json:"reason,omitempty"`
	Tag           string `json:"tag,omitempty"`
	TagA          string `json:"tagA,omitempty"`
	TagB          string `json:"tagB,omitempty"`
}

type FeedAskRepository interface {
	ListUnresolved(context.Context) ([]FeedAsk, error)
	Offer(context.Context, FeedAsk) error
	Resolve(context.Context, string) error
}

type FeedAskStore interface {
	FeedAsks() FeedAskRepository
}
