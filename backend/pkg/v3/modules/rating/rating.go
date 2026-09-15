// Package rating implements content rating and person-trust (ticket 08):
// rating a post on two independent axes — agreement (signed, first-person)
// and quality (unsigned) — and deriving a person's per-tag trust from the
// quality of the content they've been rated on. Agreement is stored and
// shown but never aggregated into trust: ADR 0009 is explicit that
// agreement is never derived or propagated, not even one hop, not even
// locally — only quality does that (see ADR 0009's title). Trust is
// strictly per-tag; there is no single global reputation number.
//
// This ticket is local-only: rating a post updates only the rater's own
// view of the author's trust, sourced from the rater's own ratings plus an
// optional direct override. Gossiping trust between peers (the peerMatrix
// half of wot.WoTEngine) is ticket 09's job, not this one's.
package rating

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Rating{})
}

// Kind values are plain (unencrypted) regular event kinds — public social
// signals, not gift-wrapped messages — picked outside both NIP-01's
// regular-content ranges any other module here uses and the
// parameterized-replaceable 30000+ range (a rating or dispute is its own
// permanent historical fact, never something a relay should treat as
// replacing a prior one).
const (
	KindRating  = 8801
	KindDispute = 8802
)

// disputePenaltyFactor is applied to a disputer's current trust in a tag
// when one of their disputes is resolved invalid — a deliberately simple,
// documented choice (ticket 08 doesn't prescribe an exact curve): halving
// is a real, visible cost ("the disputer's own trust... decreases") without
// a single wrong call being able to zero someone out.
const disputePenaltyFactor = 0.5

// wireRating is the rating event's content.
type wireRating struct {
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
}

// state bundles everything Provision derives from module.Context, swapped
// in atomically so a concurrent reader (a Handle call, or a live
// Subscription dispatch) never observes a torn mix of old and new
// dependencies — see Provision's own doc comment for why this exists.
type state struct {
	identity identity.Signer
	publish  messaging.Publisher
	notes    repository.NoteRepository
	ratings  repository.RatingRepository
	disputes repository.DisputeRepository
	wotStore repository.WoTRepository
	self     string
	engine   *wot.WoTEngine
}

// Rating is the module. All configuration lives in state, replaced
// wholesale by Provision and read through snapshot — never accessed as
// individual struct fields, so a Restart mid-request can't be observed as
// a partially-updated module.
type Rating struct {
	mu sync.RWMutex
	st state

	// mutateMu serializes every operation that reads current trust and
	// writes a new value derived from it (rate's per-tag recompute,
	// setTrust, resolveDispute's penalty). Without it, two concurrent
	// calls touching the same (tag, target) could each read the
	// pre-update value and the later write would silently clobber the
	// earlier one — a lost update. Trust mutation is not a hot path, so
	// coarse serialization costs nothing that matters here.
	mutateMu sync.Mutex
}

func (*Rating) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "rating",
		New: func() module.Module { return &Rating{} },
	}
}

var (
	_ module.Provisioner = (*Rating)(nil)
	_ module.Validator   = (*Rating)(nil)
	_ module.Handler     = (*Rating)(nil)
	_ module.Subscriber  = (*Rating)(nil)
)

