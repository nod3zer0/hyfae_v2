package retention

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Retention{})
}

// Retention is the RetroShare-style cache-budget policy
// (implicit-endorsement spec Q14-Q19): count-based, per scope, oldest
// first, with hard protections and an orphan sweep. It owns no
// subscriptions — eviction runs opportunistically (the retention.run op,
// called at startup after the pump settles and on scope changes).
//
// Budgets:
//   - per followed author: newest N of their notes
//   - per subscribed tag: newest N tagged posts of that tag
//
// Protections (Q15, never evicted):
//   - self's own notes (author == self)
//   - any post self rated (compass or derived) — the rating row is the
//     audit trail; evicting its target would orphan it (FK cascade
//     would silently delete the rating)
//
// Orphans (Q15): ratings cascade via FK when a post is deleted; other
// attachment rows (mentions, labels) cascade the same way. The sweep
// after eviction is thus structural — SQLite's ON DELETE CASCADE —
// not a hand-rolled pass.
//
// A third pass (relays-as-trackers ticket 15) covers what the two budgets
// above never touch at all: notes whose author isn't followed and that
// carry no subscribed tag. That slice had no eviction path whatsoever —
// interest-based caching, not a count budget: keep a note if its author
// still has at least a neutral-to-positive WoT opinion, or if a followed
// author replied to it; let it fade otherwise. No check against any other
// peer's holdings — redundancy for popular content is emergent (many
// people independently caching what interests them), never engineered by
// this module (see ticket 16).
//
// Storage (Q19): settings keys retention.defaults (JSON
// {perFriend, perTag}) and retention.overrides (JSON map
// "friend:<pubkey>"|"tag:<tag>" -> count). Those wire key spellings
// are spec-locked (Q19 names them literally) even though the budgeted
// set is follows, not friends — the glossary's Follow/Friend split
// came later than the spec's wording; the JSON keys keep the spec
// contract, the Go names and comments use follow language. The run op
// accepts the caller's subscribed tag list (pinned tags live
// frontend-side in SharedPreferences; the backend has no subscription
// registry), so the per-tag budget is computed per caller-provided
// scope.
//
// Subscribed tags are passed per run rather than stored because the
// pin list is the frontend's personal-view preference (its own doc
// comment says so); making the backend store a copy would create two
// sources of truth for one list.
const (
	settingsDefaults = "retention.defaults"
	settingsOverrides = "retention.overrides"
	defaultPerFriend  = 100
	defaultPerTag     = 200
	postKind          = 1
	commentKind       = 1111

	// OrphanRelevanceFloor is the minimum WoT opinion probability for an
	// orphan note's author to count as "still relevant" (relays-as-trackers
	// ticket 15). Orphans are notes the per-follow and per-tag budgets
	// above never consider at all — not written by a followed author, not
	// carrying a subscribed tag — which is the slice of the notes table
	// that had no eviction path whatsoever before this pass: a design
	// review found interest-based caching deliberately has no redundancy
	// check against other peers' holdings, so the only question an orphan
	// needs to answer is "does ANYONE this node has an opinion of still
	// connect to this," never "is anyone else also holding a copy."
	//
	// 0.5 is the WoT engine's own base rate (wot.BaseRate) — "no evidence"
	// and "balanced evidence" both project to exactly this value, so
	// anything at or above it is "at least as much reason to trust as
	// distrust," the same bar ServingTrustLine's neighbor
	// ServingDistrustLine draws from the other side (network/budgets.go).
	// Reusing the engine's own base rate here (rather than a tighter
	// threshold like ServingTrustLine's 0.6) is deliberate: eviction only
	// needs "not actively distrusted," not "positively vetted" — the
	// stricter bar belongs to decisions about serving a stranger bytes,
	// not to deciding whether this node still bothers remembering someone
	// it has at least a neutral-to-positive opinion of.
	OrphanRelevanceFloor = 0.5

	// OrphanMinimumAge is how long an orphan note is held before it's
	// eligible for the relevance check at all — a note fetched moments ago
	// hasn't had a chance to accrue a reply or a trust opinion yet, and
	// evicting it instantly would make "incidentally cached" indistinguishable
	// from "never cached." A week mirrors ReferralFreshnessFloor's own "a
	// week is the unit of normal network patience" calibration elsewhere in
	// this codebase (network/budgets.go).
	OrphanMinimumAge = 7 * 24 * time.Hour
)

// RetentionConfig is the JSON shape of the retention.defaults key.
type RetentionConfig struct {
	PerFriend int `json:"perFriend"`
	PerTag    int `json:"perTag"`
}

