package rendezvous

// Own NIP-65 relay-list publication (relays-as-trackers ticket 01).
//
// The module has always been the read half of kind-10002: ingestRelayList
// parses every peer's list into nodeRelays and the view, coverage.get reads
// it, convergence plans against it. Nothing ever published our own, so the
// directory was one-way free-riding — our posts reach relays (Publish's
// plan, pins and bootstrap seeds both), while no peer can learn that they
// live there. Two consequences the spec names: a fulfiller answering "where
// is X" (ticket 02) has nothing to refer to for us, and network-map-v2's
// cold corner (relay.go's GetPublishRelays comment) stays cold for a fresh
// identity because our own OutboxRelays(self) is empty — the view's self
// entry has exactly one writer, the local relay config, and until this file
// that writer never wrote.
//
// What we advertise is the pin set plus what the automatic migration
// earned (relays-as-trackers ticket 04): a promoted fallback relay joins
// the edition once it proved itself — three successful uses inside ten
// minutes, at most two automatic slots — and a relay the migration demoted
// leaves the edition for its window while staying pinned and dialable.
// The user's verdicts still outrank both: a disabled relay is never
// advertised from any source, and only the user's pin makes a relay
// permanent. The bootstrap seeds are RelayTemp — "opportunistic /
// discovery only", other operators' boxes that convergence may drop — and
// advertising them as ours would sell a retention promise we do not make.
// A node with no pins and no promotions therefore publishes nothing, the
// honest answer to "which relays are yours", and ticket 02 refers from
// SeenOn provenance instead.
//
// The wire shape stays NIP-65-plain on purpose: empty content, relays in
// r tags, every tag carrying a read or write marker (relayListRoleForType
// explains why an unclassified pin claims the write role rather than the
// NIP-65 unmarked "both"). Our coordination kinds carry JSON in content; this one
// does not, because any standard client must be able to read it — and
// because ingestRelayList reads tags only, builder and parser are the same
// shape by construction (parseRelayListTags is shared, and
// relaylist_publish_test.go round-trips through it).

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// RelayListPublishDebounce is how long a burst of relay-set changes is
// coalesced before one kind-10002 goes out. The relay module fires
// OnPinsChanged on every successful add and remove, and a user tidying
// five relays is five signals for one list — without coalescing, editing
// relay settings is a publish storm (doctrine 3 of the spec). Like
// WatermarkCadence and Rating's TrustShareDebounce this is a package-level
// var, never mutated in production, so a test can shrink it before the
// engine is constructed and Run's single read stays race-free.
var RelayListPublishDebounce = 5 * time.Minute

// RelayListReconcileCadence is how often the leg re-reads the effective set
// and compares it against what is already queued, publishing only on a
// difference. It exists because relay.OnPinsChanged — the only signal this
// module is offered — misses two of the three ways the set changes. It does
// fire on add, remove and set_enabled (relay.go:682 fires there too); what it
// cannot report is **relay.set_type**, which flips a relay's read/write role
// with no fire at all, and **an add whose dial failed**, because handleAdd
// returns at relay.go:586 before its fire at :594 — so a relay added while
// the user is offline is persisted, pinned, and never announced. Watching the
// one signal the host gives would leave the published list a generation
// behind on both. The reconcile pass costs one store read and
// one string compare per cadence, and emits nothing when nothing changed,
// so it adds no traffic to satisfy a correctness rule. Same
// test-shrinkable-var rule as the debounce.
var RelayListReconcileCadence = 15 * time.Minute

// coldstartSweepAuthorCap bounds the coldstart relay-list sweep's
// author list per reconcile tick: the most recently observed
// unknown-list peers win, and the rest wait for the next tick. A busy
// shared relay introduces strangers faster than one query should name
// them all.
const coldstartSweepAuthorCap = 64

// RelayListPublishResponse reports one publish attempt.
type RelayListPublishResponse struct {
	// Published is true when a signed edition entered the delivery queue.
	// A false here is not a failure: it means the effective set matches
	// what is already queued (the dedupe), and the op answers "nothing to
	// do" rather than pretending to publish.
	Published bool `json:"published"`
	// Relays are the URLs the current edition advertises, URL-ordered —
	// empty when nothing is advertised.
	Relays []string `json:"relays"`
}

