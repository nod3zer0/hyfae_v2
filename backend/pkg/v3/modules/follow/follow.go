// Package follow puts the FollowGraph on the wire (ticket 25): NIP-02
// follow ops over the module surface, with kind-3 replaceable events as
// the graph's wire representation.
//
// A Follow is a one-way, public declaration of interest carried by a
// replaceable kind-3 list. The module owns both the durable list and the
// live graph used by feed, rendezvous, and trust-surface consumers.
//
// The graph this module reads and writes is the composition root's live
// one — the same *social.FollowGraph convergence computes audience
// coverage over and the rendezvous module's coverage.get reports —
// arrived through the relayhost sibling-module pattern, so a follow
// added here is visible to relay selection immediately, with no second
// copy of the edges to drift. Persistence goes through
// repository.FollowRepository in parallel: the graph is the live index,
// the table the durable one, and both are written on every change.
package follow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// KindFollow is the wire kind of a follow list (NIP-02): replaceable,
// public, one event carrying the author's complete follow set.
const KindFollow = nostr.KindFollowList

// Host is what the FFI root (or a test) registers under relay.HostID
// beyond the relay module's own View/Conn pair. Only the live graph is
// needed here; it is the same subset style rendezvous.Host established.
type Host interface {
	Follows() *social.FollowGraph
}

// Follow module.
type Follow struct {
	graph  *social.FollowGraph
	follow repository.FollowRepository
	// nodes backs the follow notification's metadata (the ingested
	// follower's name/avatar, the profile.updated precedent: the reader
	// never re-queries). Nil in a store-less engine; the notification
	// then carries the pubkey alone and the frontend's author cache
	// fills the rest.
	nodes   repository.NodeRepository
	signer  identity.Signer
	publish messaging.Publisher
	outbox  module.OutboxRecorder
	// notify emits the "you were followed" alert. The write side is the
	// host's persisting sink, the same one-place wiring every other
	// emitting module rides; nil (a test engine without a notifier)
	// skips the emission, never the ingest.
	notify module.Notifier
	self   string
	now    func() time.Time

	// mu serializes the read-merge-commit sequence of add/remove (and
	// the ingest reconcile): the FollowGraph is internally locked, but
	// "read the list, splice the delta, write it back" spans three
	// unlocked steps, and the FFI dispatches each request on its own
	// goroutine — two concurrent adds would both read the same baseline
	// and the second commit would silently drop the first's target.
	mu sync.Mutex

	// followsListeners mirror relay's pinsListeners (same pattern, same
	// reasons): the composition root registers a replan hook so a follow
	// add/remove re-scopes the standing ingestion subscription this
	// session, instead of waiting for the next restart.
	followsMu        sync.Mutex
	followsSeq       int
	followsListeners map[int]func()
}

func init() {
	module.Register(&Follow{})
}

// HyfaeModule identifies the module to the registry.
func (*Follow) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "follow",
		New: func() module.Module { return &Follow{} },
	}
}

var (
	_ module.Provisioner = (*Follow)(nil)
	_ module.Validator   = (*Follow)(nil)
	_ module.Handler     = (*Follow)(nil)
	_ module.Subscriber  = (*Follow)(nil)
)

// OnFollowsChanged registers a listener fired after self's followed set
// changes via add/remove (not on ingested other-party editions, which
// never move self's edges), and returns its unregister func. The
// composition root uses it to re-scope its follow-limited standing
// subscriptions the moment the set changes, the same contract relay's
// OnPinsChanged gives a landing pin.
func (f *Follow) OnFollowsChanged(fn func()) (unregister func()) {
	f.followsMu.Lock()
	defer f.followsMu.Unlock()
	if f.followsListeners == nil {
		f.followsListeners = make(map[int]func())
	}
	f.followsSeq++
	id := f.followsSeq
	f.followsListeners[id] = fn
	return func() {
		f.followsMu.Lock()
		defer f.followsMu.Unlock()
		delete(f.followsListeners, id)
	}
}

