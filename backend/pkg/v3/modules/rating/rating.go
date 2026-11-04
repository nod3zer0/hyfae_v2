// Package rating implements content rating and person-trust (ticket 08)
// and its propagation between friends (ticket 09).
//
// Rating a post on two independent axes — agreement (signed, first-person)
// and quality (unsigned) — derives a person's per-tag trust from the
// quality of the content they've been rated on. Agreement is stored and
// shown but never aggregated into trust: ADR 0009 is explicit that
// agreement is never derived or propagated, not even one hop, not even
// locally — only quality does that. Trust is strictly per-tag; there is no
// single global reputation number.
//
// Propagation (ticket 09) extends this node's own quality view with its
// direct friends' own directly-broadcast opinions, damped and normalized
// (see wot.Config's doc comment) so it stays bounded regardless of how
// many friends contribute — never relayed through a chain of people, and
// never looping back on the sender. This is wot.WoTEngine's existing
// peerMatrix half, left unused by ticket 08 and activated here: a friend's
// broadcast of their own self vector is ingested via IngestBulk exactly
// the way it was always designed to be fed. Agreement is never part of
// what's broadcast or ingested — only ever shown as each friend's own,
// individually-attributed, real stated value (handleFriendAgreements).
package rating

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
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

// KindTrustShare is the gift-wrapped rumor kind carrying this node's own
// self vector to one friend at a time — "own-opinion broadcast", the
// structurally loop-free wire mechanism ADR 0009 specifies (already how
// the pre-v3 friendship.ShareTrustData worked). Unlike KindRating/
// KindDispute this never appears on the wire unwrapped, so it only needs
// to be unique among this node's own sealed-message kinds (see the post
// module's own Kind for the same reasoning).
const KindTrustShare = 8803

// TrustShareDebounce is how long a burst of trust changes is coalesced
// into a single broadcast — ADR 0009: "trigger on change, debounced/
// coalesced rather than fired per individual rating." A new change
// arriving while one is already scheduled does not push the deadline
// back further, so a steady drip of ratings can't delay broadcasting
// indefinitely. A package-level variable rather than a const so tests can
// shorten it for fast, deterministic coverage of the debounce behavior
// itself; production code should leave it at its default.
//
// Each Rating.Run reads this exactly once, at startup, not on every
// debounce burst — set it before constructing the engine whose module
// this becomes (as every test here does via withShortDebounce), never
// concurrently with a running engine: nothing here synchronizes a change
// against an in-flight Run goroutine's own read.
var TrustShareDebounce = 2 * time.Second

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

// wireTrustShare is the trust-share rumor's content: this node's entire
// current self vector (tag -> targetID -> quality-derived trust score),
// matching wot.BulkUpdate's shape exactly so it can be handed straight to
// IngestBulk on receipt. Never carries agreement — it isn't part of the
// self vector to begin with (ADR 0009).
type wireTrustShare struct {
	Updates map[string]wot.BulkUpdate `json:"updates"`
}

// state bundles everything Provision derives from module.Context, swapped
// in atomically so a concurrent reader (a Handle call, or a live
// Subscription dispatch) never observes a torn mix of old and new
// dependencies — see Provision's own doc comment for why this exists.
type state struct {
	identity   identity.Signer
	publish    messaging.Publisher
	seal       messaging.Sealer
	notes      repository.NoteRepository
	ratings    repository.RatingRepository
	disputes   repository.DisputeRepository
	wotStore   repository.WoTRepository
	// emission is flood-control ticket 01's ingestion-side budget: an
	// unknown-trust sender flooding ratings/disputes now costs itself
	// headroom rather than costing every subscriber unbounded storage
	// and recompute, same shape as community/moderation's own wiring.
	emission *network.EmissionLimiter
	friendship repository.FriendshipRepository
	follows    repository.FollowRepository
	self       string
	engine     *wot.WoTEngine
	// quarantine is moderation's frozen-vouching predicate, resolved as a
	// sibling seam (see quarantine.go). Nil in an engine without moderation,
	// where the freeze is inert.
	quarantine quarantineChecker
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

	// trigger signals Run's debounce loop that a broadcast is needed.
	// Buffered(1) and only ever sent to non-blockingly: a pending signal
	// already covers any further changes until Run drains it, which is
	// exactly the coalescing trustShareDebounce documents. Created once in
	// HyfaeModule's New (module construction happens once per engine; Run
	// is likewise only ever started once), not per Provision, so it stays
	// valid across a Restart.
	trigger chan struct{}
}

func (*Rating) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "rating",
		New: func() module.Module { return &Rating{trigger: make(chan struct{}, 1)} },
	}
}