// ownAdvertisedRelays reads the effective set this node advertises: every
// persisted pin, minus every relay the user switched off (either store
// verdict — the row's own flag, or the view's, since a disable for a relay
// pinned in this session has not necessarily been written back to the row
// we just read), minus anything that fails the same URL validity test our
// own ingest applies. Role comes from the user's classification, with the
// one deviation relayListRoleForType documents: a relay they never
// classified advertises as write rather than as NIP-65's unmarked "both".
//
// The read is the persisted table rather than the view's pinned set on
// purpose: Provision canonicalises and heals stored URLs before pinning,
// so the table is the one copy that is both durable and already repaired,
// and a relay pinned in the view whose row failed validation must not be
// advertised from a URL the dialer will refuse.
func (r *Rendezvous) ownAdvertisedRelays(ctx context.Context) ([]repository.AdvertisedRelay, error) {
	if r.relayRepo == nil {
		return nil, nil // a store-less host owns no relay rows to advertise
	}
	rows, err := r.relayRepo.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("rendezvous: read own relay set: %w", err)
	}
	// The view's own inbox relays join the repo rows: the relay-added
	// served hubs (a forwarder's NIP-65 inbox entries) live in the view
	// via syncOwnRelayListView, but the relayRepo's List can lag the
	// relay-adds under churn (the static-overlay study's repoRows=1
	// fingerprint). The union ensures the edition always includes every
	// hub this node actually listens on, which is what NIP-65 promises.
	if r.view != nil {
		for _, inboxRelay := range r.view.InboxRelays(r.self) {
			found := false
			for _, row := range rows {
				if nostr.NormalizeURL(row.URL) == inboxRelay.ID {
					found = true
					break
				}
			}
			if !found {
				rows = append(rows, repository.RelayConfig{
					URL:       inboxRelay.ID,
					RelayType: network.RelayInbox,
				})
			}
		}
	}
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		desc := make([]string, 0, len(rows))
		for _, row := range rows {
			desc = append(desc, fmt.Sprintf("%s(type=%d disabled=%v)", row.URL, row.RelayType, row.UserDisabled))
		}
		log.Printf("advertised-trace: self=%.8s repoRows=%d %v", r.self[:8], len(rows), desc)
	}
	// One entry per normalised URL, whatever the table holds. NIP-65 wants
	// one r tag per relay, and two rows differing only by a trailing slash
	// or a query normalise to the same relay — the dedupe is on the key we
	// actually emit, so a first-wins collapse cannot leave two spellings of
	// one relay in one edition.
	advertised := make([]repository.AdvertisedRelay, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.UserDisabled {
			continue
		}
		if r.view != nil && r.view.IsUserDisabled(row.URL) {
			continue
		}
		if !nostr.IsValidRelayURL(row.URL) {
			continue // same rule ingestRelayList applies to a peer's tag
		}
		id := nostr.NormalizeURL(row.URL)
		if _, dup := seen[id]; dup {
			continue
		}
		// The automatic migration's demotion (relays-as-trackers ticket
		// 04): a relay inside its deprioritization window leaves the
		// edition — the replacement is stable, the old route stays pinned
		// and dialable, and the rollback rule restores it if the
		// replacement fails while it still answers.
		if r.view != nil && r.view.IsDemoted(id) {
			continue
		}
		seen[id] = struct{}{}
		advertised = append(advertised, repository.AdvertisedRelay{
			RelayID: id,
			Role:    relayListRoleForType(row.RelayType),
		})
	}
	// The stable-automatic promotions (relays-as-trackers ticket 04): the
	// fallback relays that earned their three uses, capped by the budget
	// the failover service already applies, each under the role the node
	// actually uses it for. The user's verdicts apply to them like to any
	// other source.
	if r.automaticRelays != nil {
		for _, route := range r.automaticRelays(ctx) {
			if _, dup := seen[route.RelayID]; dup {
				continue
			}
			if r.view != nil && r.view.IsUserDisabled(route.RelayID) {
				continue
			}
			if !nostr.IsValidRelayURL(route.RelayID) {
				continue
			}
			if r.view != nil && r.view.IsDemoted(route.RelayID) {
				continue
			}
			seen[route.RelayID] = struct{}{}
			advertised = append(advertised, repository.AdvertisedRelay{
				RelayID: route.RelayID,
				Role:    automaticRoleFor(route.Role),
			})
		}
	}
	// The day-zero fallback: a node that owns no relay of its own still
	// reads and writes the bootstrap seeds - the publish fallback and the
	// request fallback both route through them - and a kind:10002 that
	// says nothing while the node actively lives on the fleet is a lie by
	// omission (the copy rule: the list is the network-facing claim about
	// where we can be reached). When the composed set is empty, the
	// edition advertises the enabled seeds, unmarked (NIP-65's "both" -
	// the honest claim for a relay we read and may yet write through).
	// The user's first own pin changes the effective set, and the
	// reconcile's publish-on-difference drops the seeds again; the view's
	// own relay list is deliberately NOT seeded with them (unmarked maps
	// to RelayUnknown in seedOwnRelayList), because the serve-read gate
	// treats self's own inbox list as firehose territory and the fleet
	// must never become one.
	if len(advertised) == 0 && r.view != nil {
		for _, seed := range network.DefaultBootstrapRelays {
			if r.view.IsUserDisabled(seed.ID) {
				continue // the user's off verdict turns the fallback off everywhere
			}
			if !nostr.IsValidRelayURL(seed.ID) {
				continue
			}
			seen[seed.ID] = struct{}{}
			advertised = append(advertised, repository.AdvertisedRelay{
				RelayID: seed.ID,
				Role:    "",
			})
		}
	}
	sort.Slice(advertised, func(i, j int) bool { return advertised[i].RelayID < advertised[j].RelayID })
	return advertised, nil
}