func (c RetentionConfig) withDefaults() RetentionConfig {
	out := c
	if out.PerFriend <= 0 {
		out.PerFriend = defaultPerFriend
	}
	if out.PerTag <= 0 {
		out.PerTag = defaultPerTag
	}
	return out
}

// Retention is the module. Provisioned state is kept on the struct
// directly (single-writer ops; no Restart-race surface like rating's
// snapshot pattern needs — this module's ops are host-triggered, not
// concurrent subscription dispatch).
type Retention struct {
	notes    repository.NoteRepository
	follows  repository.FollowRepository
	ratings  repository.RatingRepository
	reposts  repository.RepostRepository
	wiki     repository.WikiRepository
	settings repository.SettingsRepository
	// wotStore backs the orphan relevance pass (ticket 15): rehydrated
	// per run, the module's cold-path rule elsewhere in this codebase
	// (community.go, moderation.go) — nil in the storeless test shape,
	// where orphans fall back to "no opinion found" and are evicted once
	// past OrphanMinimumAge, same as a stranger with no WoT history today.
	wotStore repository.WoTRepository
	self     string
}

func (*Retention) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "retention", New: func() module.Module { return &Retention{} }}
}

var _ module.Provisioner = (*Retention)(nil)
var _ module.Handler = (*Retention)(nil)

func (r *Retention) Provision(ctx module.Context) error {
	r.notes, r.follows, r.ratings, r.reposts, r.wiki, r.settings, r.wotStore = nil, nil, nil, nil, nil, nil, nil
	r.self = ""
	if ctx.Store != nil {
		r.notes = ctx.Store.Notes()
		r.follows = ctx.Store.Follows()
		r.ratings = ctx.Store.Ratings()
		r.reposts = ctx.Store.Reposts()
		r.wiki = ctx.Store.Wiki()
		r.settings = ctx.Store.Settings()
		r.wotStore = ctx.Store.WoT()
	}
	if ctx.Identity != nil {
		r.self = ctx.Identity.Pubkey()
	}
	return nil
}

func (r *Retention) Operations() []module.Operation {
	return []module.Operation{
		module.Op("get", r.handleGet),
		module.Op("set", r.handleSet),
		module.Op("run", r.handleRun),
	}
}

// GetResponse is the current retention configuration plus a size
// readout for the settings screen.
type GetResponse struct {
	Config      RetentionConfig `json:"config"`
	StoredPosts int             `json:"storedPosts"`
}

// handleGet reads the current defaults and the stored-note count.
func (r *Retention) handleGet(ctx context.Context, req struct{}) (GetResponse, error) {
	cfg := r.config(ctx)
	notes, err := r.notes.List(ctx)
	if err != nil {
		return GetResponse{}, fmt.Errorf("retention: count notes: %w", err)
	}
	return GetResponse{Config: cfg, StoredPosts: len(notes)}, nil
}

// SetRequest sets the defaults (and optionally one override).
type SetRequest struct {
	Config *RetentionConfig `json:"config"`
	// Scope, when set, writes a single per-scope override instead of
	// the defaults: "friend:<pubkey>" (the spec-locked wire spelling of
	// a followed-author scope, per Q19) or "tag:<tag>" (UI-deferred).
	Scope string `json:"scope"`
	// Count is the override's budget, ignored without scope. Zero is a
	// real budget — "cache nothing from this scope" (the spec's
	// less-from-someone tuning at its limit). A negative count removes
	// the scope's override, restoring the default.
	Count int `json:"count"`
}

// handleSet writes defaults and/or one per-scope override.
func (r *Retention) handleSet(ctx context.Context, req SetRequest) (struct{}, error) {
	if req.Config != nil {
		cfg := req.Config.withDefaults()
		raw, err := json.Marshal(cfg)
		if err != nil {
			return struct{}{}, fmt.Errorf("retention: marshal config: %w", err)
		}
		if err := r.settings.Save(ctx, settingsDefaults, string(raw)); err != nil {
			return struct{}{}, fmt.Errorf("retention: save config: %w", err)
		}
	}
	if req.Scope != "" {
		overrides := r.loadOverrides(ctx)
		if req.Count < 0 {
			delete(overrides, req.Scope)
		} else {
			overrides[req.Scope] = req.Count
		}
		raw, err := json.Marshal(overrides)
		if err != nil {
			return struct{}{}, fmt.Errorf("retention: marshal overrides: %w", err)
		}
		if err := r.settings.Save(ctx, settingsOverrides, string(raw)); err != nil {
			return struct{}{}, fmt.Errorf("retention: save overrides: %w", err)
		}
	}
	return struct{}{}, nil
}

// RunRequest triggers one eviction pass. SubscribedTags is the caller's
// pinned/subscribed tag set.
type RunRequest struct {
	SubscribedTags []string `json:"subscribedTags"`
}