var (
	_ module.Provisioner = (*Rating)(nil)
	_ module.Validator   = (*Rating)(nil)
	_ module.Handler     = (*Rating)(nil)
	_ module.Subscriber  = (*Rating)(nil)
	_ module.Worker      = (*Rating)(nil)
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
	st.seal = ctx.Seal
	if ctx.Store != nil {
		st.notes = ctx.Store.Notes()
		st.ratings = ctx.Store.Ratings()
		st.disputes = ctx.Store.Disputes()
		st.wotStore = ctx.Store.WoT()
		st.friendship = ctx.Store.Friendship()
		st.follows = ctx.Store.Follows()
	}
	st.identity = ctx.Identity
	if ctx.Identity != nil {
		st.self = ctx.Identity.Pubkey()
	}

	st.quarantine = resolveQuarantine(ctx)
	st.emission = network.NewEmissionLimiter(func() time.Time { return Now() })

	st.engine = wot.NewWoTEngine(wot.DefaultConfig())
	st.engine.SetNow(func() time.Time { return Now() })
	if st.wotStore != nil {
		// Rehydrate in one call: the self vector is loaded and
		// materialised before the peer matrix is ingested (IngestBulk's
		// own gatekeeping reads the score cache, which must already
		// reflect the just-loaded direct trust for a previously-accepted
		// sender to be accepted again on reload) — the ordering and its
		// reasoning live in wot.Rehydrate, shared with the topic module's
		// per-read cold path rather than maintained twice.
		engine, err := wot.Rehydrate(ctx, st.wotStore)
		if err != nil {
			return fmt.Errorf("rating: rehydrate trust graph: %w", err)
		}
		// One clock across engine, store stamps, and recompute horizons
		// (ticket 08): the closure dispatches dynamically so a test
		// rebinding Now advances an engine Provision built earlier.
		engine.SetNow(func() time.Time { return Now() })
		st.engine = engine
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

// applyTrustLocked writes evidence to both the live engine and its
// persisted backing store, without rematerializing the score cache —
// callers updating several targets in one logical operation (handleRate's
// per-tag loop) call RecalculateScores themselves, once, after the last
// write, instead of paying its full O(self-vector-size) cost per tag.
// Callers must hold mutateMu.
func (r *Rating) applyTrustLocked(ctx context.Context, st state, tag, target string, ev wot.Evidence) error {
	st.engine.SetSelf(tag, target, ev)
	return st.wotStore.SaveSelfRating(ctx, tag, target, ev, Now())
}

// applyTrust is applyTrustLocked for a single-target update, acquiring
// mutateMu itself and recalculating immediately — the shape setTrust and
// the dispute penalty both want. Schedules a debounced trust-share
// broadcast: this node's self vector just changed, and friends only ever
// learn that from us.
func (r *Rating) applyTrust(ctx context.Context, st state, tag, target string, ev wot.Evidence) error {
	r.mutateMu.Lock()
	defer r.mutateMu.Unlock()
	if err := r.applyTrustLocked(ctx, st, tag, target, ev); err != nil {
		return err
	}
	st.engine.RecalculateScores()
	r.scheduleBroadcast()
	return nil
}

// scheduleBroadcast signals Run's debounce loop, coalescing with any
// broadcast already pending (see trigger's own doc comment).
func (r *Rating) scheduleBroadcast() {
	select {
	case r.trigger <- struct{}{}:
	default:
	}
}

// Run debounces trust-share broadcasts: a change signals trigger, and the
// actual broadcast fires TrustShareDebounce after the first signal in a
// burst, not on every individual signal — see TrustShareDebounce's own
// doc comment for why a burst doesn't push the deadline back further.
func (r *Rating) Run(ctx context.Context) error {
	// Read once, not on every burst: TrustShareDebounce is a package-level
	// var only ever meant to be overridden by tests before any engine is
	// constructed (see its own doc comment) — reading it exactly once here
	// means this goroutine never touches the mutable global again after
	// Run starts, so a test's override (which happens-before engine.New,
	// which happens-before this goroutine is spawned) is race-free without
	// needing a mutex around a var production code never mutates at all.
	debounce := TrustShareDebounce

	var timer *time.Timer
	var deadline <-chan time.Time
	// One deferred cleanup for Run's entire lifetime, not one per debounce
	// burst: a defer inside the loop below would accumulate one Stop call
	// per burst for as long as Run keeps running (process lifetime, in
	// production), leaking memory proportional to activity.
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.trigger:
			if deadline == nil {
				timer = time.NewTimer(debounce)
				deadline = timer.C
			}
		case <-deadline:
			deadline = nil
			timer = nil // already fired; nothing left to Stop
			r.broadcastTrustShare(ctx)
		}
	}
}