// Provision assembles a fresh state before installing it, so a concurrent
// reader (via snapshot) sees either the complete old configuration or the
// complete new one, never a partial mix — Restart calls this again on an
// identity change, and Engine.Handle is not serialized against Restart, so
// this module cannot assume Provision only ever runs once undisturbed.
//
// The engine is rebuilt and rehydrated from wotStore every time, including
// on a Restart, rather than preserved: every write path in this module
// also persists through wotStore, so a fresh load is always safe and
// correct, not just simpler.
func (r *Rating) Provision(ctx module.Context) error {
	var st state
	st.publish = ctx.Publish
	if ctx.Store != nil {
		st.notes = ctx.Store.Notes()
		st.ratings = ctx.Store.Ratings()
		st.disputes = ctx.Store.Disputes()
		st.wotStore = ctx.Store.WoT()
	}
	st.identity = ctx.Identity
	if ctx.Identity != nil {
		st.self = ctx.Identity.Pubkey()
	}

	st.engine = wot.NewWoTEngine(wot.DefaultConfig())
	if st.wotStore != nil {
		selfVector, err := st.wotStore.LoadSelfVector(ctx)
		if err != nil {
			return fmt.Errorf("rating: load self vector: %w", err)
		}
		for tag, targets := range selfVector {
			for target, score := range targets {
				st.engine.SetSelf(tag, target, score)
			}
		}
		st.engine.RecalculateScores()
	}

	r.mu.Lock()
	r.st = st
	r.mu.Unlock()
	return nil
}

func (r *Rating) snapshot() state {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.st
}

// Validate rejects a configuration that could never actually rate a post
// or derive trust, before any module's background work begins.
func (r *Rating) Validate() error {
	st := r.snapshot()
	if st.self == "" {
		return fmt.Errorf("rating: no identity configured")
	}
	if st.notes == nil {
		return fmt.Errorf("rating: no store configured")
	}
	if st.publish == nil {
		return fmt.Errorf("rating: no publisher configured")
	}
	return nil
}

// applyTrustLocked writes score to both the live engine and its persisted
// backing store, without rematerializing the score cache — callers
// updating several targets in one logical operation (handleRate's
// per-tag loop) call RecalculateScores themselves, once, after the last
// write, instead of paying its full O(self-vector-size) cost per tag.
// Callers must hold mutateMu.
func (r *Rating) applyTrustLocked(ctx context.Context, st state, tag, target string, score float64) error {
	st.engine.SetSelf(tag, target, score)
	return st.wotStore.SaveSelfRating(ctx, tag, target, score)
}

// applyTrust is applyTrustLocked for a single-target update, acquiring
// mutateMu itself and recalculating immediately — the shape setTrust and
// the dispute penalty both want.
func (r *Rating) applyTrust(ctx context.Context, st state, tag, target string, score float64) error {
	r.mutateMu.Lock()
	defer r.mutateMu.Unlock()
	if err := r.applyTrustLocked(ctx, st, tag, target, score); err != nil {
		return err
	}
	st.engine.RecalculateScores()
	return nil
}

// RateRequest rates a post on both axes at once. Quality must be in
// [0,1] and Agreement in [-1,1] — the ranges wot.WoTEngine's selfVector
// and the domain model both assume.
type RateRequest struct {
	PostID    string  `json:"postId"`
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
}

// RateResponse echoes the persisted rating and the author's newly
// recomputed trust under every tag the post carries.
type RateResponse struct {
	Rating repository.Rating `json:"rating"`
	// UpdatedTrust maps each of the post's tags to the author's new
	// per-tag trust (the average of every quality rating this rater has
	// given that author under that tag, including this one).
	UpdatedTrust map[string]float64 `json:"updatedTrust"`
	// Published is false when the rating was saved locally but the
	// network send failed — the rating still exists and already updated
	// trust either way (see the post module's own CreateResponse for why
	// this is a successful-but-unpublished result, not an error: module.Op
	// never delivers a response payload alongside an error).
	Published bool `json:"published"`
}

// SetTrustRequest directly overrides trust in person under tag — the
// cold-start escape hatch for a person with no rated content yet. Score
// must be in [0,1].
type SetTrustRequest struct {
	Tag    string  `json:"tag"`
	Person string  `json:"person"`
	Score  float64 `json:"score"`
}

// SetTrustResponse echoes the score now in effect.
type SetTrustResponse struct {
	Score float64 `json:"score"`
}

// TrustRequest asks this node's current trust in person under tag.
type TrustRequest struct {
	Tag    string `json:"tag"`
	Person string `json:"person"`
}

// TrustResponse carries the looked-up trust. Found is false when person
// has never been rated or overridden under tag.
type TrustResponse struct {
	Score float64 `json:"score"`
	Found bool    `json:"found"`
}