// RunResponse reports what one pass did.
type RunResponse struct {
	// Evicted is the number of notes removed by budget trimming.
	Evicted int64 `json:"evicted"`
}

// handleRun runs one eviction pass: per-followed-author and per-tag
// budgets, newest kept, oldest evicted first, protections honored.
// Attachment rows referencing an evicted post (ratings, mentions,
// labels) are removed by the schema's ON DELETE CASCADE — the orphan
// sweep is structural.
func (r *Retention) handleRun(ctx context.Context, req RunRequest) (RunResponse, error) {
	if r.notes == nil {
		return RunResponse{}, fmt.Errorf("retention: no store configured")
	}
	cfg := r.config(ctx)

	follows, err := r.follows.List(ctx, r.self)
	if err != nil {
		return RunResponse{}, fmt.Errorf("retention: list follows: %w", err)
	}

	var evicted int64

	// Per-followed-author budget: each followed author's notes, newest N
	// — posts and comments both, per Q15's "others' posts, others'
	// comments" evictable list (comments-only growth would otherwise be
	// unbounded: the orphan sweep only deletes comments whose root is
	// gone, never live-threaded ones). Budgeting them together, rather
	// than a separate comment budget, matches how one author's output
	// reads: a budget of N keeps the N newest things they said, whatever
	// kind. Self's own notes are excluded here (own notes never evict)
	// and hit their own budget only as raters of others' threads.
	for _, f := range follows {
		// "friend:" prefix is the spec-locked wire spelling (Q19); the
		// set is follows.
		budget := r.budget(ctx, "friend:"+f, cfg.PerFriend)
		notes, err := r.notes.ListByAuthor(ctx, f)
		if err != nil {
			continue // one author's read failing must not fail the pass
		}
		evicted += r.evict(ctx, notes, budget)
	}

	// Per-tag budget: each subscribed tag's posts, newest N.
	for _, tag := range req.SubscribedTags {
		budget := r.budget(ctx, "tag:"+tag, cfg.PerTag)
		notes, err := r.notes.ListByTag(ctx, tag, postKind)
		if err != nil {
			continue
		}
		evicted += r.evict(ctx, notes, budget)
	}

	evicted += r.sweepOrphanedComments(ctx)
	evicted += r.sweepIrrelevantOrphans(ctx, follows, req.SubscribedTags)

	return RunResponse{Evicted: evicted}, nil
}

// sweepIrrelevantOrphans is ticket 15's addition: notes the two budget
// loops above never even look at, because their author isn't followed and
// they carry no subscribed tag. Before this pass that slice of the notes
// table had no eviction path at all — every other row in this module is
// either budgeted (followed authors, subscribed tags) or orphan-comment
// swept (dangling comment roots); this closes the remaining gap, the
// "other people's posts and replies you've only incidentally cached"
// tier from the design session: keep what still connects to someone this
// node has an opinion of, let the rest fade (no redundancy check against
// other peers' holdings — that is explicitly not this module's job, see
// ticket 16).
func (r *Retention) sweepIrrelevantOrphans(ctx context.Context, follows, subscribedTags []string) int64 {
	followed := make(map[string]bool, len(follows))
	for _, f := range follows {
		followed[f] = true
	}
	tagged := make(map[string]bool, len(subscribedTags))
	for _, t := range subscribedTags {
		tagged[t] = true
	}

	var engine *wot.WoTEngine
	if r.wotStore != nil {
		var err error
		engine, err = wot.Rehydrate(ctx, r.wotStore)
		if err != nil {
			return 0 // best-effort, like the budget loops' own per-author failures
		}
	}

	all, err := r.notes.List(ctx)
	if err != nil {
		return 0
	}

	cutoff := time.Now().Add(-OrphanMinimumAge)
	var removed int64
	for _, n := range all {
		author := n.Author.Node.Pubkey
		if followed[author] {
			continue // the per-author budget loop already owns this note
		}
		if hasAny(n.Tags, tagged) {
			continue // the per-tag budget loop already owns this note
		}
		if n.Timestamp.After(cutoff) {
			continue // too young to judge — hasn't had a chance to connect yet
		}
		if r.protected(ctx, n) {
			continue // self-authored/rated/reposted/commented-on, as above
		}
		if r.orphanIsRelevant(ctx, n, engine, followed) {
			continue
		}
		if err := r.notes.Delete(ctx, n.ID); err == nil {
			removed++
		}
	}
	return removed
}