// broadcastTrustShare sends this node's entire current self vector,
// gift-wrapped, to every accepted friend and every follower
// individually — "own-opinion broadcast" (ADR 0009): each recipient
// receives only what this node itself directly believes, never anything
// received from someone else, which is what makes the mechanism
// structurally loop-free. The follower leg is ADR 0028: followers opted
// into this node's judgment the same public, revocable way they opted
// into its posts, and the follow graph is the one real accounts (and
// the simulation) actually have — friendship alone starved the WoT.
// Best-effort per recipient: one send failing doesn't block the others.
func (r *Rating) broadcastTrustShare(ctx context.Context) {
	st := r.snapshot()
	if st.wotStore == nil || st.seal == nil || (st.friendship == nil && st.follows == nil) {
		return
	}

	// The wire carries the vector decayed to send time (ticket 08):
	// receivers store peer rows without stamps and trust the refresh
	// cycle, so shipping last-write aggregates verbatim would let a
	// strong-but-ancient cell read fresh at every receiver. Cells that
	// decayed to nothing are simply absent — honest, and the receiver's
	// IngestBulk prunes the rest by its own threshold.
	stamped, err := st.wotStore.LoadSelfVectorStamped(ctx)
	if err != nil {
		return
	}
	now := Now()
	updates := make(map[string]wot.BulkUpdate)
	for _, cell := range stamped {
		ev := wot.Decayed(cell.Ev, cell.MaterializedAt, now)
		if ev.Mass() < wot.DefaultConfig().Threshold {
			continue
		}
		if updates[cell.Tag] == nil {
			updates[cell.Tag] = wot.BulkUpdate{}
		}
		updates[cell.Tag][cell.Target] = ev
	}
	payload, err := json.Marshal(wireTrustShare{Updates: updates})
	if err != nil {
		return
	}

	// Union of the two consented audiences, de-duplicated (a mutual
	// friend-and-follower is one recipient, not two sealed copies) and
	// sent in sorted order for a deterministic wire.
	recipients := map[string]bool{}
	if st.friendship != nil {
		if friends, err := st.friendship.ListByStatus(ctx, repository.FriendshipAccepted); err == nil {
			for _, f := range friends {
				recipients[f.PeerPubkey] = true
			}
		}
	}
	if st.follows != nil {
		if followers, err := st.follows.ListFollowers(ctx, st.self); err == nil {
			for _, follower := range followers {
				if follower != st.self {
					recipients[follower] = true
				}
			}
		}
	}
	peers := make([]string, 0, len(recipients))
	for peer := range recipients {
		peers = append(peers, peer)
	}
	sort.Strings(peers)
	for _, peer := range peers {
		rumor := nostr.Event{Kind: KindTrustShare, Content: string(payload), CreatedAt: nostr.Now()}
		// Best-effort per peer: a failed seal here means this one peer
		// misses this update, not every recipient — the next trust-share
		// cycle carries the current cells to everyone again regardless.
		_ = st.seal.Seal(ctx, peer, rumor)
	}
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

// TrustForPersonRequest asks this node's current trust in one person
// across several tags at once — the batched read the profile radar and
// the post card's tag-chip expertise numbers need (one op, not one
// rating.trust per tag).
type TrustForPersonRequest struct {
	Person string   `json:"person"`
	Tags   []string `json:"tags"`
}

// TrustForPersonResponse is one entry per requested tag. A tag this
// node never rated the person under is absent from the map — the radar
// renders a missing axis, not a fake zero spoke.
type TrustForPersonResponse struct {
	Trust map[string]float64 `json:"trust"`
}

// TrustBreakdownRequest asks for the fan-in rows behind the fused trust
// score of one person, per tag — the "why this number" read under the
// trust-breakdown sheet. Person stays a raw pubkey; naming is the
// frontend's profile store's job (the friendAgreements precedent).
type TrustBreakdownRequest struct {
	Person string   `json:"person"`
	Tags   []string `json:"tags"`
}

// TrustBreakdownPeer is one reporting peer's row: the owner's decayed
// trust in the peer (the discount weight and its uncertainty), the
// evidence the peer reported, and the discounted body that reached the
// fused pot. Rows reach the wire in the engine's deterministic order
// (discounted mass descending). A row whose discounted mass is zero
// is real news and is included: the peer spoke, and the owner's trust
// muted them out of the pot.
type TrustBreakdownPeer struct {
	Pubkey      string  `json:"pubkey"`
	Friend      bool    `json:"friend"`
	TrustP      float64 `json:"trustP"`
	TrustU      float64 `json:"trustU"`
	ReportedR   float64 `json:"reportedR"`
	ReportedW   float64 `json:"reportedW"`
	DiscountedR float64 `json:"discountedR"`
	DiscountedW float64 `json:"discountedW"`
}

// TrustBreakdownTag is one tag's decomposed position. ownR/ownW are the
// owner's own cell decayed to read-now; mass 0 is honest absence (only
// peers speak) — expose no own opinion to the UI in that case, per the
// absent-means-absent rule. fused* is the total the post card's
// trustForPerson number is a projection of (same fold, same day; the op
// recalcs before reading, per the wot package's rollover rule).
// Explained=false when there is nothing to decompose at all.
type TrustBreakdownTag struct {
	Explained bool                 `json:"explained"`
	OwnR      float64              `json:"ownR"`
	OwnW      float64              `json:"ownW"`
	Peers     []TrustBreakdownPeer `json:"peers"`
	FusedR    float64              `json:"fusedR"`
	FusedW    float64              `json:"fusedW"`
	FusedP    float64              `json:"fusedP"`
	FusedU    float64              `json:"fusedU"`
}

// TrustBreakdownResponse is one entry per requested tag.
type TrustBreakdownResponse struct {
	Tags map[string]TrustBreakdownTag `json:"tags"`
}

// FriendTrustOfResponse is how the ingested peers — accepted friends
// whose trust shares IngestBulk's gatekeeping already honored — report
// trusting self, per tag. Tags is derived from the data (PeerTagsFor):
// every tag at least one friend reported self under. Empty when no
// friend has ever shared trust containing self — the honest empty
// state, not a fabricated flat zero.
type FriendTrustOfResponse struct {
	Tags []FriendTrustTag `json:"tags"`
}

// FriendTrustTag is one radar axis for the own profile.
type FriendTrustTag struct {
	Tag   string  `json:"tag"`
	Score float64 `json:"score"`
	Peers int     `json:"peers"`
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

// FriendAgreementsRequest asks how this node's direct friends stated
// agreement on a specific post.
type FriendAgreementsRequest struct {
	PostID string `json:"postId"`
}

// FriendAgreement is one friend's real, individually-attributed agreement
// on a post — never blended with anyone else's into a single number (ADR
// 0009). Trust is this node's own per-tag trust in the friend, averaged
// across the post's tags, and exists only to order the list: it is not
// itself a form of derived agreement.
type FriendAgreement struct {
	FriendPubkey string  `json:"friendPubkey"`
	Agreement    float64 `json:"agreement"`
	Trust        float64 `json:"trust"`
}

// FriendSplit is the per-post badge state beside the agreements list
// (ticket 09): the reader's own perception of conflict among their
// friends' real stated stances — fused with trust and dependence
// discounts (disagreement.go) — read as one of three states. It
// aggregates nobody's identity away into a prediction: every horn of
// the fused opinion is traceable to the individually-attributed rows
// in Agreements, which remain the primary surface.
type FriendSplit struct {
	// State is "split" (real conflicting testimony: both horns carry
	// belief mass), "consensus" (one side dominant), or "thin"
	// (nobody has spoken yet, or almost). Thresholds in
	// disagreement.go.
	State       string  `json:"state"`
	Belief      float64 `json:"belief"`
	Disbelief   float64 `json:"disbelief"`
	Uncertainty float64 `json:"uncertainty"`
	// DissentersApproving lists friends whose history says they
	// usually disagree with SELF but who landed on self's side on this
	// post — the (self, rater) legs' display flavor ("your usual
	// dissenter approves this"). Display only, never a weight
	// (decision 11's prohibition).
	DissentersApproving []string `json:"dissentersApproving,omitempty"`
}

// FriendAgreementsResponse lists every direct friend who rated the post,
// most-trusted first. Split is the fused badge state beside the list —
// new computation beside it, not inside it (ADR 0009 holds for the
// list exactly as before).
type FriendAgreementsResponse struct {
	Agreements []FriendAgreement `json:"agreements"`
	Split      *FriendSplit      `json:"split,omitempty"`
}

// DisputesForPostRequest asks for one post's tag-repair disputes — the
// read a post screen's repair list renders.
type DisputesForPostRequest struct {
	PostID string `json:"postId"`
}

// DisputesForPostResponse lists the post's disputes, most recently
// raised first.
type DisputesForPostResponse struct {
	Disputes []repository.TagDispute `json:"disputes"`
}

// HistoryRequest asks for this node's own rating history (lvp-finishing
// ticket 03): every rating self has given, newest first. Person optionally
// filters to one ratee's posts; empty means all. Limit defaults to 100,
// capped at 500 — a scrolling history screen pages with a cursor of "older
// than the last item's createdAt", not an unbounded dump.
type HistoryRequest struct {
	Person string `json:"person"`
	Limit  int    `json:"limit"`
}

// HistoryResponse lists the ratings self has given. Each row is the
// rating itself plus the rated post's excerpt and tags (joined in the
// repo query, not re-fetched per row) so the reputation tab and history
// screen render from this one response. RaterPubkey is always self's own
// pubkey — the history is inherently first-person.
type HistoryResponse struct {
	Ratings []repository.RatingHistoryItem `json:"ratings"`
}

func (r *Rating) Operations() []module.Operation {
	return []module.Operation{
		module.Op("rate", r.handleRate),
		module.Op("setTrust", r.handleSetTrust),
		module.Op("trust", r.handleTrust),
		module.Op("dispute", r.handleDispute),
		module.Op("resolveDispute", r.handleResolveDispute),
		module.Op("friendAgreements", r.handleFriendAgreements),
		module.Op("disputesFor", r.handleDisputesForPost),
		module.Op("declareAlias", r.handleDeclareAlias),
		module.Op("aliasesFor", r.handleAliasesFor),
		module.Op("history", r.handleHistory),
		module.Op("get", r.handleGet),
		module.Op("trustForPerson", r.handleTrustForPerson),
		module.Op("trustBreakdown", r.handleTrustBreakdown),
		module.Op("friendTrustOf", r.handleFriendTrustOf),
	}
}

// GetRequest asks for this node's own current rating of one post.
type GetRequest struct {
	PostID string `json:"postId"`
}

// GetResponse is the node's own stored rating, exactly as rated —
// both axes at full precision, so the compass re-opens where the user
// left it rather than assuming a fresh center. Rated=false with zero
// axes when self has never rated the post.
type GetResponse struct {
	Rated     bool    `json:"rated"`
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
	// Source is the row's provenance (implicit-endorsement spec Q7):
	// "compass" for self's own rating, "repost"/"reaction" for a row the
	// endorsement path derived for self. Empty means unrated.
	Source string `json:"source"`
}

// handleGet reads self's own rating of a post back at full precision.
// The read-back contract the compass depends on: rating a post, then
// re-opening its compass, must show the exact position stored —
// agreement included, which every aggregate display (stars, averages)
// omits, and whose loss reads to the user as "left/right is ignored".
func (r *Rating) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	st := r.snapshot()
	rt, err := st.ratings.Get(ctx, req.PostID, st.self)
	if errors.Is(err, repository.ErrNotFound) {
		return GetResponse{}, nil // never rated: an honest zero, not an error
	}
	if err != nil {
		return GetResponse{}, fmt.Errorf("rating: look up own rating for %q: %w", req.PostID, err)
	}
	return GetResponse{Rated: true, Agreement: rt.Agreement, Quality: rt.Quality, Source: rt.Source}, nil
}

// handleFriendAgreements shows each direct friend's own, real, stated
// agreement on a post — ADR 0009: agreement is never derived or estimated
// for anyone, only ever shown as the real value the person themselves
// broadcast, ordered (never blended) by how much this node trusts them.
//
// The Split field beside the list is this node's OWN reading of where
// its friends' testimony points (ticket 09): the same real stated
// values, fused with trust and the co-rating dependence discount into
// a badge the post view explains AGAINST the list — "these friends,
// these stances". The ADR's prohibition is why the badge is a state of
// the reader's perception rather than a number attributed to anyone:
// it never derives, predicts, or speaks for a friend who did not
// speak; the list stays untouched so a future reader cannot "improve"
// the badge into a blend without touching the surface this comment
// guarantees.
func (r *Rating) handleFriendAgreements(ctx context.Context, req FriendAgreementsRequest) (FriendAgreementsResponse, error) {
	st := r.snapshot()
	post, err := st.notes.Get(ctx, req.PostID)
	if err != nil {
		return FriendAgreementsResponse{}, fmt.Errorf("rating: look up post %q: %w", req.PostID, err)
	}
	friends, err := st.friendship.ListByStatus(ctx, repository.FriendshipAccepted)
	if err != nil {
		return FriendAgreementsResponse{}, fmt.Errorf("rating: list friends: %w", err)
	}

	var out []FriendAgreement
	for _, f := range friends {
		rt, err := st.ratings.Get(ctx, req.PostID, f.PeerPubkey)
		if err != nil {
			continue // this friend hasn't rated the post
		}
		out = append(out, FriendAgreement{
			FriendPubkey: f.PeerPubkey,
			Agreement:    rt.Agreement,
			Trust:        averageTrust(st.engine, post.Tags, f.PeerPubkey),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Trust != out[j].Trust {
			return out[i].Trust > out[j].Trust
		}
		return out[i].FriendPubkey < out[j].FriendPubkey
	})

	// The legs table read: every speaker's pair stats with every other
	// speaker (dependence weights), and self's own stats with the
	// speakers (the flavor leg — never a weight).
	speakerStats := make(map[string]map[string]repository.CoRatingStat, len(out))
	for _, s := range out {
		stats, err := st.ratings.CoRatedStats(ctx, s.FriendPubkey)
		if err != nil {
			return FriendAgreementsResponse{}, fmt.Errorf("rating: co-rated stats of %q: %w", s.FriendPubkey, err)
		}
		byPartner := make(map[string]repository.CoRatingStat, len(stats))
		for _, row := range stats {
			byPartner[row.Partner] = row
		}
		speakerStats[s.FriendPubkey] = byPartner
	}

	fused := fusedFriendStatements(out, speakerStats)
	b, d, u := fused.Opinion()
	split := &FriendSplit{State: friendSplitState(b, d, u), Belief: b, Disbelief: d, Uncertainty: u}

	if selfRating, err := st.ratings.Get(ctx, req.PostID, st.self); err == nil {
		selfStats, err := st.ratings.CoRatedStats(ctx, st.self)
		if err != nil {
			return FriendAgreementsResponse{}, fmt.Errorf("rating: co-rated stats of self: %w", err)
		}
		byPartner := make(map[string]repository.CoRatingStat, len(selfStats))
		for _, row := range selfStats {
			byPartner[row.Partner] = row
		}
		split.DissentersApproving = usualDissentersApproving(out, byPartner, selfRating.Agreement, true)
	}
	return FriendAgreementsResponse{Agreements: out, Split: split}, nil
}

// handleDisputesForPost lists one post's tag-repair disputes, most
// recently raised first. Everyone's disputes for the post, not just
// self's: which repairs exist is public state (each was a published
// claim), honoring them is the resolver's private call. A storeless
// engine gets an empty list, not an error — the degrade-without-store
// shape every read op here uses.
func (r *Rating) handleDisputesForPost(ctx context.Context, req DisputesForPostRequest) (DisputesForPostResponse, error) {
	if req.PostID == "" {
		return DisputesForPostResponse{}, fmt.Errorf("rating: postId is required")
	}
	st := r.snapshot()
	if st.disputes == nil {
		return DisputesForPostResponse{Disputes: []repository.TagDispute{}}, nil
	}
	disputes, err := st.disputes.ListForPost(ctx, req.PostID)
	if err != nil {
		return DisputesForPostResponse{}, fmt.Errorf("rating: list disputes for %q: %w", req.PostID, err)
	}
	return DisputesForPostResponse{Disputes: disputes}, nil
}

// handleHistory lists this node's own ratings, newest first, optionally
// filtered to one ratee — the reputation tab's and the WoT history
// screen's data source. A storeless engine gets an empty list, not an
// error: the same degrade-without-store shape handleDisputesForPost uses.
func (r *Rating) handleHistory(ctx context.Context, req HistoryRequest) (HistoryResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	st := r.snapshot()
	if st.ratings == nil {
		return HistoryResponse{Ratings: []repository.RatingHistoryItem{}}, nil
	}
	rts, err := st.ratings.ListByRater(ctx, st.self, req.Person, limit)
	if err != nil {
		return HistoryResponse{}, fmt.Errorf("rating: list own ratings: %w", err)
	}
	if rts == nil {
		rts = []repository.RatingHistoryItem{}
	}
	return HistoryResponse{Ratings: rts}, nil
}

// averageTrust is this node's own trust in person, averaged across tags —
// the same "credit every tag" symmetry ADR 0008 uses for rating a
// multi-tag post, applied here to ordering by trust instead.
func averageTrust(engine *wot.WoTEngine, tags []string, person string) float64 {
	if len(tags) == 0 {
		return 0
	}
	var sum float64
	for _, tag := range tags {
		score, _ := engine.GetScore(tag, person)
		sum += score
	}
	return sum / float64(len(tags))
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
		PubKey:  st.self,
		Kind:    KindRating,
		Content: string(payload),
		// The event carries the module clock, matching the row below:
		// FakeNetwork's loopback redelivers this event into this node's
		// own ratings subscription, and ingestRating rewrites the row's
		// created_at from the event — a real-clock event would refresh
		// a fake-clock row mid-test and (in production) nothing depends
		// on second-level precision either way.
		CreatedAt: nostr.Timestamp(Now().Unix()),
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
		CreatedAt:    Now().Unix(),
	}

	updated, err := func() (map[string]float64, error) {
		r.mutateMu.Lock()
		defer r.mutateMu.Unlock()

		if err := st.ratings.Save(ctx, rt); err != nil {
			return nil, fmt.Errorf("rating: save: %w", err)
		}

		updated := make(map[string]float64, len(post.Tags))
		now := Now()
		for _, tag := range post.Tags {
			compass, err := st.ratings.QualityHistoryForAuthorTag(ctx, st.self, post.Author.Node.Pubkey, tag)
			if err != nil {
				return nil, fmt.Errorf("rating: recompute trust for tag %q: %w", tag, err)
			}
			// ADR 0039: trust is stored as evidence, not a score — each
			// rating of quality q adds q to r and (1−q) to w, decayed
			// per row from its own commit time (ticket 08: the recompute
			// sums the AGED history, then applyTrust stamps now, and the
			// lazy-decay equivalence theorem is what makes that loop
			// exact). Ticket 06: the cell fuses this compass slice with
			// the author's mechanism-A alignment slice (their prediction
			// record) by count addition, so neither mechanism's
			// recompute clobbers the other's evidence. Alignment is
			// gated to graph members (Q3) — compass trust is self's own
			// judgement of work self chose to read, legitimate for
			// anyone.
			ev := decayedQualityEvidence(compass, now)
			if st.isGraphMember(ctx, post.Author.Node.Pubkey) {
				pairs, err := st.ratings.EndorserAlignmentForTag(ctx, post.Author.Node.Pubkey, st.self, tag)
				if err != nil {
					return nil, fmt.Errorf("rating: author alignment for tag %q: %w", tag, err)
				}
				ev = ev.Add(alignmentEvidence(pairs, now))
			}
			if err := r.applyTrustLocked(ctx, st, tag, post.Author.Node.Pubkey, ev); err != nil {
				return nil, fmt.Errorf("rating: apply trust for tag %q: %w", tag, err)
			}
			updated[tag] = ev.P()
		}
		// One recalculation for the whole rating, not one per tag: each
		// call is O(self-vector-size), and a multi-tag post would
		// otherwise pay that cost once per tag for no additional benefit.
		st.engine.RecalculateScores()
		r.scheduleBroadcast()
		return updated, nil
	}()
	if err != nil {
		return RateResponse{}, err
	}

	// Mechanism A maintenance: every other rater of this post has a
	// (prediction, truth) pair whose truth half just changed, so their
	// endorsement-derived trust needs recomputing. Logged-not-failed on
	// error (see recomputeAfterOwnRating) so maintenance can never fail
	// the user-facing rating op that triggered it.
	r.recomputeAfterOwnRating(ctx, req.PostID, post.Tags)

	if err := st.publish.Publish(ctx, evt); err != nil {
		return RateResponse{Rating: rt, UpdatedTrust: updated, Published: false}, nil
	}
	return RateResponse{Rating: rt, UpdatedTrust: updated, Published: true}, nil
}

// handleTrustForPerson is the batched per-tag read the profile radar
// and the post card's tag-chip expertise numbers call: one request,
// every tag at once, straight off the materialised score cache.
func (r *Rating) handleTrustForPerson(_ context.Context, req TrustForPersonRequest) (TrustForPersonResponse, error) {
	if req.Person == "" {
		return TrustForPersonResponse{}, fmt.Errorf("rating: person is required")
	}
	st := r.snapshot()
	trust := make(map[string]float64, len(req.Tags))
	for _, tag := range req.Tags {
		if score, found := st.engine.GetScore(tag, req.Person); found {
			trust[tag] = score
		}
	}
	return TrustForPersonResponse{Trust: trust}, nil
}

// handleTrustBreakdown answers "why this number": the ExplainScore
// split off the LIVE engine, so the sheet's rows add up to exactly the
// fused score the feed and radar already show. One RecalculateScores
// first re-seals the materialised cache at the decay instant the split
// counts in — the wot package's day-rollover rule — making the sheet's
// total bit-identical to trustForPerson's answer on the same instant.
// A tag with nothing to decompose is Explained=false in the response,
// not an error and not a zero (the absent-means-absent rule).
func (r *Rating) handleTrustBreakdown(ctx context.Context, req TrustBreakdownRequest) (TrustBreakdownResponse, error) {
	if req.Person == "" {
		return TrustBreakdownResponse{}, fmt.Errorf("rating: person is required")
	}
	st := r.snapshot()
	st.engine.RecalculateScores()
	out := make(map[string]TrustBreakdownTag, len(req.Tags))
	for _, tag := range req.Tags {
		ex, explained := st.engine.ExplainScore(tag, req.Person)
		if !explained {
			out[tag] = TrustBreakdownTag{Peers: []TrustBreakdownPeer{}}
			continue
		}
		peers := make([]TrustBreakdownPeer, 0, len(ex.Peers))
		for _, p := range ex.Peers {
			// Railway annotation: friend flag decorates the row, never
			// gates it — follows-only senders stay visible (the
			// trustedShareSender precedent), and naming stays frontend.
			friend := false
			if st.friendship != nil {
				if f, err := st.friendship.Get(ctx, p.SenderID); err == nil {
					friend = f.Status == repository.FriendshipAccepted
				}
			}
			peers = append(peers, TrustBreakdownPeer{
				Pubkey:      p.SenderID,
				Friend:      friend,
				TrustP:      p.TrustP,
				TrustU:      p.TrustU,
				ReportedR:   p.Reported.R,
				ReportedW:   p.Reported.W,
				DiscountedR: p.Discounted.R,
				DiscountedW: p.Discounted.W,
			})
		}
		out[tag] = TrustBreakdownTag{
			Explained: true,
			OwnR:      ex.Own.R,
			OwnW:      ex.Own.W,
			Peers:     peers,
			FusedR:    ex.Fused.R,
			FusedW:    ex.Fused.W,
			FusedP:    ex.FusedP,
			FusedU:    ex.FusedU,
		}
	}
	return TrustBreakdownResponse{Tags: out}, nil
}

// handleFriendTrustOf is the own-profile radar's read: how the peers
// this node honors (accepted friends whose trust shares passed
// IngestBulk's gatekeeping) report trusting self, per tag. The tag set
// comes from the data itself — every tag any ingested peer reported
// self under — so the radar's axes are what friends actually talk
// about, never an assumed list. Reads through a fresh Rehydrate, not
// the live engine: the persisted peer matrix is the full record of
// what was ingested, and the cold-path shape means a revoked
// friendship's cleanup (or a test seeding rows after Provision)
// reflects on the very next read.
func (r *Rating) handleFriendTrustOf(ctx context.Context, req struct{}) (FriendTrustOfResponse, error) {
	st := r.snapshot()
	if st.wotStore == nil {
		return FriendTrustOfResponse{}, nil
	}
	engine, err := wot.Rehydrate(ctx, st.wotStore)
	if err != nil {
		return FriendTrustOfResponse{}, fmt.Errorf("rating: rehydrate trust graph: %w", err)
	}
	tags := engine.PeerTagsFor(st.self)
	out := make([]FriendTrustTag, 0, len(tags))
	for _, tag := range tags {
		score, peers := engine.PeerTrustIn(tag, st.self)
		if peers == 0 {
			continue
		}
		out = append(out, FriendTrustTag{Tag: tag, Score: score, Peers: peers})
	}
	return FriendTrustOfResponse{Tags: out}, nil
}

func (r *Rating) handleSetTrust(ctx context.Context, req SetTrustRequest) (SetTrustResponse, error) {
	if req.Score < 0 || req.Score > 1 {
		return SetTrustResponse{}, fmt.Errorf("rating: score must be in [0,1], got %v", req.Score)
	}
	st := r.snapshot()
	// ADR 0039: a manual trust setting is pseudo-evidence at the override
	// strength E — lean t carried by OverrideMass units of testimony.
	// t = 0 is stated absence (zero mass prunes), matching the old
	// scalar model where a sub-threshold score wrote nothing.
	ev := wot.FromLean(req.Score, wot.OverrideMass)
	if req.Score <= 0 {
		ev = wot.Evidence{}
	}
	if err := r.applyTrust(ctx, st, req.Tag, req.Person, ev); err != nil {
		return SetTrustResponse{}, fmt.Errorf("rating: set trust: %w", err)
	}
	return SetTrustResponse{Score: req.Score}, nil
}

// ApplyLocalTrust is the cross-module write path other modules'
// domain-level trust bumps route through (wiki's accept-version): a
// direct score for target under the empty tag (overall trust — the
// pre-v3 convention for wiki accept-version, which has no per-tag
// category), applied through this module's live engine and persisted,
// exactly like setTrust does. Exported not as API but so a sibling
// module can satisfy its own local interface with the engine-resolved
// instance (the relayhost pseudo-module's resolution pattern, in
// reverse: no module imports another module's package).
func (r *Rating) ApplyLocalTrust(ctx context.Context, target string, score float64) error {
	return r.ApplyTaggedTrust(ctx, "", target, score)
}

// ApplyTaggedTrust is ApplyLocalTrust for an explicit axis — the same
// live write (live engine sync, persistence, recalculation, debounced
// trust-share broadcast) under any tag the caller's domain reserves.
// It exists because moderation's flagging-trust axes (flag,
// flag:<value>, flag:tag/<tag>) are self-vector rows like any other:
// written around rating they sit in the store but never travel — the
// broadcast is change-triggered only (see scheduleBroadcast), so a
// vector that changes off the live path stays a secret until some
// unrelated rating re-fires it. ADR 0028's propagation model promises
// every self-vector row rides the share; this seam is how a non-rating
// writer keeps that promise.
func (r *Rating) ApplyTaggedTrust(ctx context.Context, tag, target string, score float64) error {
	st := r.snapshot()
	// Same pseudo-evidence convention as the manual trust setter (ADR
	// 0038): score is a lean, carried at the override strength. A lean
	// of zero is honest absence (zero mass, pruned), not full-mass
	// distrust — this seam is a LEAN setter, and the clamp-to-0 of a
	// step-down is the absence of standing, not negative testimony
	// (accumulated negative evidence arrives as real w, e.g. the
	// endorsement path's, and keeps its mass).
	if score <= 0 {
		return r.applyTrust(ctx, st, tag, target, wot.Evidence{})
	}
	return r.applyTrust(ctx, st, tag, target, wot.FromLean(score, wot.OverrideMass))
}

// ApplyTaggedEvidence is ApplyTaggedTrust for an evidence-bearing
// write: moderation's and community's vote-driven accruals carry real
// (r, w) counts now (ticket 05 — a vote is testimony, so an agree adds
// r and a disagree adds w instead of stepping a lean), and the
// lean-styled seam cannot carry them without re-rewriting the history.
// Same live-write path: engine sync, persistence, recalculation, and
// the debounced trust-share broadcast keep riding it.
func (r *Rating) ApplyTaggedEvidence(ctx context.Context, tag, target string, ev wot.Evidence) error {
	st := r.snapshot()
	return r.applyTrust(ctx, st, tag, target, ev)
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
// halves the disputer's evidence mass in the disputed tag
// (disputePenaltyFactor, scaling their testimony so uncertainty absorbs
// the removed belief) — "wrongly disputing one costs the disputer trust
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
		// ADR 0039: the penalty acts on the disputer's testimony, not a
		// derived score — scaling the evidence mass by the penalty factor
		// regresses their opinion toward the base rate (uncertainty
		// absorbs the removed mass), which is the evidence-honest shape
		// of "costs the disputer trust in that tag."
		if current, found := st.engine.GetSelfEvidence(req.Tag, req.DisputerPubkey); found {
			if err := r.applyTrust(ctx, st, req.Tag, req.DisputerPubkey, current.Scale(disputePenaltyFactor)); err != nil {
				return ResolveDisputeResponse{}, fmt.Errorf("rating: apply dispute penalty: %w", err)
			}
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
// rated what) — neither ever feeds this node's own trust engine. The
// engine's self vector is this node's own direct opinion (ADR 0008/0009);
// accepting someone else's stated rating into it would silently
// substitute their opinion for ours. Propagation (ticket 09) instead
// flows through the separate "trust-shares" subscription below, into the
// engine's peerMatrix half, exactly as wot.WoTEngine's own IngestBulk was
// always designed to be fed — never into selfVector.
//
// The public "ratings" and "disputes" subscriptions are volume-gated on
// the emitter side (flood-control ticket 01): an unknown-trust sender's
// ratings/disputes are capped per EmissionWindow before they ever reach
// Save, so unbounded storage growth from a stranger costs them headroom,
// not every subscriber. Trust-shares don't need this gate — they're
// inherently friend-scoped by gift-wrap addressing and the
// accepted-friend check in ingestTrustShare.
func (r *Rating) Subscriptions() []module.Subscription {
	subs := []module.Subscription{
		{
			Name: "ratings",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRating}}
			},
			Handle: r.ingestRating,
		},
		{
			Name: "disputes",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindDispute}}
			},
			Handle: r.ingestDispute,
		},
		{
			Name: "trust-shares",
			Filter: func(ctx module.Context) nostr.Filter {
				return nostr.Filter{
					Kinds: []int{nostr.KindGiftWrap},
					Tags:  nostr.TagMap{"p": []string{ctx.Identity.Pubkey()}},
				}
			},
			Handle: r.ingestTrustShare,
		},
	}
	return append(subs, r.endorsements()...)
}