// fireFollowsChanged notifies every registered listener, outside
// followsMu so a listener that re-enters the module cannot deadlock —
// relay's firePinsChanged, verbatim in structure, with one divergence:
// the listeners run on their own goroutine, not the caller's.
//
// The listeners a composition root registers are pump replans, retention
// passes and discovery flips — work that dials relays and walks the store,
// tens of seconds on a relay-restricted host. Running them on the request
// goroutine made follow.add itself take that long, which the frontend's
// 4s request timeout reports as a failed follow even though the local
// commit — the authoritative part — landed immediately: the same
// enqueue-not-send rule the edition publish already follows, applied to
// the listener fan-out. The graph is committed before the fire, so a
// listener scheduled here reads the post-commit state whichever goroutine
// wins; and the listeners themselves serialize on the composition
// root's own locks (lifecycleMu for the pump replan), so two rapid adds
// firing two goroutines cannot interleave half a replan.
func (f *Follow) fireFollowsChanged() {
	f.followsMu.Lock()
	listeners := make([]func(), 0, len(f.followsListeners))
	for _, fn := range f.followsListeners {
		listeners = append(listeners, fn)
	}
	f.followsMu.Unlock()
	f.notifyChanged()
	go func() {
		for _, fn := range listeners {
			fn()
		}
	}()
}

// notifyChanged pushes the live refresh event alone — no listener
// fan-out. The ingest path's only legal action: a remote kind-3
// edition changes what OTHER nodes' lists say (the map's second-hop
// people, the graph's reverse index) but never moves self's edges, and
// the listeners' contract (OnFollowsChanged) is self's-set changes
// only — the pump replans, retention passes and discovery flips must
// NOT run per ingested edition. The boot-time edition stream would
// otherwise tear down and rebuild the pump per event (each replan
// cancels the standing subscriptions and waits for the full drain),
// and the discovery ring inside that pump never samples long enough to
// answer — the owner's "Discover hangs on Gathering posts" after the
// push landed. The notification itself is live-only and mark-dirty
// (the frontend bridge invalidates providers; an unread surface pays
// nothing), so per-edition is the honest cadence for it.
func (f *Follow) notifyChanged() {
	if f.notify == nil || f.self == "" {
		return
	}
	self := f.self
	go func() {
		_ = f.notify.Notify(context.Background(), module.Notification{
			Type: "follows.changed",
			For:  self,
			Payload: struct {
				Pubkey string `json:"pubkey"`
			}{Pubkey: self},
		})
	}()
}

// Provision pulls the live graph from the sibling host module and the
// follow table from the engine's store.
func (f *Follow) Provision(ctx module.Context) error {
	anyMod, err := ctx.Module(relay.HostID)
	if err != nil {
		return fmt.Errorf("follow: %q not registered: %w", relay.HostID, err)
	}
	host, ok := anyMod.(Host)
	if !ok {
		return fmt.Errorf("follow: %q does not satisfy follow.Host", relay.HostID)
	}
	f.graph = host.Follows()
	if f.graph == nil {
		return fmt.Errorf("follow: host has no FollowGraph")
	}
	f.follow = nil
	if ctx.Store != nil {
		f.follow = ctx.Store.Follows()
		f.nodes = ctx.Store.Nodes()
	}
	f.signer = ctx.Identity
	f.publish = ctx.Publish
	if sibling, err := ctx.Module("sync"); err == nil {
		f.outbox, _ = sibling.(module.OutboxRecorder)
	}
	f.notify = ctx.Notify
	f.self = ""
	if ctx.Identity != nil {
		f.self = ctx.Identity.Pubkey()
	}
	f.now = ctx.Now
	// Seed the live graph from the persisted table right here, in
	// Provision, rather than from a worker: the composition root creates
	// an empty *social.FollowGraph each InitEngine, and the seed must be
	// complete before the first op answers — a Run worker races every
	// caller, Provision cannot (the engine boots before Handle is ever
	// reachable). Without it, a restart loses the graph half of the
	// state until the next add/remove rebuilds it: convergence's
	// audience coverage and the rendezvous module's coverage.get would
	// both see a day-zero graph over data the node actually holds.
	// Skipped, not fatal, when no store is configured: the module then
	// runs graph-only, exactly like every other module that degrades
	// without persistence rather than failing Provision.
	if f.follow != nil {
		if followers, err := f.follow.KnownFollowers(ctx); err != nil {
			// A seed read that fails outright is reported, not swallowed:
			// booting a day-zero graph over a table this node holds
			// would silently falsify every graph read. One unreadable
			// follower list, below, still only skips that list.
			return fmt.Errorf("follow: seed graph: %w", err)
		} else {
			for _, follower := range followers {
				followed, err := f.follow.List(ctx, follower)
				if err != nil {
					// One unreadable list must not block seeding the rest.
					continue
				}
				for _, pk := range followed {
					f.graph.Follow(follower, pk)
				}
			}
		}
	}
	if f.outbox != nil {
		if event, ok := f.CurrentEdition(); ok {
			raw, _ := json.Marshal(event)
			_ = f.outbox.RecordOutbox(ctx, string(raw))
		}
	}
	return nil
}