// SetAutomaticRelays installs the stable-automatic advertisement source
// (relays-as-trackers ticket 04): the failover service's promoted set,
// re-read on every edition build so a promotion or a rollback is one
// publish away. nil keeps the pin-set-only edition.
func (r *Rendezvous) SetAutomaticRelays(fn func(ctx context.Context) []network.StableRoute) {
	r.relayListMu.Lock()
	r.automaticRelays = fn
	r.relayListMu.Unlock()
}

// automaticRoleFor maps the failover service's actually-used role onto the
// NIP-65 marker: outbox and inbox pass through; a relay with no directional
// evidence advertises unmarked — NIP-65's "both", the honest claim for a
// relay we read and may yet write through.
func automaticRoleFor(t network.RelayType) repository.RelayListRole {
	switch t {
	case network.RelayOutbox:
		return repository.RelayListRoleOutbox
	case network.RelayInbox:
		return repository.RelayListRoleInbox
	default:
		return ""
	}
}

// AdvertisedRelayIDs is the effective advertised set as bare URLs,
// URL-ordered — the composition root's migration rule input and the
// diagnostics read.
func (r *Rendezvous) AdvertisedRelayIDs(ctx context.Context) []string {
	relays, err := r.ownAdvertisedRelays(ctx)
	if err != nil {
		return nil
	}
	urls := make([]string, 0, len(relays))
	for _, relay := range relays {
		urls = append(urls, relay.RelayID)
	}
	return urls
}

// relayListRoleForType maps the user's own classification onto the NIP-65
// role we advertise. inbox and outbox are the user's words, passed through.
// An unclassified ("general") pin advertises as OUTBOX, not as unmarked,
// for two reasons that point the same way:
//
//   - it is what this node actually does with the relay. GetPublishRelays
//     adds every pin to every note's write plan, so "I write here" is a
//     true statement about a pin whatever its classification says, while
//     "I only read here" is not; and
//   - the network layer has no "both" bucket — relayListRoleToRelayType
//     degrades an unmarked entry to RelayUnknown, so emitting no marker
//     would leave a peer's OutboxRelays(us) empty and their historical
//     planner unable to name the relay our archive lives on. The NIP-65
//     no-marker default and this tree's own type model disagree, and the
//     marker is where the disagreement gets resolved in our client's
//     favour.
//
// The user who did classify a relay as inbox is not overridden: that is a
// deliberate "read here, don't send me someone else's content".
//
// What the default branch covers, checked rather than assumed: relay.add's
// parseType accepts general|inbox|outbox and maps general (and an omitted
// type) to RelayUnknown, so an unclassified pin is the ordinary case a
// default branch exists for; a RelayTemp row cannot be created by anything
// in this tree — parseType rejects "temp", and the temp relays that do exist
// are the in-memory bootstrap seeds, never rows in the relay table — but a
// hand-set row would land here, and outbox is the right answer for it too,
// because the view entry's type decides whether OutboxRelays(us) names the
// relay at all: relayListRoleToRelayType fixes that type, and both
// GetHistoricalRelays (which drops RelayTemp entries outright) and
// GetOptimalRelays' GraphScoped leg build "where my own archive lives" from
// an outbox-typed list.
func relayListRoleForType(t network.RelayType) repository.RelayListRole {
	switch t {
	case network.RelayInbox:
		return repository.RelayListRoleInbox
	default: // RelayOutbox, RelayUnknown, and any type added later
		return repository.RelayListRoleOutbox
	}
}