// ingestTrustShare unwraps a gift-wrapped trust-share, verifies the sender
// is someone whose judgment this node opted into — an accepted friend
// (ADR 0009's "friend-scoped privacy") or a followed node (ADR 0028: a
// kind-3 follow is a public, revocable opt-in to whose judgment reaches
// you, and follows are the graph real accounts actually have; friendship
// alone starved the WoT beyond the direct circle) — and feeds the payload
// into this node's peer matrix. A stranger's broadcast is not honored
// regardless of what wot.WoTEngine's own IngestBulk gatekeeping would
// separately decide. Any other module's sealed content sharing
// this same outer kind+p-tag filter is excluded by rumor.Kind, exactly
// like the friendship module's own gift-wrap subscription does.
//
// Known, growing cost of that shared-filter pattern: every gift-wrapped
// event addressed to this node is now NIP-44 decrypted once per
// Sealer-using module subscribed to it (friendship's own gift-wrap
// subscription included), with every module but the right one discarding
// the result after Open — the discriminator runs on rumor.Kind, which is
// only knowable after paying the decrypt cost, not before it. Harmless at
// two modules; worth a shared engine-level gift-wrap dispatch (decrypt
// once, route by rumor.Kind) if a third one makes the cost real, rather
// than solved narrowly here.
func (r *Rating) ingestTrustShare(ctx module.Context, evt *nostr.Event) error {
	rumor, err := ctx.Seal.Open(*evt)
	if err != nil {
		ctx.Log.Error("failed to open a gift wrap addressed to us", "error", err)
		return err
	}
	if rumor.Kind != KindTrustShare {
		return nil
	}

	st := r.snapshot()
	if st.friendship == nil && st.follows == nil {
		return nil
	}
	if !r.trustedShareSender(ctx, st, rumor.PubKey) {
		return nil // neither friend nor followee; their broadcast is not honored
	}
	if st.vouchingFrozen(ctx, rumor.PubKey) {
		return nil // ADR 0041: a quarantined key's testimony stops accruing, its history stays
	}

	var w wireTrustShare
	if err := json.Unmarshal([]byte(rumor.Content), &w); err != nil {
		ctx.Log.Error("malformed trust-share event", "error", err)
		return nil
	}
	if !st.engine.IngestBulk(rumor.PubKey, w.Updates) {
		return nil // wot.WoTEngine's own gatekeeping declined the sender
	}
	if err := st.wotStore.BatchSavePeerRatings(ctx, rumor.PubKey, w.Updates); err != nil {
		return fmt.Errorf("rating: persist trust share from %s: %w", rumor.PubKey, err)
	}
	st.engine.RecalculateScores()
	return nil
}