// Validate rejects a configuration that could never actually follow
// anyone, before boot completes.
func (f *Follow) Validate() error {
	if f.self == "" {
		return fmt.Errorf("follow: no identity configured")
	}
	if f.graph == nil {
		return fmt.Errorf("follow: no live graph (is %q registered?)", relay.HostID)
	}
	if f.follow == nil {
		return fmt.Errorf("follow: no store configured")
	}
	return nil
}

// AddRequest asks to follow one pubkey.
type AddRequest struct {
	Pubkey string `json:"pubkey"`
}

// AddResponse echoes the wire outcome.
type AddResponse struct {
	// Published is true when the new kind-3 edition was handed to the
	// publish path. The send itself is asynchronous (see handleAdd): a
	// relay-restricted host would otherwise make the op block for tens
	// of seconds, so the field now reports the enqueue, not the send's
	// outcome — the local commit already made the follow real either
	// way, and a failed send is healed by the next add/remove or a
	// restart, both of which republish the complete list.
	Published bool `json:"published"`
}

// RemoveRequest asks to unfollow one pubkey.
type RemoveRequest struct {
	Pubkey string `json:"pubkey"`
}

// RemoveResponse echoes the wire outcome, with Published carrying the
// same enqueue-not-send meaning as AddResponse's.
type RemoveResponse struct {
	Published bool `json:"published"`
}

// ListRequest asks for the caller's own followed set (self's list — the
// module follows on behalf of the local identity only, so there is no
// pubkey parameter to get wrong).
type ListRequest struct{}

// ListResponse carries the followed pubkeys, sorted for determinism.
type ListResponse struct {
	Pubkeys []string `json:"pubkeys"`
}

// PersonRequest asks for the public follow edges this node holds about
// one author. Both directions are local observations of NIP-02 lists,
// never a network-wide claim.
type PersonRequest struct {
	Pubkey string `json:"pubkey"`
}

// PersonResponse carries the author's followed accounts and known
// followers, sorted for deterministic rendering. Mutual connections are
// the intersection of the two lists and are derived by the caller.
type PersonResponse struct {
	Following []string `json:"following"`
	Followers []string `json:"followers"`
}

func (f *Follow) Operations() []module.Operation {
	return []module.Operation{
		module.Op("add", f.handleAdd),
		module.Op("remove", f.handleRemove),
		module.Op("list", f.handleList),
		module.Op("person", f.handlePerson),
	}
}

// handleAdd applies one new follow and republishes the whole list as a
// fresh kind-3 edition — that is the NIP-02 model: the list is the unit,
// so a single add is an add in our store and a full-list event on the
// wire. Local state (table + graph) is written before the publish, the
// same ordering post uses: our own
// record must be authoritative regardless of whether the send that
// follows succeeds.
//
// The publish runs in its own goroutine, not on the request path: a
// relay-restricted host makes the serial publish path take tens of
// seconds (one 10s WSS timeout per relay), which the caller's own
// timeout treats as a failed follow even though the local commit — the
// authoritative part — already happened. The edition is republished by
// the next add/remove anyway, so a send that fails here is only ever
// delayed, never lost; AddResponse.Published reports the enqueue, not
// the send.
func (f *Follow) handleAdd(ctx context.Context, req AddRequest) (AddResponse, error) {
	target, err := normalizePubkey(req.Pubkey)
	if err != nil {
		return AddResponse{}, err
	}
	// Self is not a followable target. The wire protocol would carry it
	// (a kind:3 listing your own key is just a weird list), but every
	// consumer is built on the assumption that follows are edges to
	// OTHER nodes — the pump's authors sub would double-read self, the
	// profile backfill would fetch itself twice, and the UI's follow
	// list would render the user's own hex as a stranger. A follow-self
	// request is a user error (a wrong paste — the profile screen's own
	// pubkey card copies the local key even on other users' profiles),
	// so it is refused as one rather than silently stored.
	if target == f.self {
		return AddResponse{}, fmt.Errorf("follow: cannot follow yourself")
	}
	// The lock covers read-merge-commit only: the publish below it
	// must not hold it, because a synchronous network (the test
	// FakeNetwork, an in-process relay) delivers our own edition right
	// back into ingestEdition, which takes the same lock.
	f.mu.Lock()
	followed := f.mergedFollowing(target, true)
	stamped, err := f.commit(ctx, followed)
	f.mu.Unlock()
	if err != nil {
		return AddResponse{}, err
	}
	// After the commit, not before it: a listener re-scoping the
	// ingestion pump reads the graph the commit above just rebuilt.
	f.fireFollowsChanged()
	f.publishEditionAsync(followed, stamped)
	return AddResponse{Published: true}, nil
}

