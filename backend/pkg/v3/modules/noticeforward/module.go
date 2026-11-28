// Package noticeforward drives the forwarder half of post-notice
// forwarding (notification-forwarding ticket 05): it is the pump-side
// trigger that turns the NoticeForwarder's claimable subjects into post
// notices.
//
// The wire-side machinery — the matcher, the acks, the claims, the notice
// emission itself — lives on network.NoticeForwarder, a network component
// fed by the Subscriber's want-observation seam. What a component cannot
// do is receive the pump's content stream: module.Subscription is the one
// shape the ingestion pump delivers to, so this module declares the three
// claimed-subject filters and hands each matched note to the forwarder's
// OnPost. The filters are evaluated live per event against the forwarder's
// current claim set, and their kinds (1 and 1111) are kinds the pump
// already stands REQs for — the authors leg rides the ordinary posts
// subscription (claimed authors are followed authors, the claim source's
// own rule), the comment leg rides the control REQ that already pulls
// every comment, and the tag/thread legs' tag constraints collapse into
// the untagged comment REQ the comment module already owns. So the module
// is wire-neutral by construction: it adds routing, not REQs — exactly
// the spec's "the forwarder's posts come through the ordinary pump".
//
// One honest boundary is recorded rather than hidden: a claimed thread's
// kind-1 replies from authors this node does not follow are not pulled by
// any wire leg (the pump's posts subscription is author-scoped and kind-1
// tag constraints never shape a REQ), so such replies reach the matcher
// only when their author is also claimed. Kind-1111 comments — this
// substrate's own reply kind — arrive regardless of authorship. Widening
// that is a wire-plan change (ticket 07's notice leg territory), not a
// matcher one.
package noticeforward

import (
	"context"
	"strings"
	"sync"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	v3relay "nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Host is this module's own narrow widening of the relayhost sibling
// (rendezvous.Host's shape, the subset a forwarder needs): the outbound
// path its emissions hand off to. Optional: a host without it leaves the
// module inert rather than failing boot — a node that cannot emit has no
// forwarder, and that is the honest answer, not an error. (The follow
// graph the pre-12 author-claim source read is gone with that source:
// ticket 12's owner correction cut it — a claimant does not need to
// follow the people it serves.)
type Host interface {
	Queue() *network.DeliveryQueue
	// Follows is the servability signal's second input (ticket 12): the
	// followed pubkeys answer servability at want time, before any post
	// of a never-posted subject could be observed on the serve-read.
	// Nil keeps the observed-only source.
	Follows() *social.FollowGraph
}

// noticeObservedBound caps the observed-authors set — the serve-read's
// claim source (ticket 12) — at the same scale the want matcher's bound
// answers for: beyond it the set is not memory this node agreed to spend
// on authors nobody asked about, and the oldest observation is the one
// whose claim relationship has had the longest to prove itself again.
const noticeObservedBound = 4096

// noticeInterestsSource is the retention sibling's narrow seam: the node's
// active notice-scope subscriptions, which are the tag and thread halves
// of the claimable set (an author claim needs content coverage — the
// follow graph above; a thread claim needs the replies the ordinary
// comment leg already delivers, which is what a thread subscription
// declares interest in). Optional: a host without the retention sibling
// claims authors only, which is the degraded-but-working shape.
type noticeInterestsSource interface {
	NoticeInterests(ctx context.Context) ([]network.SubscriptionWant, error)
}

// Module is the v3 module.
type Module struct {
	mu   sync.Mutex
	fwd  *network.NoticeForwarder
	self string

	// observedAuthors (ticket 12) is the serve-read's claim source: the
	// pubkeys this node has actually seen post on the content that
	// reaches it — the serve-read firehose over its inbox relays above
	// all. The owner's correction cut the follows-based source as the
	// ROUTING requirement (a claimant does not need to follow the people
	// it serves — it needs to hold the relays where their content
	// arrives, and the wants reach it through those same relays). The
	// follow graph stays as a SERVABILITY signal alongside the
	// observations, because the observations are post-hoc: a want for a
	// subject that has never posted arrives before any post could be
	// observed, and the follow edge is the intent-to-read evidence that
	// answers servability at that moment. Bounded at
	// noticeObservedBound recent authors (FIFO: the oldest observation
	// evicts), so a long serve-read session cannot grow the set without
	// bound; an evicted author's claim retracts at the next reconcile.
	// Guarded by observedMu.
	observedMu      sync.Mutex
	observedAuthors map[string]struct{}
	observedOrder   []string
	// follows is the servability signal's second input: the follow
	// graph's followed pubkeys, read at claim-source time. Nil without a
	// host that carries the graph.
	follows *social.FollowGraph
}

func (*Module) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "noticeforward",
		New: func() module.Module { return &Module{} },
	}
}