// DisputeRequest claims tag is irrelevant to a specific post (tag-repair).
// Tag must actually be one of the post's tags.
type DisputeRequest struct {
	PostID string `json:"postId"`
	Tag    string `json:"tag"`
}

// DisputeResponse echoes the persisted, pending dispute.
type DisputeResponse struct {
	Dispute   repository.TagDispute `json:"dispute"`
	Published bool                  `json:"published"`
}

// ResolveDisputeRequest judges a specific pending dispute. A trusted
// member of the tag (from the resolver's own point of view — trust has no
// global authority) resolving one invalid is what applies the cost.
type ResolveDisputeRequest struct {
	PostID         string `json:"postId"`
	Tag            string `json:"tag"`
	DisputerPubkey string `json:"disputerPubkey"`
	Valid          bool   `json:"valid"`
}

// ResolveDisputeResponse echoes the resolved dispute.
type ResolveDisputeResponse struct {
	Dispute repository.TagDispute `json:"dispute"`
}

func (r *Rating) Operations() []module.Operation {
	return []module.Operation{
		module.Op("rate", r.handleRate),
		module.Op("setTrust", r.handleSetTrust),
		module.Op("trust", r.handleTrust),
		module.Op("dispute", r.handleDispute),
		module.Op("resolveDispute", r.handleResolveDispute),
	}
}

// handleRate signs and publishes a plain rating event tagged with the
// rated post (e), its author (p), and every tag the post carries — so any
// standard client sees exactly which tags this rating applies to without
// re-fetching the post — then persists it and recomputes the author's
// trust under each of those tags from every rating this rater has ever
// given that author under it (ADR 0008: a multi-tag post credits its
// author in every tag it carries, no mechanical splitting).
func (r *Rating) handleRate(ctx context.Context, req RateRequest) (RateResponse, error) {
	if req.Quality < 0 || req.Quality > 1 {
		return RateResponse{}, fmt.Errorf("rating: quality must be in [0,1], got %v", req.Quality)
	}
	if req.Agreement < -1 || req.Agreement > 1 {
		return RateResponse{}, fmt.Errorf("rating: agreement must be in [-1,1], got %v", req.Agreement)
	}

	st := r.snapshot()
	post, err := st.notes.Get(ctx, req.PostID)
	if err != nil {
		return RateResponse{}, fmt.Errorf("rating: look up post %q: %w", req.PostID, err)
	}

	payload, err := json.Marshal(wireRating{Agreement: req.Agreement, Quality: req.Quality})
	if err != nil {
		return RateResponse{}, fmt.Errorf("rating: marshal: %w", err)
	}
	evt := nostr.Event{
		PubKey:    st.self,
		Kind:      KindRating,
		Content:   string(payload),
		CreatedAt: nostr.Now(),
	}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", post.ID}, nostr.Tag{"p", post.Author.Node.Pubkey})
	for _, tag := range post.Tags {
		evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
	}
	if err := st.identity.Sign(&evt); err != nil {
		return RateResponse{}, fmt.Errorf("rating: sign: %w", err)
	}

	rt := repository.Rating{
		PostID:       post.ID,
		RaterPubkey:  st.self,
		AuthorPubkey: post.Author.Node.Pubkey,
		Agreement:    req.Agreement,
		Quality:      req.Quality,
		CreatedAt:    time.Now().Unix(),
	}

	updated, err := func() (map[string]float64, error) {
		r.mutateMu.Lock()
		defer r.mutateMu.Unlock()

		if err := st.ratings.Save(ctx, rt); err != nil {
			return nil, fmt.Errorf("rating: save: %w", err)
		}

		updated := make(map[string]float64, len(post.Tags))
		for _, tag := range post.Tags {
			avg, _, err := st.ratings.AverageQualityForAuthorTag(ctx, st.self, post.Author.Node.Pubkey, tag)
			if err != nil {
				return nil, fmt.Errorf("rating: recompute trust for tag %q: %w", tag, err)
			}
			if err := r.applyTrustLocked(ctx, st, tag, post.Author.Node.Pubkey, avg); err != nil {
				return nil, fmt.Errorf("rating: apply trust for tag %q: %w", tag, err)
			}
			updated[tag] = avg
		}
		// One recalculation for the whole rating, not one per tag: each
		// call is O(self-vector-size), and a multi-tag post would
		// otherwise pay that cost once per tag for no additional benefit.
		st.engine.RecalculateScores()
		return updated, nil
	}()
	if err != nil {
		return RateResponse{}, err
	}

	if err := st.publish.Publish(ctx, evt); err != nil {
		return RateResponse{Rating: rt, UpdatedTrust: updated, Published: false}, nil
	}
	return RateResponse{Rating: rt, UpdatedTrust: updated, Published: true}, nil
}