// handleRemove drops one follow the same way handleAdd adds it: the list
// minus the target, committed locally, republished as one edition.
// Removing a pubkey that was never followed is not an error — the
// resulting list is the list the user asked for either way. The publish
// is off the request path for the same reason as handleAdd's.
func (f *Follow) handleRemove(ctx context.Context, req RemoveRequest) (RemoveResponse, error) {
	target, err := normalizePubkey(req.Pubkey)
	if err != nil {
		return RemoveResponse{}, err
	}
	f.mu.Lock()
	followed := f.mergedFollowing(target, false)
	stamped, err := f.commit(ctx, followed)
	f.mu.Unlock()
	if err != nil {
		return RemoveResponse{}, err
	}
	f.fireFollowsChanged()
	f.publishEditionAsync(followed, stamped)
	return RemoveResponse{Published: true}, nil
}

// publishEditionAsync signs and sends one follow-list edition off the
// request path. The list and its created_at are snapshotted by the
// caller (under the module lock, stamped by the same commit that wrote
// the table) before this runs, so a rapid add-add never publishes a
// stale list and a delayed goroutine never stamps an old edition with a
// newer timestamp than a later remove's — whichever edition lands on
// the wire last is the newest one, and any edition at all restores the
// full list (NIP-02's own convergence property: the event carries the
// complete set, so a lost older edition is fully superseded by the
// next publish).
func (f *Follow) publishEditionAsync(followed []string, createdAt int64) {
	go func() {
		// A fresh context, not the request's: the request ctx dies the
		// moment the op returns, but this send outlives it by design.
		f.publishEdition(context.Background(), followed, createdAt)
	}()
}

func (f *Follow) handleList(ctx context.Context, _ ListRequest) (ListResponse, error) {
	pubkeys := f.graph.Following(f.self)
	sort.Strings(pubkeys)
	if pubkeys == nil {
		pubkeys = []string{} // wire shape: always a JSON array
	}
	return ListResponse{Pubkeys: pubkeys}, nil
}

func (f *Follow) handlePerson(_ context.Context, req PersonRequest) (PersonResponse, error) {
	pubkey, err := normalizePubkey(req.Pubkey)
	if err != nil {
		return PersonResponse{}, err
	}
	following := f.graph.Following(pubkey)
	followers := f.graph.Followers(pubkey)
	sort.Strings(following)
	sort.Strings(followers)
	if following == nil {
		following = []string{}
	}
	if followers == nil {
		followers = []string{}
	}
	return PersonResponse{Following: following, Followers: followers}, nil
}

// mergedFollowing returns self's current followed set with target
// added (want=true) or removed (want=false) — the input to the next
// kind-3 edition.
func (f *Follow) mergedFollowing(target string, want bool) []string {
	followed := f.graph.Following(f.self)
	out := make([]string, 0, len(followed)+1)
	for _, pk := range followed {
		if pk == target && !want {
			continue
		}
		out = append(out, pk)
	}
	if want && !contains(out, target) {
		out = append(out, target)
	}
	return out
}

// commit writes the new list to both durable storage and the live
// graph. The timestamp is the module clock, bumped past whatever the
// store already holds for this follower so editions are STRICTLY
// increasing even within one wall second: two rapid add/remove calls
// publish their editions off the request path, and a receiver (or a
// relay) can hand them to ingestEdition in either order — with equal
// stamps the staleness guard cannot tell the newer list from the older
// one and a late-arriving stale edition silently unfollows whoever the
// newer list added. A same-second second commit is therefore stamped
// one second ahead of the first; NIP-02's created_at stays within a
// second of commit time, which is inside the skew every relay tolerates.
// The stamped timestamp is returned so the caller can carry it onto
// the wire edition's created_at — commit time, not send time (see
// publishEdition).
func (f *Follow) commit(ctx context.Context, followed []string) (int64, error) {
	stamped := f.now().Unix()
	if stored, err := f.follow.Version(ctx, f.self); err == nil && stamped <= stored {
		stamped = stored + 1
	}
	if err := f.follow.ReplaceAll(ctx, f.self, followed, stamped); err != nil {
		return 0, fmt.Errorf("follow: persist list: %w", err)
	}
	// The graph is a whole-set API: rebuild self's edges from the new
	// list rather than applying the single delta, so the graph can never
	// hold a splice of two editions even if the module crashed between
	// the two writes.
	for _, pk := range f.graph.Following(f.self) {
		if !contains(followed, pk) {
			f.graph.Unfollow(f.self, pk)
		}
	}
	for _, pk := range followed {
		f.graph.Follow(f.self, pk)
	}
	return stamped, nil
}