// orphanIsRelevant is true when the note's author has at least a
// neutral-to-positive WoT opinion (OrphanRelevanceFloor), or a reply to it
// comes from a followed author — a thread a followed person is part of
// stays even if the specific commenter being judged is a stranger.
func (r *Retention) orphanIsRelevant(ctx context.Context, n network.Note, engine *wot.WoTEngine, followed map[string]bool) bool {
	if engine != nil {
		if p, _, found := engine.GetOpinion("", n.Author.Node.Pubkey); found && p >= OrphanRelevanceFloor {
			return true
		}
	}
	replies, err := r.notes.ListByRoot(ctx, n.ID)
	if err != nil {
		return false
	}
	for _, c := range replies {
		if followed[c.Author.Node.Pubkey] {
			return true
		}
	}
	return false
}

// hasAny reports whether any of tags is a key in set.
func hasAny(tags []string, set map[string]bool) bool {
	for _, t := range tags {
		if set[t] {
			return true
		}
	}
	return false
}

// evict deletes the oldest, unprotected notes beyond budget from notes
// (newest-first from the repository). Protected notes stay regardless
// but count toward the kept set — otherwise a protected-heavy scope
// would evict everything else chasing the budget.
func (r *Retention) evict(ctx context.Context, notes []network.Note, budget int) int64 {
	kept := len(notes)
	var removed int64
	for i := len(notes) - 1; i >= 0 && kept > budget; i-- {
		n := notes[i]
		if r.protected(ctx, n) {
			continue
		}
		if err := r.notes.Delete(ctx, n.ID); err == nil {
			removed++
			kept--
		}
	}
	return removed
}

// protected is Q15's never-evict set: self's own notes (posts and
// comments both), and posts self has engaged with — rated (compass or
// derived; the rating row is the audit trail and the schema's FK
// cascade would delete it with the post, silently losing the signal
// that produced trust), reposted (the post module materializes a
// repost row pointing at the target), or commented on (the comment is
// itself a note this node must keep serving; deleting its root would
// orphan the thread).
func (r *Retention) protected(ctx context.Context, n network.Note) bool {
	if r.self != "" && n.Author.Node.Pubkey == r.self {
		return true // own notes: never evicted
	}
	if _, err := r.ratings.Get(ctx, n.ID, r.self); err == nil {
		return true // self's rating (either source) protects it
	}
	if _, err := r.reposts.Get(ctx, n.ID, r.self); err == nil {
		return true // self's repost protects its target
	}
	// A comment of self's on n (comment notes carry root_id = n)
	// protects n: sweepOrphanedComments would otherwise delete it right
	// after n goes.
	comments, err := r.notes.ListByRoot(ctx, n.ID)
	if err == nil {
		for _, c := range comments {
			if c.Author.Node.Pubkey == r.self {
				return true
			}
		}
	}
	return false
}

// sweepOrphanedComments is the orphan half of Q15: delete comment
// notes (kind 1111) whose root no longer exists as a note or a wiki
// revision. Ratings, mentions, disputes, and note tags cascade via FK
// when a post is deleted; post_labels and post_wiki_context are
// deliberately FK-less (their schema comments call orphaned rows
// harmless — they only surface joined against a post this node holds)
// so they are left alone. Comment roots are the one linkage without
// either protection, hence this pass.
func (r *Retention) sweepOrphanedComments(ctx context.Context) int64 {
	comments, err := r.notes.ListByKind(ctx, commentKind)
	if err != nil {
		return 0
	}
	var removed int64
	for _, c := range comments {
		if c.ReplyTo == nil || c.ReplyTo.Root == "" {
			continue
		}
		if _, err := r.notes.Get(ctx, c.ReplyTo.Root); err == nil {
			continue
		}
		if r.wiki != nil {
			if _, err := r.wiki.GetRevision(ctx, c.ReplyTo.Root); err == nil {
				continue // comment roots on a wiki article: keep
			}
		}
		if err := r.notes.Delete(ctx, c.ID); err == nil {
			removed++
		}
	}
	return removed
}

// config reads the persisted defaults (falling back to package
// defaults on absence or malformed JSON).
func (r *Retention) config(ctx context.Context) RetentionConfig {
	var cfg RetentionConfig
	if raw, err := r.settings.Get(ctx, settingsDefaults); err == nil {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	return cfg.withDefaults()
}

// loadOverrides reads the per-scope override map, never nil.
func (r *Retention) loadOverrides(ctx context.Context) map[string]int {
	overrides := map[string]int{}
	if raw, err := r.settings.Get(ctx, settingsOverrides); err == nil {
		_ = json.Unmarshal([]byte(raw), &overrides)
	}
	return overrides
}

// budget resolves a scope's budget: override when present (zero is a
// real budget — cache nothing), else the default for that scope kind.
func (r *Retention) budget(ctx context.Context, scope string, dflt int) int {
	if n, ok := r.loadOverrides(ctx)[scope]; ok {
		return n
	}
	return dflt
}