// relayListRTags renders the set as NIP-65 r tags: one per relay, the
// read/write marker only where the role says less than "both" (an
// unmarked r tag IS "both" on the wire, so emitting one would be a second
// spelling of the same fact).
//
// The unmarked branch is not reachable from today's builder —
// relayListRoleForType maps every RelayType onto inbox or outbox — but it
// is spelled out rather than left to a missing case, because the failure
// mode of a switch that forgets a role is a silently dropped tag, i.e. a
// relay we own and do not advertise.
func relayListRTags(relays []repository.AdvertisedRelay) nostr.Tags {
	tags := make(nostr.Tags, 0, len(relays))
	for _, relay := range relays {
		switch relay.Role {
		case repository.RelayListRoleInbox:
			tags = append(tags, nostr.Tag{"r", relay.RelayID, "read"})
		case repository.RelayListRoleOutbox:
			tags = append(tags, nostr.Tag{"r", relay.RelayID, "write"})
		default:
			tags = append(tags, nostr.Tag{"r", relay.RelayID})
		}
	}
	return tags
}

// parseRelayListTags is ingestRelayList's tag walk, extracted so the
// builder above and the parser below cannot drift: the ticket's
// conformance check is builder → this function → the input set, which only
// means something if production ingest runs the same code.
func parseRelayListTags(tags nostr.Tags) []repository.AdvertisedRelay {
	relays := make([]repository.AdvertisedRelay, 0, len(tags))
	for _, tag := range tags {
		if len(tag) < 2 || tag[0] != "r" {
			continue
		}
		url := tag[1]
		if !nostr.IsValidRelayURL(url) {
			continue
		}
		url = nostr.NormalizeURL(url)
		role := repository.RelayListRoleBoth
		if len(tag) >= 3 {
			switch tag[2] {
			case "read":
				role = repository.RelayListRoleInbox
			case "write":
				role = repository.RelayListRoleOutbox
			}
		}
		relays = append(relays, repository.AdvertisedRelay{RelayID: url, Role: role})
	}
	return relays
}

// relayListBody is the canonical string of a set — what the dedupe
// compares. Role travels with the URL because a set whose only change is
// "this relay is now write-only" IS a change the network must learn.
func relayListBody(relays []repository.AdvertisedRelay) string {
	parts := make([]string, 0, len(relays))
	for _, relay := range relays {
		parts = append(parts, string(relay.Role)+"|"+relay.RelayID)
	}
	return strings.Join(parts, ";")
}

// buildOwnRelayList reads the effective set and signs the current edition
// — the shared body of the publish op, Run's debounce leg, and the
// redelivery state hook (which re-pushes it beside the profile, follow
// list and watermark, the same replaceable-state reasoning: the builder
// signs the *current* edition, so a re-push always carries
// freshest-or-equal content to whatever a wiped relay lost).
//
// An empty set signs nothing unless a non-empty edition was already
// queued, in which case the empty edition is that list's revocation:
// peers' ingest applies our list as a guarded whole replacement, so the
// only way to stop them referring a departed relay is to say so. A first
// generation with no pins stays silent instead — silence and revocation
// look the same on the wire and mean different things.
func (r *Rendezvous) buildOwnRelayList(ctx context.Context) ([]repository.AdvertisedRelay, network.Note, error) {
	if r.self == "" {
		return nil, network.Note{}, fmt.Errorf("rendezvous: no identity configured")
	}
	if r.signer == nil {
		return nil, network.Note{}, fmt.Errorf("rendezvous: no signer configured")
	}
	relays, err := r.ownAdvertisedRelays(ctx)
	if err != nil {
		return nil, network.Note{}, err
	}
	queued := r.queuedRelayListBody()
	if len(relays) == 0 && queued == "" {
		return relays, network.Note{}, fmt.Errorf("rendezvous: no pinned relays to advertise")
	}

	at := time.Now()
	evt := nostr.Event{
		PubKey:    r.self,
		Kind:      KindRelayList,
		Content:   "", // NIP-65: the relays are the r tags, not the content
		CreatedAt: nostr.Timestamp(at.Unix()),
		Tags:      relayListRTags(relays),
	}
	if err := r.signer.Sign(&evt); err != nil {
		return relays, network.Note{}, fmt.Errorf("rendezvous: sign relay list: %w", err)
	}
	// Signed events are re-marshaled into Raw rather than copied from the
	// wire: a nostr event's signature is over its structured fields, so
	// re-marshaled bytes verify identically (network.Watermark's own
	// SignedNote rule, which wssConn.Publish depends on — it refuses a
	// Raw-less note and would otherwise drop this event silently).
	raw, err := json.Marshal(evt)
	if err != nil {
		return relays, network.Note{}, fmt.Errorf("rendezvous: marshal relay list: %w", err)
	}
	note := network.Note{
		ID:        evt.ID,
		Author:    social.Contact{Node: social.NewNode(r.self, "")},
		Kind:      KindRelayList,
		Timestamp: at,
		Raw:       raw,
	}
	return relays, note, nil
}