// publishEdition signs and publishes self's complete follow list as a
// kind-3 replaceable event. Best-effort by the same contract every
// publishing module here uses: a send failure is reported, not fatal —
// the local state already committed, and the next add/remove (or a
// restart) republishes the same list.
//
// createdAt is the commit-time timestamp the caller stamped, never a
// fresh f.now() read: the publish runs on its own goroutine, and a
// delayed goroutine reading the clock at send time could stamp an add's
// edition newer than a later remove's — re-opening, via ingest's
// timestamp guard, exactly the resurrection the guard exists to stop.
func (f *Follow) publishEdition(ctx context.Context, followed []string, createdAt int64) bool {
	evt, ok := f.buildEdition(followed, createdAt)
	if !ok {
		return false
	}
	if f.outbox != nil {
		raw, _ := json.Marshal(evt)
		// Account sync supplements, never replaces, the public NIP-02 edition.
		_ = f.outbox.RecordOutbox(ctx, string(raw))
	}
	return f.publish.Publish(ctx, *evt) == nil
}

// CurrentEdition builds the signed kind-3 event for self's current
// follow list, the redelivery state hook's input (relay-robustness
// ticket 06: re-seeding a wiped relay includes the follow list, which
// is replaceable and always "current"). The created_at is the stored
// edition's version, not a fresh clock read, so the re-push cannot
// outrank a newer commit. False when no signer or no stored list.
func (f *Follow) CurrentEdition() (nostr.Event, bool) {
	followed := f.graph.Following(f.self)
	if f.follow == nil {
		return nostr.Event{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	version, err := f.follow.Version(ctx, f.self)
	if err != nil || version == 0 {
		return nostr.Event{}, false
	}
	evt, ok := f.buildEdition(followed, version)
	if !ok {
		return nostr.Event{}, false
	}
	return *evt, true
}

// buildEdition signs the wire form of one follow-list edition: the
// complete followed set as p-tags, created_at = the commit's own
// stamp. False when no signer is configured.
func (f *Follow) buildEdition(followed []string, createdAt int64) (*nostr.Event, bool) {
	if f.signer == nil {
		return nil, false
	}
	evt := &nostr.Event{
		PubKey:    f.self,
		Kind:      KindFollow,
		CreatedAt: nostr.Timestamp(createdAt),
	}
	for _, pk := range followed {
		evt.Tags = append(evt.Tags, nostr.Tag{"p", pk})
	}
	if err := f.signer.Sign(evt); err != nil {
		return nil, false
	}
	return evt, true
}

// Subscriptions ingests everyone else's kind-3 editions into the graph
// and the table: the public half of the wire representation. Relay
// coverage over the follows this node cares about (whose lists to ask
// for) is convergence's own concern, not this module's.
func (f *Follow) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "follow-lists",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindFollow}}
			},
			Handle: f.ingestEdition,
		},
	}
}