func init() { module.Register(&Module{}) }

var (
	_ module.Provisioner = (*Module)(nil)
	_ module.Subscriber  = (*Module)(nil)
)

// Provision builds the forwarder fresh — the engine may re-Provision on
// identity change, so the old instance is dropped, not mutated, and every
// seam holder (the Subscriber's observer seam reaches the forwarder
// through this module, never through a captured pointer) keeps working
// across the rebuild. The observed-authors set resets with the identity:
// observations are this identity's own content stream, and a fresh
// account's claimable set starts empty rather than inheriting the last
// one's. The claim source closure reads it live (in-memory), so the want
// path's dirty-flag reconcile always sees the current set.
func (m *Module) Provision(ctx module.Context) error {
	m.mu.Lock()
	m.fwd = nil
	m.mu.Unlock()
	m.self = ""
	m.observedMu.Lock()
	m.observedAuthors = make(map[string]struct{})
	m.observedOrder = nil
	m.observedMu.Unlock()
	if ctx.Identity != nil {
		m.self = ctx.Identity.Pubkey()
	}
	var host Host
	if anyMod, err := ctx.Module(v3relay.HostID); err == nil {
		host, _ = anyMod.(Host)
	}
	if host == nil || host.Queue() == nil || m.self == "" {
		return nil // no outbound path or no identity: inert module, honestly
	}
	var interests noticeInterestsSource
	if anyMod, err := ctx.Module("retention"); err == nil {
		interests, _ = anyMod.(noticeInterestsSource)
	}
	self := m.self
	fwd := network.NewNoticeForwarder(
		social.Contact{Node: social.NewNode(self, "")},
		host.Queue(),
	)
	fwd.Signer = ctx.Identity
	fwd.SetClaimSource(func() ([]network.NoticeSubject, error) {
		return claimableSubjects(m.observedAuthorsList(), interests, host.Follows(), self)
	})
	fwd.RefreshClaims() // the boot-time snapshot: hooks refresh it from here on
	m.mu.Lock()
	m.fwd = fwd
	m.mu.Unlock()
	return nil
}

// claimableSubjects resolves what this node could serve notices for:
// the authors its serve-read has actually observed posting (the owner
// correction's routing-free source), the authors its follow graph says
// it reads (the servability signal that answers a want for a subject
// that has never posted — the observations are post-hoc, the follow
// edge is intent-to-read evidence available at want time), the tags it
// holds exact-tag content interests in (the tags REQ leg pulls those
// posts), and the threads it holds thread notice subscriptions in (the
// control REQ already delivers every comment, claimed thread or not).
// Tag values are lowercased to the same normalization Note.Tags wears,
// so a claim and a post's tag can never disagree about case.
func claimableSubjects(observed []string, interests noticeInterestsSource, follows *social.FollowGraph, self string) ([]network.NoticeSubject, error) {
	out := make([]network.NoticeSubject, 0, 8)
	seen := map[string]struct{}{}
	addAuthor := func(pk string) {
		if pk == "" || pk == self {
			return
		}
		if _, dup := seen[pk]; dup {
			return
		}
		seen[pk] = struct{}{}
		out = append(out, network.NoticeSubject{Type: network.ClaimSubjectAuthor, ID: pk})
	}
	for _, pk := range observed {
		addAuthor(pk)
	}
	if follows != nil {
		for _, pk := range follows.Following(self) {
			addAuthor(pk)
		}
	}
	if interests != nil {
		rows, err := interests.NoticeInterests(context.Background())
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			switch row.Kind {
			case network.NoticeScopeTag:
				if value := strings.ToLower(strings.TrimSpace(row.Value)); value != "" {
					out = append(out, network.NoticeSubject{Type: network.ClaimSubjectTag, ID: value})
				}
			case network.NoticeScopeThread:
				if value := strings.TrimSpace(row.Value); value != "" {
					out = append(out, network.NoticeSubject{Type: network.ClaimSubjectThread, ID: value})
				}
			}
		}
	}
	return out, nil
}