// CurrentRelayList is the redelivery hook's shape (CurrentWatermark's
// convention, including the bool instead of an error: a node with nothing
// to advertise has no list to re-push, which is not an error worth a log
// line every time a relay gets wiped).
func (r *Rendezvous) CurrentRelayList(ctx context.Context) (network.Note, bool) {
	_, note, err := r.buildOwnRelayList(ctx)
	if err != nil {
		return network.Note{}, false
	}
	return note, true
}

// handleRelayListPublish answers relayList.publish: the local decision on
// this goroutine, the socket work on another. The split is the one every
// publishing op here gives — the delivery queue's immediate attempt runs on
// its caller's goroutine, and a relay-restricted host would blow the request
// timeout after the local decision was already made — and it is why the
// staging half below returns a note instead of sending one.
func (r *Rendezvous) handleRelayListPublish(ctx context.Context, _ struct{}) (RelayListPublishResponse, error) {
	relays, note, queued, err := r.stageRelayList(ctx, false)
	if err != nil {
		return RelayListPublishResponse{}, err
	}
	if queued {
		go r.queue.Enqueue(note)
	}
	return RelayListPublishResponse{Published: queued, Relays: relayListURLs(relays)}, nil
}

// stageRelayList is the whole local decision the op and Run's leg share —
// build, dedupe against the edition already queued, record, persist our own
// list — and it touches no socket, which is what lets the two callers enqueue
// where each can afford to. The false-with-no-error return is the dedupe
// firing, which the op reports as Published: false.
//
// Dedupe is deliberately on *queued* content, not delivered: the delivery
// queue retries a failed publish on its own until MaxRetries/MaxAge, so a
// set the queue is still trying to deliver is a set already in flight, and
// re-signing it would only add an edition with a newer timestamp.
//
// The record is process memory, deliberately: the alternative — persisting
// what we last advertised and seeding the dedupe from it at boot — would
// trade a self-healing property for a marginal one. An in-memory record makes
// every boot republish a non-empty set, which is what quietly repairs a
// deleted edition on a relay that forgot us (the healer's re-push covers the
// wiped-relay case; this covers everything else) and what makes a
// staged-but-never-delivered edition retry itself at the next start. A
// persisted record would suppress all three, and its only gain is that a
// revocation could cross a restart — which matters only for a user with zero
// pins, whose stale peer entry costs a reader one failed query and is
// replaced wholesale by the next list they ever publish.
func (r *Rendezvous) stageRelayList(ctx context.Context, force bool) ([]repository.AdvertisedRelay, network.Note, bool, error) {
	if r.queue == nil { // Validate rejects this engine shape; check before recording anything
		return nil, network.Note{}, false, fmt.Errorf("rendezvous: no delivery queue configured")
	}
	relays, note, err := r.buildOwnRelayList(ctx)
	if err != nil {
		return nil, network.Note{}, false, err
	}
	// force is the audience flip's override (RelayListAudienceChanged):
	// the body is unchanged, but a new ear needs this edition, so the
	// dedupe record is written rather than consulted.
	if !force && !r.markRelayListQueued(relayListBody(relays)) {
		return relays, network.Note{}, false, nil
	}
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		urls := make([]string, 0, len(relays))
		for _, advertised := range relays {
			urls = append(urls, fmt.Sprintf("%s(%s)", advertised.RelayID, advertised.Role))
		}
		log.Printf("edition-trace: stage self=%.8s relays=%v force=%v", r.self[:8], urls, force)
	}
	// The snapshot records the edition we just took ownership of: which
	// relays we advertise and when. Counted at the enqueue rather than at the
	// socket, because the queue owns the delivery (10 retries inside 24 h)
	// and this module has no send callback to count — so this figure is
	// "editions this node produced", which is what an amplification budget
	// for *this* node spends, and never more than what went out.
	urls := make([]string, 0, len(relays))
	for _, advertised := range relays {
		urls = append(urls, advertised.RelayID)
	}
	r.recorder().SetOwnRelayList(urls, time.Now())
	r.recorder().RecordEmitted("relayList")
	return relays, note, true, nil
}