// ingestEdition applies one party's kind-3 edition. Events from anyone
// are stored — the graph's reverse index (who follows me) is how relay
// coverage selects audience, and that needs other parties' lists, not
// just our own.
func (f *Follow) ingestEdition(ctx module.Context, evt *nostr.Event) error {
	// Our own editions echo back (a publish reaching a relay we are also
	// subscribed to), and they are always redundant: the local commit in
	// handleAdd/handleRemove wrote the same list with the same timestamp
	// *before* the publish left. Applying the echo anyway is not just
	// wasted work — with the publish now off the request path, a delayed
	// echo can land after a *later* local commit of a different list and
	// roll the graph back to the echoed (older) list within the same
	// second, where the timestamp guard cannot tell them apart. Self's
	// table row is never written by ingest, so self's list has exactly
	// one writer: the commit path.
	if evt.PubKey == f.self {
		return nil
	}
	createdAt := evt.CreatedAt.Time().Unix()
	// A stale edition (older than what the table already holds for this
	// follower) is dropped by ReplaceAll's own guard; the graph is
	// reconciled from the same input either way.
	var followed []string
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "p" {
			followed = append(followed, tag[1])
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.follow.ReplaceAll(ctx, evt.PubKey, followed, createdAt); err != nil {
		return fmt.Errorf("follow: ingest edition from %s: %w", evt.PubKey, err)
	}
	// Only apply the graph side when the edition actually won the
	// timestamp guard; otherwise a late replay would roll the reverse
	// index backwards too.
	stored, err := f.follow.Version(ctx, evt.PubKey)
	if err != nil {
		return fmt.Errorf("follow: read version for %s: %w", evt.PubKey, err)
	}
	if stored != createdAt {
		return nil
	}
	// The notification transition (the "we get no notification for
	// being followed" fix): the graph still holds the OLD follow set
	// here — the diff below has not run yet — so "was already
	// following self" is readable right now. Notify only on the
	// not-following → following edge: re-delivered editions of an
	// existing follower, and a follower re-listing self alongside
	// others, never re-alert. The graph seed at Provision reads the
	// persisted table, so a restart's first edition of an old follower
	// is already-known and stays quiet. Best-effort like every
	// notifier call: an emission failure never fails the ingest.
	if f.notify != nil && !contains(f.graph.Following(evt.PubKey), f.self) && contains(followed, f.self) {
		f.notifyFollowed(ctx, evt.PubKey)
	}
	for _, pk := range f.graph.Following(evt.PubKey) {
		if !contains(followed, pk) {
			f.graph.Unfollow(evt.PubKey, pk)
		}
	}
	for _, pk := range followed {
		f.graph.Follow(evt.PubKey, pk)
	}
	// The live refresh event rides the ingest — NOTIFICATION ONLY, no
	// listener fan-out (see notifyChanged): a remote edition changes
	// what other nodes' lists say (the map's second-hop people), never
	// self's edges, and the listeners' contract is self's-set changes.
	// Firing the fan-out here torn the pump down per ingested edition
	// (the discovery ring inside it never sampled long enough to
	// answer — the owner's "Discover hangs on Gathering posts"). The
	// graph above is committed before the fire — the invalidation's
	// refetch reads the post-commit state. (The echo of self's own
	// edition never reaches here: ingestEdition drops self-authored
	// events at the top.)
	f.notifyChanged()
	return nil
}

// notifyFollowed emits one follow.received alert: someone new declared
// interest in this node. The payload carries the follower's stored
// profile metadata when the nodes repo has it (the profile.updated
// precedent — the notification row renders the face, not a bare
// npub), and degrades to the bare pubkey when it doesn't.
func (f *Follow) notifyFollowed(ctx context.Context, follower string) {
	type followPayload struct {
		Pubkey       string `json:"pubkey"`
		Name         string `json:"name,omitempty"`
		AvatarURL    string `json:"avatarUrl,omitempty"`
		AvatarCID    string `json:"avatarCid,omitempty"`
		AvatarSHA256 string `json:"avatarSha256,omitempty"`
	}
	payload := followPayload{Pubkey: follower}
	if f.nodes != nil {
		if node, err := f.nodes.Get(ctx, follower); err == nil {
			payload.Name = node.Name
			payload.AvatarURL = node.AvatarURL
			payload.AvatarCID = node.AvatarCID
			payload.AvatarSHA256 = node.AvatarSHA256
		}
	}
	_ = f.notify.Notify(ctx, module.Notification{
		Type:    "follow.received",
		For:     f.self,
		Payload: payload,
	})
}

// normalizePubkey accepts the two spellings a user can paste — hex or
// npub (the same accept-both idiom identity.RestoreKey uses for nsec)
// — and returns the hex the graph and table key on. The follow modal
// asks for an npub; the wire has always been hex.
func normalizePubkey(pubkey string) (string, error) {
	if pubkey == "" {
		return "", fmt.Errorf("follow: pubkey is required")
	}
	if strings.HasPrefix(pubkey, "npub1") {
		_, decoded, err := nip19.Decode(pubkey)
		if err != nil {
			return "", fmt.Errorf("follow: invalid npub: %w", err)
		}
		hex, ok := decoded.(string)
		if !ok {
			return "", fmt.Errorf("follow: npub did not decode to a pubkey")
		}
		return hex, nil
	}
	return pubkey, nil
}

// contains is the tiny membership check the whole file leans on; the
// sets here never grow past a follow list, so a linear scan beats a map.
func contains(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}