// observedAuthorsList snapshots the observed set for the claim source.
// Oldest-first order (the eviction order) keeps the claimable list
// deterministic across refreshes.
func (m *Module) observedAuthorsList() []string {
	m.observedMu.Lock()
	defer m.observedMu.Unlock()
	out := make([]string, 0, len(m.observedOrder))
	out = append(out, m.observedOrder...)
	return out
}

// ObserveServeRead records one serve-read observation at the pipeline
// boundary - BEFORE the event reaches the engine's module dispatch. The
// post module's Save runs in the same dispatch as this module's
// serve-read handler, and the dispatch order is the engine's map
// iteration order: when the Save fired first, the admission plane did
// not yet know the author, refused the row, and the funnel's replay
// dedup made that first refusal permanent. Observing here guarantees
// the admission plane knows the author before the first Save.
func (m *Module) ObserveServeRead(author string) {
	if m.observeAuthor(author) {
		if f := m.Forwarder(); f != nil {
			f.MarkClaimsDirty()
		}
	}
}

// ObservedAuthorsList is the exported snapshot of the serve-read's
// claim source: the composition root hands it to the retention's
// admission plane, where the observed authors are the serving plane's
// spare tier - the content this node volunteered to hold is admitted
// outside the reader-interest scopes.
func (m *Module) ObservedAuthorsList() []string {
	return m.observedAuthorsList()
}

// observeAuthor records one serve-read observation, returning whether it
// was NEW — the caller marks the forwarder's snapshot dirty for the
// want path's reconcile. Evicts the oldest author when the set is full.
func (m *Module) observeAuthor(author string) bool {
	if author == "" || author == m.self {
		return false
	}
	m.observedMu.Lock()
	defer m.observedMu.Unlock()
	if _, seen := m.observedAuthors[author]; seen {
		return false
	}
	if len(m.observedOrder) >= noticeObservedBound {
		oldest := m.observedOrder[0]
		m.observedOrder = m.observedOrder[1:]
		delete(m.observedAuthors, oldest)
	}
	m.observedAuthors[author] = struct{}{}
	m.observedOrder = append(m.observedOrder, author)
	return true
}