// markRelayListQueued records body as in flight, reporting whether it was
// a change (false ⇒ identical to what is already queued, publish nothing).
func (r *Rendezvous) markRelayListQueued(body string) bool {
	r.relayListMu.Lock()
	defer r.relayListMu.Unlock()
	if body == r.relayListQueued {
		return false
	}
	r.relayListQueued = body
	r.relayListQueuedAt = time.Now()
	return true
}

// queuedRelayListBody reads the dedupe state. Empty means "nothing has been
// advertised this session yet", which is also what tells a revocation (a
// change away from a set we did advertise) from silence (a node that owns no
// relay and has never said anything).
func (r *Rendezvous) queuedRelayListBody() string {
	r.relayListMu.Lock()
	defer r.relayListMu.Unlock()
	return r.relayListQueued
}

// relayListChangedSinceQueue compares the effective set against the
// edition already queued, including the one case a plain string compare
// would miss: nothing queued and nothing to advertise is NOT a change
// (silence must not look like a revocation waiting to fire every
// cadence), while something queued and nothing to advertise is.
func (r *Rendezvous) relayListChangedSinceQueue(ctx context.Context) bool {
	relays, err := r.ownAdvertisedRelays(ctx)
	if err != nil {
		return false // a store read failure is not evidence of a change
	}
	queued := r.queuedRelayListBody()
	if len(relays) == 0 {
		return queued != ""
	}
	return relayListBody(relays) != queued
}

// RelayListChanged is the relay module's signal that our effective set
// changed; the composition root registers it on relay.OnPinsChanged
// (wire_coordination.go).
//
// It does two things, on two different clocks. The local belief updates
// now: the pin leg of GetPublishRelays dropped the relay the moment the user
// removed it, and self's seeded list would otherwise put it back into every
// write plan for a full debounce window — re-dialling, and posting, a relay
// handleRemove has already disconnected. Only the wire edition is debounced:
// a non-blocking send coalesces a burst into the deadline Run already armed,
// exactly as Rating's scheduleBroadcast does for trust shares.
//
// Safe before Run starts (the send is dropped when the trigger channel does
// not exist yet; Run's boot pass re-reads the set either way).
func (r *Rendezvous) RelayListChanged() {
	r.syncOwnRelayListView(context.Background())
	r.scheduleRelayListPublish()
}

// RelayListAudienceChanged is the follow-flip half of the same signal: the
// edition's body did not change (the relay set is the same), but its
// audience did — a new followed author's hub is an ear the next edition
// must reach, or the author never learns where the new follower listens
// and the follower-coverage legs of every later publish plan stay blind.
// The flag forces the leg's next staged edition past the body dedupe;
// the debounce still bounds the cost at one scheduled edition per flip.
// Safe before Run starts, same as RelayListChanged.
func (r *Rendezvous) RelayListAudienceChanged() {
	r.relayListMu.Lock()
	r.relayListForceQueued = true
	r.relayListMu.Unlock()
	r.scheduleRelayListPublish()
}

// refreshTrustedFriends pushes self's followed-author set into the shared
// NetworkView. ConnectionManager's total-unreachability bootstrap fallback
// reads those authors' relay lists without repository access crossing the
// network/modules boundary. The older network API keeps its historical name;
// its candidate source is now only the follow graph.
func (r *Rendezvous) refreshTrustedFriends(ctx context.Context) {
	if r.followRepo == nil || r.view == nil {
		return
	}
	pubkeys, err := r.followRepo.List(ctx, r.self)
	if err != nil {
		return
	}
	r.view.SetTrustedFriends(pubkeys)
}