func (r *Rating) handleSetTrust(ctx context.Context, req SetTrustRequest) (SetTrustResponse, error) {
	if req.Score < 0 || req.Score > 1 {
		return SetTrustResponse{}, fmt.Errorf("rating: score must be in [0,1], got %v", req.Score)
	}
	st := r.snapshot()
	if err := r.applyTrust(ctx, st, req.Tag, req.Person, req.Score); err != nil {
		return SetTrustResponse{}, fmt.Errorf("rating: set trust: %w", err)
	}
	return SetTrustResponse{Score: req.Score}, nil
}

func (r *Rating) handleTrust(_ context.Context, req TrustRequest) (TrustResponse, error) {
	st := r.snapshot()
	score, found := st.engine.GetScore(req.Tag, req.Person)
	return TrustResponse{Score: score, Found: found}, nil
}

// handleDispute publishes a signed tag-repair claim, after checking Tag
// was actually one of the post's tags — disputing a tag/post combination
// that never existed together can never be a legitimate tag-repair, and
// would otherwise let a resolver cost someone trust over a claim that
// made no sense to begin with. Publishing itself carries no local trust
// gate beyond that: whether to honor a dispute is entirely the concern of
// whoever later resolves it (handleResolveDispute), each from their own
// point of view — matching the gatekeeping-on-read-not-on-write pattern
// wot.WoTEngine's own peer-matrix ingestion already uses.
func (r *Rating) handleDispute(ctx context.Context, req DisputeRequest) (DisputeResponse, error) {
	st := r.snapshot()
	post, err := st.notes.Get(ctx, req.PostID)
	if err != nil {
		return DisputeResponse{}, fmt.Errorf("rating: look up post %q: %w", req.PostID, err)
	}
	if !containsTag(post.Tags, req.Tag) {
		return DisputeResponse{}, fmt.Errorf("rating: post %q does not carry tag %q", req.PostID, req.Tag)
	}

	evt := nostr.Event{
		PubKey:    st.self,
		Kind:      KindDispute,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"e", req.PostID}, {"t", req.Tag}},
	}
	if err := st.identity.Sign(&evt); err != nil {
		return DisputeResponse{}, fmt.Errorf("rating: sign: %w", err)
	}

	d := repository.TagDispute{
		PostID:         req.PostID,
		Tag:            req.Tag,
		DisputerPubkey: st.self,
		CreatedAt:      time.Now().Unix(),
	}
	if err := st.disputes.Save(ctx, d); err != nil {
		return DisputeResponse{}, fmt.Errorf("rating: save dispute: %w", err)
	}
	stored, err := st.disputes.Get(ctx, req.PostID, req.Tag, st.self)
	if err != nil {
		return DisputeResponse{}, fmt.Errorf("rating: reload dispute: %w", err)
	}

	if err := st.publish.Publish(ctx, evt); err != nil {
		return DisputeResponse{Dispute: stored, Published: false}, nil
	}
	return DisputeResponse{Dispute: stored, Published: true}, nil
}