// trustedShareSender decides whose trust-share broadcasts this node
// honors: accepted friends (ADR 0009) and nodes on this node's own
// follow list (ADR 0028). The follow leg checks SELF's list, not the
// sender's: the receiver is the party opting into whose judgment
// reaches it, and the sender's matching rule (share to my followers)
// keeps the halves aligned — a share only ever crosses follow edges
// pointing at its sender. Repository failures on one leg simply fall
// through to the other; a store with neither repository never reaches
// this function (the nil gate upstream).
func (r *Rating) trustedShareSender(ctx context.Context, st state, sender string) bool {
	if st.friendship != nil {
		if f, err := st.friendship.Get(ctx, sender); err == nil && f.Status == repository.FriendshipAccepted {
			return true
		}
	}
	if st.follows != nil {
		if list, err := st.follows.List(ctx, st.self); err == nil {
			for _, followed := range list {
				if followed == sender {
					return true
				}
			}
		}
	}
	return false
}

// ingestRating ingests a foreign rating row from the wire. Beyond the
// row itself, the rating may complete a mechanism-A (prediction, truth)
// pair — when the rater is a graph member AND self already judged the
// same post — so their fused trust is recomputed here exactly as the
// endorsement path would (ticket 06: an ingested stated judgement is
// full-mass alignment material the moment it lands). Ratings of posts
// self never judged skip the recompute: they carry no new alignment
// material, and an empty-ground-truth recompute would wrongly write an
// empty cell over rater trust self earned by other means (a manual
// override, the compass path — the trust-share broadcast test pins
// exactly that regression). Strangers are gated out (Q3: unconnected
// accounts earn nothing), and self's own echoing rating events skip
// the recompute (handleRate already wrote that slice; a "trust in
// self" prediction record is meaningless). Recompute errors are
// logged, not returned: the rating row already landed, and maintenance
// must not fail ingest of it.
func (r *Rating) ingestRating(ctx module.Context, evt *nostr.Event) error {
	postTag, authorTag := evt.Tags.Find("e"), evt.Tags.Find("p")
	if len(postTag) < 2 || len(authorTag) < 2 {
		return nil // malformed, nothing to record
	}
	st := r.snapshot()
	if st.emission != nil {
		score, _, known := st.engine.GetOpinion("", evt.PubKey)
		if !st.emission.Allow(evt.PubKey, int(evt.Kind), network.ClassifyTrust(score, known), network.EmissionBudgetSocialSignal) {
			return nil // over budget: silently dropped, the welcome-allowance posture
		}
	}
	var w wireRating
	if err := json.Unmarshal([]byte(evt.Content), &w); err != nil {
		ctx.Log.Error("malformed rating event", "error", err)
		return nil
	}
	if err := ctx.Store.Ratings().Save(ctx, repository.Rating{
		PostID:       postTag[1],
		RaterPubkey:  evt.PubKey,
		AuthorPubkey: authorTag[1],
		Agreement:    w.Agreement,
		Quality:      w.Quality,
		CreatedAt:    int64(evt.CreatedAt),
	}); err != nil {
		return err
	}

	// ADR 0024's emission discipline: notify from ingest only (never
	// handleRate's own write op), and never the signer themselves — the
	// one person whose rating of their own post this is definitively not
	// news for.
	if authorTag[1] != evt.PubKey {
		if err := ctx.Notify.Notify(ctx, module.Notification{
			Type: "post.rated",
			For:  authorTag[1],
			Payload: struct {
				PostID string  `json:"postId"`
				Rater  string  `json:"rater"`
				Tag    string  `json:"tag"`
				Value  float64 `json:"quality"`
			}{
				PostID: postTag[1],
				Rater:  evt.PubKey,
				Tag:    ratingTag(evt),
				Value:  w.Quality,
			},
		}); err != nil {
			return fmt.Errorf("rating: notify post author: %w", err)
		}
	}

	if evt.PubKey == st.self || !st.isGraphMember(ctx, evt.PubKey) {
		return nil
	}
	if _, err := st.ratings.Get(ctx, postTag[1], st.self); err != nil {
		return nil // self never judged this post: no new alignment pair
	}
	if st.notes == nil {
		return nil
	}
	note, err := st.notes.Get(ctx, postTag[1])
	if err != nil {
		return nil // post unknown here: no tag scope to recompute under
	}
	if err := r.recomputeEndorserTrust(ctx, st, evt.PubKey, note.Tags); err != nil {
		ctx.Log.Error("rating: endorser recompute after ingest", "rater", evt.PubKey, "error", err)
	}
	return nil
}

// ratingTag picks the single tag a post.rated notification names: the
// event's first t-tag — the rating applies to all of the post's tags at
// once, but a notification previews one, and the first is the post's own
// primary one. Empty when the post carries none.
func ratingTag(evt *nostr.Event) string {
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "t" {
			return tag[1]
		}
	}
	return ""
}

func (r *Rating) ingestDispute(ctx module.Context, evt *nostr.Event) error {
	postTag, tagTag := evt.Tags.Find("e"), evt.Tags.Find("t")
	if len(postTag) < 2 || len(tagTag) < 2 {
		return nil // malformed, nothing to record
	}
	st := r.snapshot()
	if st.emission != nil {
		score, _, known := st.engine.GetOpinion("", evt.PubKey)
		if !st.emission.Allow(evt.PubKey, int(evt.Kind), network.ClassifyTrust(score, known), network.EmissionBudgetSocialSignal) {
			return nil // over budget: silently dropped
		}
	}
	return ctx.Store.Disputes().Save(ctx, repository.TagDispute{
		PostID:         postTag[1],
		Tag:            tagTag[1],
		DisputerPubkey: evt.PubKey,
		CreatedAt:      int64(evt.CreatedAt),
	})
}