// scheduleRelayListPublish is RelayListChanged's and the leg's own signal:
// one buffered slot, dropped when one is already pending.
//
// The channel is created here, on first use, under relayListChanged's lock
// rather than in Provision: RelayListChanged runs on the relay module's
// listener goroutines, and a field written during boot and read from three
// other files' goroutines is exactly the ordering that a race detector finds
// and a comment cannot prevent. The send is non-blocking, so the lock is held
// for an attempt and never for a wait.
func (r *Rendezvous) scheduleRelayListPublish() {
	select {
	case r.relayListTriggerChan() <- struct{}{}:
	default:
	}
}

// relayListTriggerChan returns the leg's one-slot signal, creating it on
// first use. The field is only ever written here, once, and every reader
// takes it through this call, so no goroutine ever reads a field another is
// assigning.
func (r *Rendezvous) relayListTriggerChan() chan struct{} {
	r.relayListMu.Lock()
	defer r.relayListMu.Unlock()
	if r.relayListTrigger == nil {
		r.relayListTrigger = make(chan struct{}, 1)
	}
	return r.relayListTrigger
}

// deliverAsync hands one staged note to the delivery queue WITHOUT waiting for
// the publish it attempts.
//
// The queue's contract is explicit that the immediate attempt runs on the
// caller's goroutine and that "an Enqueue whose publish hangs on an unreachable
// relay is the caller's latency budget, not the queue's" — and this module's
// callers cannot pay that price, because their goroutines are on Shutdown's path:
// Run waits for runRelayListLeg to return (relayListsDone below), and
// engine.Shutdown waits for Run. A state-event publication that blocks on a dead
// relay therefore does not merely delay a broadcast, it delays logging out by as
// long as that dial takes — the same latency the ingestion pump's handoff exists to
// avoid, in the one place a user notices it.
//
// What the handoff gives up is stated rather than glossed: a publication can now
// still be in flight when Shutdown returns. It could not be prevented by waiting
// here anyway — waiting only means the user watches a spinner while it happens —
// and the note's fate is identical either way, since a publish that never returns
// strands its note in both designs. The cost is one goroutine per publication,
// which the debounce window and the reconcile cadence bound at a handful a day,
// and a publication whose cycle has already gone is not started at all, which is
// the "no shutdown-intent flush" rule the leg's ctx branch already applies, moved
// to in front of the write instead of behind it.
func (r *Rendezvous) deliverAsync(ctx context.Context, note network.Note) {
	if r.queue == nil || ctx.Err() != nil {
		return
	}
	go r.queue.Enqueue(note)
}