// handleResolveDispute judges a pending dispute. A resolution of invalid
// halves the disputer's current trust in the disputed tag
// (disputePenaltyFactor) — "wrongly disputing one costs the disputer trust
// in that tag" (ADR 0008). Resolve itself rejects a dispute that isn't
// currently pending (repository.ErrAlreadyResolved), so resolving twice
// can never compound the penalty or flip an already-applied verdict
// without reversing it.
func (r *Rating) handleResolveDispute(ctx context.Context, req ResolveDisputeRequest) (ResolveDisputeResponse, error) {
	st := r.snapshot()
	if _, err := st.disputes.Get(ctx, req.PostID, req.Tag, req.DisputerPubkey); err != nil {
		return ResolveDisputeResponse{}, fmt.Errorf("rating: look up dispute: %w", err)
	}
	if err := st.disputes.Resolve(ctx, req.PostID, req.Tag, req.DisputerPubkey, req.Valid); err != nil {
		return ResolveDisputeResponse{}, fmt.Errorf("rating: resolve dispute: %w", err)
	}

	if !req.Valid {
		current, _ := st.engine.GetScore(req.Tag, req.DisputerPubkey)
		if err := r.applyTrust(ctx, st, req.Tag, req.DisputerPubkey, current*disputePenaltyFactor); err != nil {
			return ResolveDisputeResponse{}, fmt.Errorf("rating: apply dispute penalty: %w", err)
		}
	}

	resolved, err := st.disputes.Get(ctx, req.PostID, req.Tag, req.DisputerPubkey)
	if err != nil {
		return ResolveDisputeResponse{}, fmt.Errorf("rating: reload dispute: %w", err)
	}
	return ResolveDisputeResponse{Dispute: resolved}, nil
}

func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// Subscriptions ingests other parties' ratings and disputes for local
// visibility only (e.g. so a local arbiter reviewing a dispute can see who
// rated what) — it never feeds this node's own trust engine. The engine's
// self vector is this node's own direct opinion (ADR 0008/0009); accepting
// someone else's stated rating into it would silently substitute their
// opinion for ours. Feeding trusted peers' signals into this node's own
// propagation is ticket 09's job, not this one's.
//
// Known, deliberately deferred limitation, the same one the post module's
// own broad kind:1 ingestion carries: no trust/volume gate exists yet on
// what gets stored here, since nothing exists yet to gate on before
// ticket 09 lands.
func (r *Rating) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "ratings",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRating}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				return ingestRating(ctx, evt)
			},
		},
		{
			Name: "disputes",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindDispute}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				return ingestDispute(ctx, evt)
			},
		},
	}
}

func ingestRating(ctx module.Context, evt *nostr.Event) error {
	postTag, authorTag := evt.Tags.Find("e"), evt.Tags.Find("p")
	if len(postTag) < 2 || len(authorTag) < 2 {
		return nil // malformed, nothing to record
	}
	var w wireRating
	if err := json.Unmarshal([]byte(evt.Content), &w); err != nil {
		ctx.Log.Error("malformed rating event", "error", err)
		return nil
	}
	return ctx.Store.Ratings().Save(ctx, repository.Rating{
		PostID:       postTag[1],
		RaterPubkey:  evt.PubKey,
		AuthorPubkey: authorTag[1],
		Agreement:    w.Agreement,
		Quality:      w.Quality,
		CreatedAt:    int64(evt.CreatedAt),
	})
}

func ingestDispute(ctx module.Context, evt *nostr.Event) error {
	postTag, tagTag := evt.Tags.Find("e"), evt.Tags.Find("t")
	if len(postTag) < 2 || len(tagTag) < 2 {
		return nil // malformed, nothing to record
	}
	return ctx.Store.Disputes().Save(ctx, repository.TagDispute{
		PostID:         postTag[1],
		Tag:            tagTag[1],
		DisputerPubkey: evt.PubKey,
		CreatedAt:      int64(evt.CreatedAt),
	})
}