// Subscriptions declares the three claimed-subject post legs plus the
// serve-read firehose (ticket 12). Every claimed-subject filter reads the
// forwarder's live claim set at evaluation time — the pump
// re-evaluates per event, so a claim published mid-session routes the next
// matching post without waiting for a replan — and every empty leg
// degrades to a filter that can match nothing, never to an unconstrained
// one. The serve-read leg is the one kinds-only leg: it observes, it does
// not route into the matcher.
func (m *Module) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "claimed-author-posts",
			Filter: func(module.Context) nostr.Filter {
				authors := []string{network.NoMatchToken}
				if f := m.Forwarder(); f != nil {
					authors = f.ClaimedAuthors()
				}
				return nostr.Filter{Kinds: []int{network.KindTextNote, network.KindComment}, Authors: authors}
			},
			Handle: m.handlePost,
		},
		{
			Name: "claimed-tag-posts",
			Filter: func(module.Context) nostr.Filter {
				tags := []string{network.NoMatchToken}
				if f := m.Forwarder(); f != nil {
					tags = f.ClaimedTags()
				}
				return nostr.Filter{Kinds: []int{network.KindTextNote, network.KindComment}, Tags: nostr.TagMap{"t": tags}}
			},
			Handle: m.handlePost,
		},
		{
			// The serve-read leg (ticket 12): the forwarder's volunteered
			// firehose. The filter is kinds-only — no authors, no tags —
			// because the leg's whole point is author-free content
			// reading: whoever posts on the relays this node's NIP-65
			// inbox list names lands here and grows the observed-authors
			// set the claim source reads. The matching pump leg is the
			// ServeRead REQ (startSimPump/startEventPump), planned onto
			// self's own inbox relays and gated on the forwarder's
			// existence; this module leg is the per-event routing the
			// wire leg feeds. The engine's union impact is nil: kinds 1
			// and 1111 already ride the posts and control legs, so this
			// adds routing, not REQ kinds.
			Name: "serve-read-firehose",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindTextNote, network.KindComment}}
			},
			Handle: m.handleServeRead,
		},
		{
			Name: "claimed-thread-replies",
			Filter: func(module.Context) nostr.Filter {
				roots := []string{network.NoMatchToken}
				if f := m.Forwarder(); f != nil {
					roots = f.ClaimedThreadRoots()
				}
				// NIP-22's uppercase E names the thread root — the letter
				// a kind-1111 reply carries for the thread it replies
				// into. A kind-1 NIP-10 reply reaches the matcher through
				// the author leg instead (its root is derived from the
				// root marker there); its lowercase e tag names the
				// parent, not the thread, so matching it here would catch
				// replies to any in-thread parent and miss deep replies
				// at once.
				return nostr.Filter{Kinds: []int{network.KindTextNote, network.KindComment}, Tags: nostr.TagMap{"E": roots}}
			},
			Handle: m.handlePost,
		},
	}
}

// handlePost hands one pump-delivered note to the forwarder's matcher.
// Malformed events are not this module's error to log: NoteFromEvent
// normalizes anything, and OnPost's own subject gate drops what nothing
// claims.
func (m *Module) handlePost(_ module.Context, evt *nostr.Event) error {
	f := m.Forwarder()
	if f == nil {
		return nil
	}
	f.OnPost(network.NoteFromEvent(*evt))
	return nil
}

// handleServeRead records one note's author into the observed-authors set
// (ticket 12) — the claim source the forwarder's want path reconciles
// against. Nothing routes into the matcher here: a note whose author is
// already claimed reaches OnPost through the claimed-subject legs above,
// and a note whose author is only observed grows the capability set
// without announcing anything. A NEW observation marks the forwarder's
// snapshot dirty; the reconcile happens on the want path, never here — a
// snapshot rebuild per observed note would replan the pump per note.
func (m *Module) handleServeRead(_ module.Context, evt *nostr.Event) error {
	f := m.Forwarder()
	if f == nil {
		return nil
	}
	if m.observeAuthor(evt.PubKey) {
		f.MarkClaimsDirty()
	}
	return nil
}

// Forwarder returns the live forwarder this module drives — the handle
// the composition root wires the Subscriber's want-observation seam
// through. Nil before Provision succeeds (an inert module), and nil after
// a failed re-Provision, so callers must nil-check rather than capture.
func (m *Module) Forwarder() *network.NoticeForwarder {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fwd
}

// ObserveNoticeWant implements network.NoticeWantObserver by delegating
// to the live forwarder — the indirection is the point: the Subscriber's
// seam is registered once at composition time with the module, so an
// engine-side re-Provision (identity restore) swaps the forwarder under
// it instead of leaving the seam aimed at a dropped instance.
func (m *Module) ObserveNoticeWant(want network.WantList) {
	if f := m.Forwarder(); f != nil {
		f.ObserveNoticeWant(want)
	}
}

// RefreshClaims re-reads the claimable set through the live forwarder —
// the composition root's follow/interest hooks call this, nil-safe the
// same way the observer seam is.
func (m *Module) RefreshClaims() {
	if f := m.Forwarder(); f != nil {
		f.RefreshClaims()
	}
}