// runRelayListLeg is Run's half of the mechanism: a signal arms the debounce
// deadline if none is armed (so a burst's later signals do not push the
// deadline back and starve the publish), and the deadline's fire publishes.
//
// The deadline starts armed with no delay at all, so a node advertises itself
// as its first act rather than one debounce window in — and, more load-bearing
// than the ordering, so that the select's first pass always has somewhere to
// go. Arm-on-first-signal in this same select would work too because the
// trigger channel is buffered and created in Provision, but it would depend on
// two facts three files away (the buffer size, and that no earlier send
// occupies the slot) rather than on the zero timer visible here.
//
// Publish failures are best-effort in the module's own idiom — the watermark
// leg skips and retries — and a skipped round is not a lost change: a failure
// before the dedupe record is written (no pins, no signer, a store error)
// leaves the effective set still differing from the record, which the next
// signal or the next reconcile tick re-arms; a failure after the note reached
// the queue is the queue's own retry business (10 attempts within 24h).
func (r *Rendezvous) runRelayListLeg(ctx context.Context, debounce time.Duration) {
	var timer *time.Timer
	// One deferred cleanup for the leg's lifetime, not one per burst —
	// Rating's Run documents the leak this avoids.
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	armed := true
	deadline := time.After(0) // the boot publish waits for no window
	// Taken once, through the accessor: a select re-evaluates its channel
	// operands every pass, and reading the field directly here would be an
	// unsynchronised read of something another goroutine may be creating.
	trigger := r.relayListTriggerChan()
	// A cadence of zero (or less) means "do not reconcile at all" rather
	// than the panic time.NewTicker would raise: a test that wants only
	// the debounce leg gets exactly that.
	var reconcileC <-chan time.Time
	if cadence := RelayListReconcileCadence; cadence > 0 {
		reconcile := time.NewTicker(cadence)
		defer reconcile.Stop()
		reconcileC = reconcile.C
	}
	for {
		select {
		case <-ctx.Done():
			// No shutdown-intent flush, which the ticket sketched: a change
			// still inside its window when the app closes is republished by
			// the next boot's pass (the dedupe record is process memory, so
			// a non-empty set always publishes at boot), and a publish
			// started during teardown races the transport it needs.
			return
		case <-reconcileC:
			// The signal the host does not offer, caught by comparison
			// instead (see RelayListReconcileCadence).
			if r.relayListChangedSinceQueue(ctx) {
				r.scheduleRelayListPublish()
			}
			// Ticket 18: the same cadence re-reads follow list
			// into the view's bootstrap-fallback candidate set, so a
			// newly unfollowed author ages out within one reconcile
			// window rather than staying a fallback candidate forever.
			r.refreshTrustedFriends(ctx)
			// The coldstart half of the handshake (the live-app report:
			// two same-relay clients exchanged nothing for half an hour
			// because nothing re-asks for a list whose live delivery was
			// missed). Two sources feed one author-scoped sweep:
			//   - the people set (the followed), whose lists the live
			//     tail can always use refreshed, and
			//   - DISCOVERED strangers — authors whose posts arrived on
			//     the wire — whose relay list is still unknown. That is
			//     the chicken-and-egg the live wire cannot break alone:
			//     coverage planning needs the peer's relay list, and the
			//     peer's list is only published where the planner never
			//     looked. One author-scoped query per sweep closes it;
			//     the ingest is idempotent, known peers are skipped, and
			//     a peer whose reachable relays hold nothing gets the
			//     author-shaped want published on its behalf.
			sweepAuthors := make([]string, 0, 64)
			for _, pk := range r.view.ObservedAuthors() {
				if pk == r.self || r.view.RelayListKnown(pk) {
					continue
				}
				sweepAuthors = append(sweepAuthors, pk)
				if len(sweepAuthors) >= coldstartSweepAuthorCap {
					break
				}
			}
			if _, err := r.handleRelayListFetch(ctx, RelayListFetchRequest{Pubkeys: sweepAuthors}); err != nil {
				log.Printf("rendezvous: stale relay-list sweep: %v", err)
			}
		case <-trigger:
			// Only an unarmed leg re-arms: a burst's later signals join the
			// deadline already running instead of pushing it back.
			if !armed {
				armed = true
				timer = time.NewTimer(debounce)
				deadline = timer.C
			}
		case <-deadline:
			armed = false
			deadline = nil
			timer = nil // already fired; nothing left to Stop
			// Staging and delivery are separate calls so that this goroutine
			// owns the decision (what changed, is it new, does it count) and
			// hands the write over without waiting for it — see deliverAsync
			// for why waiting here would be a logout latency rather than a
			// correctness property. A failed build (no pins, no signer, a
			// store error) skips this round and the next signal or cadence
			// tick retries it, exactly as the watermark leg skips a failed
			// round. The force flag is the audience flip's (a follow
			// change): the body matches the queued edition, but a new ear
			// needs this edition, so the dedupe yields.
			r.relayListMu.Lock()
			force := r.relayListForceQueued
			r.relayListForceQueued = false
			r.relayListMu.Unlock()
			if _, note, queued, err := r.stageRelayList(ctx, force); err == nil && queued {
				r.deliverAsync(ctx, note)
			}
		}
	}
}

// OwnRelayListState is the read side the diagnostics snapshot needs
// (ticket 08): the set this node would advertise right now, and when the
// current edition last entered the delivery queue (zero time ⇒ never this
// session). Errors degrade to empty, matching the panel's rule that a
// number it cannot read shows as unknown rather than zero.
func (r *Rendezvous) OwnRelayListState(ctx context.Context) ([]repository.AdvertisedRelay, time.Time) {
	relays, err := r.ownAdvertisedRelays(ctx)
	if err != nil {
		return nil, time.Time{}
	}
	r.relayListMu.Lock()
	defer r.relayListMu.Unlock()
	return relays, r.relayListQueuedAt
}

// relayListURLs projects a set onto its URLs for the op response.
func relayListURLs(relays []repository.AdvertisedRelay) []string {
	urls := make([]string, 0, len(relays))
	for _, relay := range relays {
		urls = append(urls, relay.RelayID)
	}
	return urls
}
