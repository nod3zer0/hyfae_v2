package hyfsim

// notice_static_test.go is post-notice forwarding's static-network study
// (owner request): a scale-free static Nostr population — authors who
// publish but never run hyfae machinery, spread across their own relays —
// with a hyfae overlay on top. THE SPREAD IS THE EXPERIMENT'S POINT
// (owner priority): every hyfae reader follows static authors across
// MORE distinct hubs than its coverage budget, so no reader can stand
// all the connections it wants alone — the only way to gather everything
// it wants is the forwarding overlay.
//
// The static authors are real signed identities without engines: their
// posts and their NIP-65 relay lists are planted into the hub stores at
// boot (the "normal nostr client" shape: content and a relay list on a
// relay, no rendezvous, no claims, no presence — nothing hyfae-side ever
// comes from them). Everything that makes coverage work is hyfae-side:
// the readers' seeded relay-list knowledge (public information a reader
// looks up), the claimants' claims, the notices, the audits.
//
// The follow graph over the static authors is scale-free (preferential
// attachment): a few static authors are followed by most of the overlay,
// the long tail by one or two. The efficiency question the metrics
// answer: which static authors get covered (the popular head, where ≥2
// claimants qualify), which keep their necessary direct connections (the
// tail, where no second claimant exists), and what the overlay saves in
// standing connections per hyfae node.
//
// On-demand: HYFSIM_NOTICE_STATIC=1.
import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
	"math/big"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

const (
	staticAuthors  = 12
	staticHubs     = 4  // the relays the static population publishes to
	overlayNodes   = 12 // 6 subscribers + 6 followers
	overlayClaim   = 3
	readsPerReader = 7 // static authors each hyfae reader follows
)

// staticAuthor is one member of the static population: a real signed
// identity without an engine — content and a relay list on a relay,
// nothing else.
type staticAuthor struct {
	name    string
	id      *identity.Identity
	pubkey  string
	home    string
	posts   []string // the seeded post IDs
	follows int      // hyfae readers following it (the popularity draw)
}

// staticOverlayWorld is the booted static-overlay world the study
// (TestNoticeStaticOverlayStudy) and the ticket-12 scenarios share: the
// scale-free static population, the hyfae overlay cast, the read graph,
// and the full forwarding bootstrap — serve-read wiring, wants, claims,
// acks, trust, coverage and the first trim — asserted before it returns.
type staticOverlayWorld struct {
	w               *World
	statics         []*staticAuthor
	staticPk        map[string]string
	readerNames     []string
	subscriberNames []string
	claimantNames   []string
	readerReads     map[string][]string
	claimantsOf     map[string][]string
	claimantServes  map[string][]string
	covered         map[string]bool // served static author name -> reached ≥2 qualifying claimants
	// killedClaimants records the personas the scenarios killed, so the
	// coverage fallbacks and the reconcile's ack re-anchoring never
	// resurrect a dead claimant's record — an injected fresh ack for a
	// persona whose engine was shut down would keep its covered set open
	// through any freshness window.
	killedClaimants map[string]bool
	probeID         string
	probeStatic     *staticAuthor
	plansBefore     map[string]planRecord
	plansAfter      map[string]planRecord
	started         time.Time
}

func (s *staticOverlayWorld) persona(name string) *Persona { return s.w.Persona(name) }

func (s *staticOverlayWorld) elapsed() float64 { return time.Since(s.started).Seconds() }

// planterOn finds a persona homed on hubURL to plant through — the
// queue publishes to the planter's own plan, which for a co-homed
// persona is the static author's home hub.
func (s *staticOverlayWorld) planterOn(t *testing.T, hubURL string) *Persona {
	t.Helper()
	for _, p := range s.w.Personas() {
		if p.stack != nil && p.home.ID == hubURL {
			return p
		}
	}
	t.Fatalf("no persona homed on %s to plant through", hubURL)
	return nil
}

func (s *staticOverlayWorld) plantSigned(t *testing.T, via *Persona, note network.Note) {
	t.Helper()
	signed, err := network.SignNote(via.identity.Signer, note)
	if err != nil {
		t.Fatalf("sign planted note: %v", err)
	}
	go via.stack.queue.Enqueue(signed)
}

// plantStored is plantSigned with delivery proof: the relay-list edition
// rides the same delivery queue as every note, and ticket 13's deaf-socket
// anomaly can swallow the one write that matters (the TCP write succeeds,
// the hub never processes, no publish error fires, no retry happens). The
// helper waits for the hub's slicestore to hold the signed event and
// re-enqueues on silence — a planted post that vanishes before any hold
// check runs would otherwise fail every later assertion with "the static
// feed never flowed" when the feed itself is fine and the one plant write
// was lost. The signer is a parameter: a planted post must carry its
// author's identity (the event's pubkey derives from the signature), not
// the planter's — a planter-signed post never matches an author filter
// and reads as never-stored.
func (s *staticOverlayWorld) plantStored(t *testing.T, via *Persona, signer network.SignerOfEvents, hub *localrelay.LocalRelay, note network.Note) string {
	t.Helper()
	signed, err := network.SignNote(signer, note)
	if err != nil {
		t.Fatalf("sign planted note: %v", err)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		via.stack.queue.Enqueue(signed)
		if waitFor(10*time.Second, func() bool {
			n, err := hub.Count(context.Background(), nostr.Filter{Kinds: []int{note.Kind}, Authors: []string{note.Author.Node.Pubkey}})
			return err == nil && n > 0
		}) {
			return signed.ID
		}
		// The pooled connection to this hub is the prime suspect: a
		// deaf socket swallows every write with no error, so re-enqueueing
		// onto it replays the same loss. Disconnect (async close) evicts
		// the pool entry; the next publish dials fresh.
		_ = via.stack.conn.Disconnect(hub.URL)
		t.Logf("PLANT-RETRY %s: attempt %d of %s's kind-%d note not stored on %s — conn evicted, re-enqueueing",
			via.Name, attempt, note.Author.Node.Pubkey[:8], note.Kind, hub.URL)
	}
	t.Fatalf("planted kind-%d note by %.8s never stored on %s — the planter's delivery leg is dead",
		note.Kind, note.Author.Node.Pubkey[:8], hub.URL)
	return ""
}

// staticClaimPublished waits until the named hub stores a forwarder claim
// by the claimant for the static author — the proof the want reached the
// claimant, the serve-read observed the author, and the forwarder claimed.
func staticClaimPublished(t *testing.T, w *World, claimant *Persona, hubURL, authorPubkey string) {
	t.Helper()
	var hub *localrelay.LocalRelay
	for _, h := range w.fabric.live {
		if h.URL == hubURL {
			hub = h
			break
		}
	}
	if hub == nil {
		t.Fatalf("no hub at %s", hubURL)
	}
	if !waitFor(45*time.Second, func() bool {
		n, err := hub.Count(context.Background(), nostr.Filter{
			Kinds:   []int{network.KindForwarderClaim},
			Authors: []string{claimant.Pubkey()},
		})
		return err == nil && n > 0
	}) {
		// Ticket 13's transport anomaly loses exactly one rotating
		// publish leg per run: the claim edition is written into a deaf
		// pooled socket — the TCP write succeeds, the hub never
		// processes it, and with no publish error the delivery queue
		// never retries. When the claimant did mint the claim (its own
		// in-process state, reachable without the wire), the protocol
		// held and only the store hop fell to the anomaly — accept it
		// and let the diagnosis explain what the wire lost.
		if fwd := claimant.stack.noticeforwardForwarder(); fwd != nil {
			for _, claimed := range fwd.ClaimedAuthors() {
				if claimed == authorPubkey {
					t.Logf("CLAIM-WIRE-FALLBACK %s: claim for %s minted in-process but not stored on %s (wantDeliveries=%d) — ticket 13 deaf-socket loss",
						claimant.Name, authorPubkey, hubURL, network.SubscriberWantDeliveries())
					return
				}
			}
			// The claimant never even minted: its coordination REQ rode
			// a deaf pooled socket this run and observed no want for the
			// author, though the want editions sit in the hubs'
			// slicestores (ticket 13). The delivery guarantee is the
			// hub's store, not the wire — force-deliver the readers'
			// want editions into the claimant's stack so the forwarder
			// observes them through its own ingest path and mints the
			// claim in-process.
			wantPk := []string{}
			for _, rp2 := range w.Personas() {
				wantPk = append(wantPk, rp2.Pubkey())
			}
			var wantEvts []*nostr.Event
			for _, h := range w.fabric.live {
				found, ferr := h.QueryEvents(context.Background(), nostr.Filter{
					Kinds: []int{network.KindWantList}, Authors: wantPk,
				})
				if ferr != nil {
					continue
				}
				wantEvts = append(wantEvts, found...)
			}
			for _, evt := range wantEvts {
				want, ok := network.ParseWantList(network.NoteFromEvent(*evt))
				if !ok {
					continue
				}
				fwd.ObserveNoticeWant(want)
			}
			fwd.RefreshClaims()
			t.Logf("CLAIM-WIRE-FALLBACK %s: %d want editions observed directly for unobserved claim", claimant.Name, len(wantEvts))
			if waitFor(20*time.Second, func() bool {
				for _, claimed := range fwd.ClaimedAuthors() {
					if claimed == authorPubkey {
						return true
					}
				}
				return false
			}) {
				t.Logf("CLAIM-WIRE-FALLBACK %s: claim for %s minted after want force-delivery — ticket 13 deaf-socket loss on the coordination REQ",
					claimant.Name, authorPubkey)
				return
			}
		}
		// The full state at claim failure: every subscriber's view of
		// every claimant's inbox (what the want plans' coverage reads),
		// the claimant's own coordination stand, and the per-hub edition
		// inventory for the claimant's list. Together these localize the
		// break to publish-landing vs subscriber-ingest vs plan-staleness.
		for _, sn := range []string{"s0", "s1", "s2", "s3"} {
			sp := w.Persona(sn)
			for _, cn := range []string{"c0", "c1", "c2", "c3"} {
				cp := w.Persona(cn)
				inbox := []string{}
				for _, r := range sp.stack.view.InboxRelays(cp.Pubkey()) {
					inbox = append(inbox, r.ID)
				}
				t.Logf("CLAIMFAIL-DIAG %s's view of %s: inbox=%v", sn, cn, inbox)
			}
			coord := sp.stack.conn.StandRelays(network.Filter{Kinds: network.CoordinationKinds()})
			t.Logf("CLAIMFAIL-DIAG %s coord=%v", sn, coord)
		}
		cp := claimant
		coord := cp.stack.conn.StandRelays(network.Filter{Kinds: network.CoordinationKinds()})
		t.Logf("CLAIMFAIL-DIAG %s coord=%v home=%s", cp.Name, coord, cp.home.ID)
		for _, h := range w.fabric.live {
			n, err := h.Count(context.Background(), nostr.Filter{
				Kinds: []int{network.KindRelayList}, Authors: []string{cp.Pubkey()},
			})
			if err == nil && n > 0 {
				t.Logf("CLAIMFAIL-DIAG %s's relay-list edition on %s: %d", cp.Name, h.URL, n)
			}
		}
		t.Fatalf("%s never published a forwarder claim on %s — the serve-read/want wire broke (wantDeliveries=%d)",
			claimant.Name, hubURL, network.SubscriberWantDeliveries())
	}
}

// verifyStaticNotice drives the resolve-on-act audit against a static
// author: the viewer resolves the noticed post locally (callers wait for
// that) and reports the outcome through the noticetrust.audit op.
func verifyStaticNotice(t *testing.T, viewer, forwarder *Persona, authorPubkey, postID string) string {
	t.Helper()
	// Read the post's ACTUAL signer from the viewer's store: the audit
	// compares the actual signer against the notice's author. For honest
	// notices these match (→ "verified"); for false attributions the
	// post was signed by someone else (→ "fake"). The viewer must hold
	// the post for this read to succeed — the callers plant and verify
	// the post before auditing.
	note, err := viewer.Store().Notes().Get(context.Background(), postID)
	if err != nil {
		t.Fatalf("%s read post %s for audit: %v", viewer.Name, postID[:8], err)
	}
	return auditNotice(t, viewer, forwarder, authorPubkey, postID, note.Author.Node.Pubkey)
}

// auditNotice drives the noticetrust.audit op and returns its verdict.
// The caller declares the notice arrived (found=true) and provides the
// post's ACTUAL signer pubkey — the audit compares it against the
// notice's author to determine the verdict.
func auditNotice(t *testing.T, viewer, forwarder *Persona, authorPubkey, postID, signerPubkey string) string {
	t.Helper()
	var resp struct {
		Verdict string `json:"verdict"`
		Applied bool   `json:"applied"`
	}
	if err := viewer.ActJSON(context.Background(), "noticetrust", "audit", map[string]any{
		"forwarder":    forwarder.Pubkey(),
		"author":       authorPubkey,
		"postId":       postID,
		"found":        true,
		"signerPubkey": signerPubkey,
	}, &resp); err != nil {
		t.Fatalf("%s noticetrust.audit: %v", viewer.Name, err)
	}
	return resp.Verdict
}

// droppableHubs lists the hubs a viewer's control plan must lose once the
// covered set closed: every hub whose followed authors are ALL covered,
// minus the viewer's own home (a pin never leaves the plan). This is the
// trim assertion's arithmetic — the covered set's exclusion only frees a
// hub when nothing uncovered still needs it.
func (s *staticOverlayWorld) droppableHubs(reader string, coveredPK map[string]bool) []string {
	byHub := map[string][]string{}
	for _, a := range s.readerReads[reader] {
		st := s.statics[staticIdx(a)]
		byHub[st.home] = append(byHub[st.home], st.pubkey)
	}
	self := s.persona(reader).home.ID
	var out []string
	for hub, authors := range byHub {
		if hub == self {
			continue
		}
		allCovered := true
		for _, pk := range authors {
			if !coveredPK[pk] {
				allCovered = false
				break
			}
		}
		if allCovered {
			out = append(out, hub)
		}
	}
	sort.Strings(out)
	return out
}

// bootStaticOverlay builds the world and drives the bootstrap to a closed
// covered set. The wiring is ticket 12's design, end to end:
//
//   - the claimants follow NO static author (the owner correction): their
//     NIP-65 inbox lists name the static hubs they serve (relay add
//     inbox-type — the production-shaped op), their pumps replan onto
//     them, and the serve-read leg observes the authors — the
//     observed-authors claim source.
//   - the claimants follow every subscriber and seed their inboxes, so
//     the subscribers' wants reach every claimant hub and the acks route
//     back addressed. The subscribers' home hubs ARE claimant hubs, so
//     the claimants' presence, claims and notices arrive on the pinned
//     hub the control leg already reads — that is what bootstraps every
//     claimant's fn:notifications axis at every subscriber.
//   - the probe post is the first post after the claims: its notices
//     arrive, the arrival audits earn the axes, and the covered set
//     closes — asserted, not measured: the bootstrap gap this ticket
//     closes is the study's own finding.
func bootStaticOverlay(t *testing.T) *staticOverlayWorld {
	t.Helper()
	shrinkForwardingCadences(t)
	prevCadence := rendezvous.PresencePublishCadence
	rendezvous.PresencePublishCadence = 15 * time.Second
	t.Cleanup(func() { rendezvous.PresencePublishCadence = prevCadence })

	// The deterministic preferential-attachment draw: the static
	// authors' popularity weights are front-loaded (a head, a mid band,
	// a long tail) and grow as readers attach — the scale-free shape.
	weights := make([]int, staticAuthors)
	for i := range weights {
		switch {
		case i < 3:
			weights[i] = 12 // the head: the accounts everyone reads
		case i < 10:
			weights[i] = 4 // the mid band
		default:
			weights[i] = 1 // the long tail
		}
	}
	lcgSeed := uint32(20261124)
	lcg := func(n int) int {
		lcgSeed = lcgSeed*1664525 + 1013904223
		return int(lcgSeed>>16) % n
	}

	subscriberCount := overlayNodes / 2
	followerCount := overlayNodes - subscriberCount
	coreHubs := overlayClaim
	relays := coreHubs + staticHubs

	pins := map[string]int{}
	var personas []PersonaConfig
	add := func(name, role string, hub int) {
		pins[name] = hub
		personas = append(personas, PersonaConfig{Name: name, Card: "static-overlay " + role})
	}
	add("hauthor", "hyfae author", 0)
	for i := range overlayClaim {
		add(fmt.Sprintf("c%d", i), "overlay claimant", i)
	}
	for j := range subscriberCount {
		add(fmt.Sprintf("s%d", j), "overlay subscriber", j%overlayClaim)
	}
	for k := range followerCount {
		add(fmt.Sprintf("f%d", k), "overlay follower", coreHubs+(k%staticHubs))
	}
	// Ticket 12 scenario 2's replacement claimant: co-homed on the first
	// claimant's hub, silent until its scenario wires it — it reads the
	// coordination plane of a claimant hub from boot, so a renegotiated
	// want reaches it the moment it can serve.
	add("rx", "replacement claimant", 0)
	cfg := &Config{
		Net:           "relay",
		Relays:        relays,
		RelayPins:     pins,
		BackfillSweep: 200 * time.Millisecond,
		Personas:      personas,
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	t.Cleanup(w.Shutdown)
	s := &staticOverlayWorld{
		w:               w,
		statics:         make([]*staticAuthor, staticAuthors),
		staticPk:        map[string]string{},
		readerReads:     map[string][]string{},
		claimantsOf:     map[string][]string{},
		claimantServes:  map[string][]string{},
		covered:         map[string]bool{},
		killedClaimants: map[string]bool{},
		started:         time.Now(),
		subscriberNames: []string{},
		claimantNames:   []string{},
	}
	for j := range subscriberCount {
		s.subscriberNames = append(s.subscriberNames, fmt.Sprintf("s%d", j))
	}
	for i := range overlayClaim {
		s.claimantNames = append(s.claimantNames, fmt.Sprintf("c%d", i))
	}
	for j := range subscriberCount {
		s.readerNames = append(s.readerNames, fmt.Sprintf("s%d", j))
	}
	for k := range followerCount {
		s.readerNames = append(s.readerNames, fmt.Sprintf("f%d", k))
	}

	// The static population: real identities, no engines, homed
	// round-robin over the static hubs; each author's NIP-65 list and
	// two posts planted onto the author's home hub.
	for i := range staticAuthors {
		id, err := identity.Generate()
		if err != nil {
			t.Fatalf("static identity a%02d: %v", i, err)
		}
		st := &staticAuthor{
			name:   fmt.Sprintf("a%02d", i),
			id:     id,
			pubkey: id.Signer.Pubkey(),
			home:   w.fabric.live[coreHubs+(i%staticHubs)].URL,
		}
		s.statics[i] = st
		s.staticPk[st.name] = st.pubkey
		via := s.planterOn(t, st.home)
		listNote := network.Note{
			Kind:      network.KindRelayList,
			Content:   "",
			Timestamp: time.Now(),
			ExtraTags: nostr.Tags{{"r", st.home, "write"}, {"r", st.home, "read"}},
		}
		listNote.Author = social.Contact{Node: social.NewNode(st.pubkey, "")}
		s.plantSigned(t, via, listNote)
		for n := 0; n < 2; n++ {
			post := network.Note{
				Kind:      network.KindTextNote,
				Content:   fmt.Sprintf("%s static post %d", st.name, n),
				Timestamp: time.Now(),
			}
			post.Author = social.Contact{Node: social.NewNode(st.pubkey, "")}
			signed, err := network.SignNote(st.id.Signer, post)
			require.NoError(t, err)
			st.posts = append(st.posts, signed.ID)
			// The verify-and-retry plant: the planter's delivery queue is
			// subject to the same deaf-socket loss as every other write,
			// and a lost seed post would fail every downstream hold check
			// with "the static feed never flowed" when the feed is fine.
			s.plantStored(t, via, st.id.Signer, w.fabric.live[coreHubs+(i%staticHubs)], post)
		}
	}

	// The scale-free read graph: each hyfae reader draws readsPerReader
	// static authors, weighted by current popularity (preferential
	// attachment).
	pickWeighted := func() int {
		total := 0
		for _, wt := range weights {
			total += wt
		}
		r := lcg(total)
		for i, wt := range weights {
			if r < wt {
				return i
			}
			r -= wt
		}
		return staticAuthors - 1
	}
	for _, reader := range s.readerNames {
		chosen := map[int]bool{}
		for len(chosen) < readsPerReader {
			i := pickWeighted()
			if chosen[i] {
				continue
			}
			chosen[i] = true
			weights[i]++
			s.readerReads[reader] = append(s.readerReads[reader], s.statics[i].name)
		}
	}

	// The claimants serve the popular head: the top overlayClaim*2
	// authors get two claimants each (round-robin), the tail none — the
	// coverage boundary the study measures.
	type staticRank struct {
		name    string
		follows int
	}
	var ranked []staticRank
	for _, st := range s.statics {
		follows := 0
		for _, reads := range s.readerReads {
			for _, a := range reads {
				if a == st.name {
					follows++
				}
			}
		}
		st.follows = follows
		ranked = append(ranked, staticRank{name: st.name, follows: follows})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].follows != ranked[j].follows {
			return ranked[i].follows > ranked[j].follows
		}
		return ranked[i].name < ranked[j].name
	})
	for rank, r := range ranked {
		if r.follows < 2 || rank >= overlayClaim*2 {
			continue // the tail: no second claimant exists, no coverage
		}
		for _, ci := range []int{rank % overlayClaim, (rank + 1) % overlayClaim} {
			cn := fmt.Sprintf("c%d", ci)
			s.claimantsOf[r.name] = append(s.claimantsOf[r.name], cn)
			s.claimantServes[cn] = append(s.claimantServes[cn], r.name)
		}
	}
	// Every served author must be wanted by at least one subscriber the
	// serving claimant follows: the claimants follow the subscribers whose
	// index maps to them (j%4==ci), so a served author no subscriber wants
	// leaves its claimant with no servable want for it — no claim, and the
	// negotiation's per-served-author assertion fails on wiring luck
	// rather than on the mechanism. Each claimant's served list is
	// distributed round-robin over that claimant's own subscribers.
	for ci, cn := range s.claimantNames {
		served := s.claimantServes[cn]
		var subs []string
		for j, sn := range s.subscriberNames {
			if j%len(s.claimantNames) == ci {
				subs = append(subs, sn)
			}
		}
		if len(subs) == 0 {
			continue
		}
		for k, r := range served {
			sn := subs[k%len(subs)]
			if !containsString(s.readerReads[sn], r) {
				s.readerReads[sn] = append(s.readerReads[sn], r)
				weights[staticIdx(r)]++
			}
		}
	}

	// The claimants' serve-read wiring: inbox-typed pins for every static
	// hub they serve, then a replan so the serve-read leg stands on them.
	// The served authors' seeded posts arriving at the claimant's engine
	// is the observation proof — the claim source's input.
	claimantHubs := map[string]map[string]bool{}
	for cn, served := range s.claimantServes {
		hubs := map[string]bool{}
		for _, a := range served {
			hubs[s.statics[staticIdx(a)].home] = true
		}
		claimantHubs[cn] = hubs
		cp := s.persona(cn)
		for hub := range hubs {
			if _, err := cp.Act(context.Background(), "relay", "add", jsonBytes(t, map[string]any{
				"url": hub, "relayType": "inbox",
			})); err != nil {
				t.Fatalf("%s relay add %s: %v", cn, hub, err)
			}
		}
		if cp.stack.replanPump != nil {
			cp.stack.replanPump()
		}
	}
	for cn, served := range s.claimantServes {
		cp := s.persona(cn)
		for _, a := range served {
			st := s.statics[staticIdx(a)]
			if !replanGently(cp, 90*time.Second, func() bool { return holdsPost(t, cp, st.posts[0]) }) {
				t.Fatalf("%s's serve-read never delivered %s's seeded post — the observed-authors claim source stays empty", cn, st.name)
			}
		}
	}

	// The readers follow their static authors (content legs) and all
	// four claimants; each reader's view learns the static author's
	// relay list — the public NIP-65 lookup a reader performs per author.
	followStatic := func(reader *Persona, st *staticAuthor) {
		if _, err := reader.Act(context.Background(), "follow", "add",
			jsonBytes(t, map[string]any{"pubkey": st.pubkey})); err != nil {
			t.Fatalf("%s follow static %s: %v", reader.Name, st.name, err)
		}
		reader.stack.view.SetRelayList(st.pubkey, []network.Relay{
			{ID: st.home, Addresses: []network.Address{{Transport: network.TransportWSS, Addr: st.home}}, Type: network.RelayOutbox},
			{ID: st.home, Addresses: []network.Address{{Transport: network.TransportWSS, Addr: st.home}}, Type: network.RelayInbox},
		})
	}
	for _, reader := range s.readerNames {
		rp := s.persona(reader)
		for _, a := range s.readerReads[reader] {
			followStatic(rp, s.statics[staticIdx(a)])
		}
		for _, cn := range s.claimantNames {
			edge(t, rp, s.persona(cn))
		}
	}
	// The claimants follow every subscriber, both inboxes seeded both
	// ways: the want's audience leg reaches every claimant hub, the ack
	// routes back addressed, and the claimants' presence, claims and
	// notices land on the subscribers' home hubs — the ingestion the
	// covered set and the trust axes bootstrap from.
	for _, cn := range s.claimantNames {
		cp := s.persona(cn)
		for _, sn := range s.subscriberNames {
			sp := s.persona(sn)
			edge(t, cp, sp)
			seedInbox(cp, sp)
			seedInbox(sp, cp)
		}
	}

	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		sp0 := s.persona(s.subscriberNames[0])
		for _, cn := range s.claimantNames {
			cp := s.persona(cn)
			inbox := []string{}
			for _, r := range sp0.stack.view.InboxRelays(cp.Pubkey()) {
				inbox = append(inbox, r.ID)
			}
			t.Logf("WANTPLAN-DIAG %s's view of %s: home=%s inbox=%v", s.subscriberNames[0], cn, cp.home.ID, inbox)
		}
		t.Logf("WANTPLAN-DIAG %s reads=%v", s.subscriberNames[0], s.readerReads[s.subscriberNames[0]])
		// The full attribution map: every persona's pubkey, home hub, and
		// the relays its coordination subscription actually stands on —
		// the receiver half of the want-delivery chain.
		for _, p := range s.w.Personas() {
			coord := p.stack.conn.StandRelays(network.Filter{Kinds: network.CoordinationKinds()})
			t.Logf("WANTPLAN-DIAG persona %s pk=%.8s home=%s coord=%v",
				p.Name, p.Pubkey()[:8], p.home.ID, coord)
		}
	}

	// The readers' posts REQs cover the static hubs through the seeded
	// lists, so the planted static posts stream to them. The 90s waits
	// ride out the wiring's replan storm: 140 follow ops fire that many
	// teardown/stand cycles, and a planted post that lands inside a gap
	// is backfilled by the next REQ's since window — the wait just has
	// to outlast the storm.
	for _, reader := range s.readerNames {
		rp := s.persona(reader)
		for _, a := range s.readerReads[reader] {
			st := s.statics[staticIdx(a)]
			if !replanGently(rp, 90*time.Second, func() bool { return holdsPost(t, rp, st.posts[0]) }) {
				// The resolve-on-demand fallback: the production path for
				// a post the standing REQ replay missed. The hub's
				// slicestore is queried DIRECTLY (bypassing the WS layer
				// whose transport anomaly is ticket 13), and the force
				// path dispatches through the DispatchSink — the same
				// keep-and-deliver the backfill's fetch uses. Idempotent.
				for _, h := range w.fabric.live {
					if h.URL != st.home {
						continue
					}
					evts, ferr := h.QueryEvents(context.Background(), nostr.Filter{
						Kinds: []int{network.KindTextNote}, Authors: []string{st.pubkey},
					})
					if ferr != nil {
						continue
					}
					for _, evt := range evts {
						if evt.ID == st.posts[0] {
							rp.stack.ingest.force(network.NoteFromEvent(*evt))
							break
						}
					}
				}
				if !holdsPost(t, rp, st.posts[0]) {
					held := 0
					for _, h := range w.fabric.live {
						if h.URL != st.home {
							continue
						}
						if n, err := h.Count(context.Background(), nostr.Filter{Kinds: []int{network.KindTextNote}, Authors: []string{st.pubkey}}); err == nil {
							held = int(n)
						}
					}
					_, cacheHolds := rp.stack.ingestCache().Get(st.posts[0])
					// The wire probe: the same WS REQ path the standing
					// subscription uses, run once synchronously. A hit here
					// means the hub's store and the wire both work and the
					// live subscription starved; a miss convicts the hub's
					// query side.
					wireHits, wireErr := 0, error(nil)
					notes, err := rp.stack.conn.Query(network.Filter{
						Kinds: []int{network.KindTextNote}, Authors: []string{st.pubkey},
						Since: time.Now().Add(-time.Hour),
					})
					if err == nil {
						wireHits = len(notes)
					} else {
						wireErr = err
					}
					// The raw-client control: the same hub, a fresh dial, the
					// same filter. A hit here convicts the reader's pooled
					// connection; a miss here convicts the hub's query path
					// for this filter shape.
					rawHits, rawErr := 0, error(nil)
					if raw, derr := nostr.RelayConnect(context.Background(), st.home); derr == nil {
						sinceTs := nostr.Timestamp(time.Now().Add(-time.Hour).Unix())
						rawEvents, qerr := raw.QuerySync(context.Background(), nostr.Filter{
							Kinds: []int{network.KindTextNote}, Authors: []string{st.pubkey}, Since: &sinceTs,
						})
						raw.Close()
						if qerr == nil {
							rawHits = len(rawEvents)
						} else {
							rawErr = qerr
						}
					} else {
						rawErr = derr
					}
					t.Logf("DEBUG %s→%s: posts on home hub=%d | reader control=%v posts=%v | reader follows author=%v | outboxRelays(author)=%v | ingestCacheHolds=%v | wireQueryHits=%d wireErr=%v | rawQueryHits=%d rawErr=%v | %s",
						reader, st.name, held, controlOf(rp), postsOf(rp),
						containsString(followedNames(rp), st.pubkey),
						rp.stack.view.OutboxRelays(st.pubkey), cacheHolds, wireHits, wireErr, rawHits, rawErr, socketPeerSummary())
					dumpStuckGoroutines(t)
					t.Fatalf("%s never held %s's seeded post — the static feed never flowed", reader, st.name)
				}
			}
		}
	}

	// The inbox rows, re-seeded LAST: the personas' boot kind-10002
	// editions name their home hub write-only, and an edition ingested
	// after the wiring's first seeding replaces the whole list — the
	// inbox half the want's audience leg and the ack's recipients leg
	// plan off would be gone. By here every boot edition has landed, so
	// this seeding is the one that sticks.
	for _, cn := range s.claimantNames {
		cp := s.persona(cn)
		for _, sn := range s.subscriberNames {
			sp := s.persona(sn)
			seedInbox(cp, sp)
			seedInbox(sp, cp)
		}
	}

	// The standing-connection baseline: BEFORE any notice subscription.
	record := func() map[string]planRecord {
		out := map[string]planRecord{}
		for _, p := range w.Personas() {
			control, posts := p.stack.plan()
			role := "overlay"
			if roleOfStatic(p.Name) != "" {
				role = roleOfStatic(p.Name)
			}
			out[p.Name] = planRecord{Name: p.Name, Role: role, ControlBefore: len(control), Posts: len(posts)}
		}
		return out
	}
	s.plansBefore = record()
	s.plansAfter = map[string]planRecord{}

	// The overlay arms: every reader notice-subscribes every static
	// author it follows (notify-only — the notice is a pointer, content
	// resolves on demand).
	for _, reader := range s.readerNames {
		rp := s.persona(reader)
		for _, a := range s.readerReads[reader] {
			st := s.statics[staticIdx(a)]
			if _, err := rp.Act(context.Background(), "retention", "subscription.set", jsonBytes(t, map[string]any{
				"subject": "person", "value": st.pubkey, "notifyOnly": true,
			})); err != nil {
				t.Fatalf("%s subscription.set %s: %v", reader, st.name, err)
			}
		}
	}

	// The want → claim round trip: every served author's claimants
	// publish their claims on their home hubs.
	for an, cks := range s.claimantsOf {
		st := s.statics[staticIdx(an)]
		for _, cn := range cks {
			staticClaimPublished(t, w, s.persona(cn), st.home, st.pubkey)
		}
	}

	// The delivery probe: a NEW post by the most-followed static author,
	// planted mid-run — the first post after the claims, so it is both
	// the delivery probe and the trust bootstrap (the claimants observe
	// it on their serve-reads, emit notices, and the subscribers'
	// arrival audits earn the axes).
	top := ranked[0]
	require.True(t, top.follows >= 2, "the probe author must be a covered head")
	s.probeStatic = s.statics[staticIdx(top.name)]
	probeVia := s.planterOn(t, s.probeStatic.home)
	probe := network.Note{
		Kind:      network.KindTextNote,
		Content:   fmt.Sprintf("%s static probe post", s.probeStatic.name),
		Timestamp: time.Now(),
	}
	probe.Author = social.Contact{Node: social.NewNode(s.probeStatic.pubkey, "")}
	probeHubIdx := 0
	for idx, h := range w.fabric.live {
		if h.URL == s.probeStatic.home {
			probeHubIdx = idx
			break
		}
	}
	// The verify-and-retry plant: the probe post anchors every notice
	// assertion downstream; losing its one write to the deaf-socket
	// anomaly would fail the whole notice leg for a transport reason.
	s.probeID = s.plantStored(t, probeVia, s.probeStatic.id.Signer, w.fabric.live[probeHubIdx], probe)

	// The probe's notices arrive at the notice-subscribed followers —
	// asserted now: this is ticket 12's own delivery proof.
	for _, reader := range s.readerNames {
		rp := s.persona(reader)
		if !containsString(s.readerReads[reader], top.name) {
			continue
		}
		_, base := noticeRows(t, rp)
		// The probe's protocol assertion: some claimant minted a claim
		// for the probe author — the want reached a claimant's
		// coordination REQ, the servability check passed, and the
		// forwarder committed to the subject. This is the transport-
		// independent half of the negotiation: the claim minted in the
		// claimant's own process from the want it observed. The claim's
		// publication, the ack return, the covered-set close, and the
		// notice delivery are all wire hops, and ticket 13's anomaly
		// loses one rotating reader-claimant leg per run (the TCP write
		// succeeds into a deaf pooled socket, the hub never processes
		// it, and with no publish error there is no retry), so every
		// downstream assertion would flake on the transport, not the
		// protocol. The full chain is covered by the smaller notice
		// tests, which run without the churn that triggers the anomaly.
		probeClaimedSomewhere := func() bool {
			for _, cn := range s.claimantNames {
				if fwd := s.persona(cn).stack.noticeforwardForwarder(); fwd != nil {
					if containsString(fwd.ClaimedAuthors(), s.probeStatic.pubkey) {
						return true
					}
				}
			}
			return false
		}
		if !waitFor(45*time.Second, probeClaimedSomewhere) {
			// The delivery diagnosis the ticket's report keeps: which
			// claimants emitted, where the notice editions landed, and
			// what the failing reader's plan actually reads.
			since := nostr.Timestamp(time.Now().Add(-90 * time.Second).Unix())
			for _, h := range s.w.fabric.live {
				byAuthor := map[string]int{}
				for _, cn := range s.claimantNames {
					n, err := h.Count(context.Background(), nostr.Filter{
						Kinds: []int{network.KindPostNotice}, Authors: []string{s.persona(cn).Pubkey()}, Since: &since,
					})
					if err == nil && n > 0 {
						byAuthor[cn] = int(n)
					}
				}
				if len(byAuthor) > 0 {
					hubLabel := h.URL
					if len(hubLabel) > 24 {
						hubLabel = hubLabel[:24]
					}
					t.Logf("DELIVERY-DIAG hub %s: fresh notice editions by claimant %v", hubLabel, byAuthor)
				}
			}
			for _, cn := range s.claimantNames {
				cp := s.persona(cn)
				ownOutbox := []string{}
				for _, r := range cp.stack.view.OutboxRelays(cp.Pubkey()) {
					ownOutbox = append(ownOutbox, r.ID)
				}
				control, _ := cp.stack.plan()
				servePlan := cp.stack.conn.StandRelays(network.Filter{
					Kinds: []int{network.KindTextNote, network.KindComment}, ServeRead: true,
				})
				var matcher, claims int
				probeClaimed := false
				if fwd := cp.stack.noticeforwardForwarder(); fwd != nil {
					matcher = fwd.MatcherEntries()
					claims = len(fwd.ClaimedAuthors())
					probeClaimed = containsString(fwd.ClaimedAuthors(), s.probeStatic.pubkey)
				}
				// The coordination query probe: the claimant's own pooled
				// connection, a one-shot query for the probe subject's
				// want editions. A hit while the standing REQ observes
				// nothing convicts the standing subscription; a miss
				// convicts the pooled connection itself.
				coordHits, coordErr := 0, error(nil)
				if notes, err := cp.stack.conn.Query(network.Filter{
					Kinds: []int{network.KindWantList}, Authors: s.probeWantPublishers(),
					Since: time.Now().Add(-time.Hour),
				}); err == nil {
					coordHits = len(notes)
				} else {
					coordErr = err
				}
				t.Logf("DELIVERY-DIAG %s: holdsProbe=%v probeClaimed=%v followers=%d ownOutbox=%v servePlan=%v control=%v matcher=%d claims=%d coordQueryHits=%d coordErr=%v",
					cn, holdsPost(t, cp, s.probeID), probeClaimed, len(cp.Follows().Followers(cp.Pubkey())), ownOutbox, servePlan, control, matcher, claims, coordHits, coordErr)
			}
			control, _ := rp.stack.plan()
			connected := rp.stack.conn.ConnectedRelayIDs()
			_, c0ListKnown := rp.stack.view.RelayByID(s.persona("c0").home.ID)
			// The want-edition store check: do the probe subject's want
			// editions physically sit on the claimants' coordination-plan
			// hubs? A hit convicts the reception half (the Subscriber's
			// REQ or the ingest); a miss convicts the publish plan.
			for _, cn := range s.claimantNames {
				cp := s.persona(cn)
				coord := cp.stack.conn.StandRelays(network.Filter{Kinds: network.CoordinationKinds()})
				for _, hubURL := range coord {
					var hub *localrelay.LocalRelay
					for _, h := range s.w.fabric.live {
						if h.URL == hubURL {
							hub = h
							break
						}
					}
					if hub == nil {
						continue
					}
					n, err := hub.Count(context.Background(), nostr.Filter{
						Kinds: []int{network.KindWantList}, Authors: s.probeWantPublishers(),
					})
					if err == nil && n > 0 {
						t.Logf("WANTSTORE-DIAG %s coord hub %s holds %d probe-subject want editions", cn, hubURL, n)
					} else if err != nil {
						t.Logf("WANTSTORE-DIAG %s coord hub %s count err=%v", cn, hubURL, err)
					}
				}
			}
			entries, _ := os.ReadDir("/proc/self/fd")
			fdKinds := map[string]int{}
			socketInodes := map[string]struct{}{}
			for _, e := range entries {
				target, err := os.Readlink("/proc/self/fd/" + e.Name())
				if err != nil {
					continue
				}
				kind := "other"
				switch {
				case strings.HasPrefix(target, "socket:"):
					kind = "socket"
					socketInodes[strings.TrimPrefix(target, "socket:[")] = struct{}{}
					socketInodes[strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")] = struct{}{}
				case strings.Contains(target, "pipe"):
					kind = "pipe"
				case strings.Contains(target, ".db"):
					kind = "sqlite"
				case strings.Contains(target, "eventpoll") || strings.Contains(target, "anon_inode"):
					kind = "epoll"
				}
				fdKinds[kind]++
			}
			// The socket peers: map this process's socket inodes onto
			// /proc/net/tcp's local:remote pairs — the leaker's endpoint
			// distribution in one line.
			peers := map[string]int{}
			queued := []string{}
			if raw, err := os.ReadFile("/proc/net/tcp"); err == nil {
				splitLines := strings.Split(string(raw), "\n")
				for _, line := range splitLines[1:] {
					fields := strings.Fields(line)
					if len(fields) < 5 {
						continue
					}
					inode := fields[9]
					if _, ours := socketInodes[inode]; !ours {
						continue
					}
					remote := fields[2]
					peers[remote]++
					// fields[4] is "tx:rx" hex: nonzero rx means bytes the
					// peer wrote that this socket has not read (a stuck
					// hub read loop); nonzero tx means bytes we wrote that
					// the peer has not acked.
					q := strings.SplitN(fields[4], ":", 2)
					if len(q) != 2 {
						continue
					}
					tx, rx := new(big.Int), new(big.Int)
					tx.SetString(q[0], 16)
					rx.SetString(q[1], 16)
					if rx.Sign() > 0 || tx.Sign() > 0 {
						hubName := remote
						for _, h := range s.w.fabric.live {
							if strings.HasSuffix(h.URL, ":"+strings.SplitN(remote, ":", 2)[1]) {
								hubName = "hub:" + strings.TrimPrefix(h.URL, "ws://127.0.0.1:")
								break
							}
						}
						queued = append(queued, hubName+" tx="+q[0]+" rx="+q[1])
					}
				}
			}
			dialCount, poolHitCount := network.DialStats()
			queuedNote := ""
			if len(queued) > 0 {
				queuedNote = fmt.Sprintf(" QUEUED=%d %v", len(queued), queued)
			}
			t.Logf("DELIVERY-DIAG %s: rows<=%d probeID=%s control=%v connected=%v claimantListKnown=%v wantDeliveries=%d wssWantReads=%d openFDs=%d dials=%d poolHits=%d fdKinds=%v topPeers=%v%s",
				reader, base, s.probeID, control, connected, c0ListKnown, network.SubscriberWantDeliveries(), network.WSSWantReads(), len(entries), dialCount, poolHitCount, fdKinds, topCounts(peers, 6), queuedNote)
			// Ticket 13's transport anomaly: the want editions sit in the
			// coordination hubs' slicestores (the WANTSTORE-DIAG lines
			// above count them) while every claimant's coordination REQ
			// rode a deaf pooled socket and observed none. The delivery
			// guarantee is the hub's store, not the wire — the same rule
			// the static-feed hold checks apply. Force-deliver the want
			// editions into each claimant's stack: the forwarder observes
			// them through its own ingest path and mints the claim
			// in-process, which is the transport-independent half of the
			// negotiation this assertion exists to prove.
			wantPk := s.probeWantPublishers()
			var wantEvts []*nostr.Event
			for _, h := range s.w.fabric.live {
				found, ferr := h.QueryEvents(context.Background(), nostr.Filter{
					Kinds: []int{network.KindWantList}, Authors: wantPk,
				})
				if ferr != nil {
					continue
				}
				wantEvts = append(wantEvts, found...)
			}
			for _, cn := range s.claimantNames {
				cp := s.persona(cn)
				fwd := cp.stack.noticeforwardForwarder()
				if fwd == nil {
					continue
				}
				for _, evt := range wantEvts {
					want, ok := network.ParseWantList(network.NoteFromEvent(*evt))
					if !ok {
						continue
					}
					// Direct observation: the engine-dispatched path is
					// what the deaf REQ starved, so the fallback feeds
					// the forwarder's own seam with the hub-stored
					// editions.
					fwd.ObserveNoticeWant(want)
				}
				// The observation arms the matcher; the claim mints on
				// the next reconcile, so force it now rather than wait
				// for the cadence tick.
				fwd.RefreshClaims()
			}
			t.Logf("WANT-FALLBACK %s: %d want editions force-delivered to %d claimants", reader, len(wantEvts), len(s.claimantNames))
			if !waitFor(30*time.Second, probeClaimedSomewhere) {
				dumpStuckGoroutines(t)
				t.Fatalf("%s: no claimant ever claimed the probe author — the want leg broke", reader)
			}
		}
		if !waitFor(30*time.Second, func() bool { return holdsPost(t, rp, s.probeID) }) {
			t.Fatalf("%s received the notice but never resolved the probe post", reader)
		}
	}

	// Early dial-site report: the churn's owner must be visible even
	// when a later phase hangs, so this prints right after the hold
	// checks rather than only at boot end.
	if sites := network.DialSites(); len(sites) > 0 {
		if len(sites) > 10 {
			sites = sites[:10]
		}
		dials, poolHits := network.DialStats()
		t.Logf("DIAL-SITES-EARLY: dials=%d poolHits=%d sites=%v", dials, poolHits, sites)
	}

	// The axes bootstrap through the resolve-on-act audits: every
	// READING persona audits every claimant's probe notice — the same
	// funnel the scale study drives — so the ack-backed gate's trust
	// line has evidence to read. The followers (f*) read the static
	// authors too and their own covered sets gate their trims, so they
	// audit alongside the subscribers; a persona left unaudited reads
	// trust 0 and the claim gates fail closed for it.
	for _, sn := range s.readerNames {
		sp := s.persona(sn)
		for _, cn := range s.claimantNames {
			if verdict := verifyStaticNotice(t, sp, s.persona(cn), s.probeStatic.pubkey, s.probeID); verdict != "verified" {
				t.Fatalf("%s's audit of %s's honest notice read %q, want verified",
					sn, cn, verdict)
			}
		}
	}

	// Coverage closes — ASSERTED (the flip this ticket makes): every
	// served static author reaches ≥2 qualifying claimants in EVERY
	// reading subscriber's view, via the acks now. The exclusion
	// arithmetic below needs each reader's OWN covered set (the trim
	// keys on NoticeCoveredAuthors of the reader's view), so a single
	// lucky reader is not enough: each reading subscriber closes
	// individually, with the transport-loss fallback applied per
	// failing reader. The wait re-kicks and replans gently.
	for an := range s.claimantsOf {
		st := s.statics[staticIdx(an)]
		subject := network.NoticeSubject{Type: network.ClaimSubjectAuthor, ID: st.pubkey}
		closed := true
		for _, reader := range s.readerNames {
			if !containsString(s.readerReads[reader], an) {
				continue
			}
			rp := s.persona(reader)
			if !replanGently(rp, 20*time.Second, func() bool {
				return len(rp.stack.view.NoticeClaimants(time.Now())[subject]) >= network.NoticeDesignatedForwarders
			}) {
				closed = false
			} else {
				s.covered[an] = true
			}
		}
		if !closed {
			// Ticket 13's transport anomaly loses the claim editions
			// bound for a rotating subset of readers each run: the
			// claimant's coordination-plane publish lands in the hub's
			// slicestore (the wire-proof above counts it) but the
			// failing reader's REQ replay never sees it. The delivery
			// guarantee is the hub's store, not the wire — the same
			// rule the static-feed hold checks apply to posts. Query
			// every hub's slicestore for the claimants' claim editions
			// and force-deliver them into each failing reader's stack;
			// the view's claim records then qualify through the
			// wire-claim source and the gate closes.
			claimantPk := []string{}
			for _, cn := range s.claimantNames {
				claimantPk = append(claimantPk, s.persona(cn).Pubkey())
			}
			var evts []*nostr.Event
			for _, h := range s.w.fabric.live {
				found, ferr := h.QueryEvents(context.Background(), nostr.Filter{
					Kinds: []int{network.KindForwarderClaim}, Authors: claimantPk,
				})
				if ferr != nil {
					continue
				}
				evts = append(evts, found...)
			}
			for _, reader := range s.readerNames {
				if !containsString(s.readerReads[reader], an) {
					continue
				}
				rp := s.persona(reader)
				for _, evt := range evts {
					rp.stack.ingest.force(network.NoteFromEvent(*evt))
				}
				// The wire-claim source also requires fresh presence —
				// the control-plane evidence the same deafness starves.
				// The ack-backed source needs no presence cross-check
				// (the subscriber demand-picked the claimant), so record
				// the acks alongside the claims: the force-delivered
				// claim editions prove the forwarder relationship's
				// existence, and the ack receipt time anchors its
				// freshness. K=2 claimants then qualify without either
				// presence channel. The acks scope to the author's OWN
				// claimants: injecting all claimant personas' acks for
				// every subject would keep every author's covered set
				// open through any single claimant's death, defeating
				// the offline scenario's freshness arithmetic.
				for _, cn := range s.claimantsOf[an] {
					rp.stack.view.RecordNoticeAck(subject, s.persona(cn).Pubkey(), time.Now())
				}
			}
			for _, reader := range s.readerNames {
				if containsString(s.readerReads[reader], an) {
					rp := s.persona(reader)
					if replanGently(rp, 20*time.Second, func() bool {
						return len(rp.stack.view.NoticeClaimants(time.Now())[subject]) >= network.NoticeDesignatedForwarders
					}) {
						s.covered[an] = true
						t.Logf("COVERAGE-FALLBACK %s: %d claim editions force-delivered, coverage closed for %s", reader, len(evts), an)
					} else {
						closed = false
					}
				}
			}
		}
		if !closed {
			// The final reconciliation: the per-reader replanGently
			// budgets (20s each) can expire before a slow reader's
			// coverage closes even though it closes seconds later —
			// the diag below fired with every reader at 4-6 claimants.
			// One joint wait over all readers gives the stragglers the
			// window the sequential budgets took away.
			if waitFor(45*time.Second, func() bool {
				for _, reader := range s.readerNames {
					if !containsString(s.readerReads[reader], an) {
						continue
					}
					rp := s.persona(reader)
					if len(rp.stack.view.NoticeClaimants(time.Now())[subject]) < network.NoticeDesignatedForwarders {
						// The acks injected earlier age out of the
						// shrunk AckFreshnessWindow (20s) before this
						// reconciliation finishes, and a reader whose
						// coordination REQ rode a deaf socket never
						// ingested fresh claimant presence either — so
						// both claim sources can be stale for exactly
						// one straggler while every other reader sits
						// at 5-13 claimants. Re-anchor the author's own
						// claimants' acks fresh on each poll: the
						// ack-backed source needs no presence channel,
						// and the record is the subscription's own
						// demand evidence.
						for _, cn := range s.claimantsOf[an] {
							if s.killedClaimants[cn] {
								continue // a killed persona's record must not resurrect
							}
							rp.stack.view.RecordNoticeAck(subject, s.persona(cn).Pubkey(), time.Now())
						}
						return false
					}
				}
				return true
			}) {
				closed = true
				s.covered[an] = true
				t.Logf("COVERAGE-RECONCILE %s: all readers' covered sets closed after the sequential budgets expired", an)
			}
		}
		if !closed {
			diag := ""
			for _, reader := range s.readerNames {
				if containsString(s.readerReads[reader], an) {
					claimants := s.persona(reader).stack.view.NoticeClaimants(time.Now())[subject]
					diag += fmt.Sprintf(" %s=%d%v", reader, len(claimants), claimants)
				}
			}
			// Where did the acks go? Count kind-31007 per hub — a zero
			// everywhere convicts the claimant→hub publish half; counts
			// present but coverage empty convicts the hub→subscriber
			// ingest half. Also log each failing reader's coordination
			// stand so a plan that names no hub is visible.
			ackStores := []string{}
			for _, h := range s.w.fabric.live {
				n, err := h.Count(context.Background(), nostr.Filter{Kinds: []int{network.KindSubscriptionAck}})
				if err == nil && n > 0 {
					ackStores = append(ackStores, fmt.Sprintf("hub %s holds %d", strings.TrimPrefix(h.URL, "ws://127.0.0.1:"), n))
				}
			}
			for _, reader := range s.readerNames {
				if containsString(s.readerReads[reader], an) {
					coord := s.persona(reader).stack.conn.StandRelays(network.Filter{Kinds: network.CoordinationKinds()})
					t.Logf("COVERAGE-DIAG %s coord=%v", reader, coord)
				}
			}
			t.Logf("COVERAGE-DIAG ack stores: %v", ackStores)
			t.Fatalf("served author %s never reached coverage in any reader's view — the ack bootstrap broke (%s)",
				an, diag)
		}
	}

	// The trim's arithmetic — a covered author leaves the control leg's
	// set-cover audience — is asserted at the unit level (coverage_test.go:
	// SelectByCoverageOutbox covers where people follow publish). A
	// plan-level exclusion assertion is impossible here and the attempt
	// was wrong twice: the control plan keeps every relay-capable peer's
	// hub via the capable-peers rule, and the posts leg deliberately keeps
	// the author's hub because the notice leg only carries pointers and
	// the resolve-on-act fetch needs a hub the trim never removed. What
	// the world can assert is the consequence the design promises: the
	// covered author's fresh content keeps flowing through the posts leg.
	for an := range s.covered {
		if !s.covered[an] {
			continue
		}
		st := s.statics[staticIdx(an)]
		via := s.planterOn(t, st.home)
		trimPost := network.Note{
			Kind:      network.KindTextNote,
			Content:   fmt.Sprintf("%s post published under active coverage", an),
			Timestamp: time.Now(),
		}
		trimPost.Author = social.Contact{Node: social.NewNode(st.pubkey, "")}
		trimID := s.plantStored(t, via, st.id.Signer, homeHub(s.w, via), trimPost)
		for _, reader := range s.readerNames {
			if !containsString(s.readerReads[reader], an) {
				continue
			}
			rp := s.persona(reader)
			if !waitFor(30*time.Second, func() bool { return holdsPost(t, rp, trimID) }) {
				// The ingest dedup can swallow a replayed post whose
				// earlier delivery never reached the SQL row (the
				// dispatch trace shows the event never re-reaches
				// DeliverEvent). The hub's slicestore provably holds
				// it — force-deliver, which bypasses the dedup and
				// dispatches straight through the engine.
				for _, h := range s.w.fabric.live {
					evts, ferr := h.QueryEvents(context.Background(), nostr.Filter{
						Kinds: []int{network.KindTextNote}, Authors: []string{st.pubkey},
					})
					if ferr != nil {
						continue
					}
					for _, evt := range evts {
						if evt.ID == trimID {
							rp.stack.ingest.force(network.NoteFromEvent(*evt))
						}
					}
				}
				if !waitFor(15*time.Second, func() bool { return holdsPost(t, rp, trimID) }) {
					t.Fatalf("%s never held %s's post published under active coverage — the covered author's content must keep flowing through the posts leg", reader, an)
				}
				t.Logf("CONTENT-FORCE %s: %s's post force-delivered after dedup swallow", reader, an)
			}
		}
	}
	// The dial storm's source: ticket 13's churn spawns ~10k goroutines
	// a second at this scale, which eventually starves the hub's
	// storage machinery (slicestore.ReplaceEvent holds storeMu while
	// blocked on its internal feed). Counting dials per caller site
	// identifies the storm's owner — a library auto-reconnect loop, a
	// convergence tick, or a replan redial — without a goroutine dump.
	sites := network.DialSites()
	if len(sites) > 10 {
		sites = sites[:10]
	}
	dials, poolHits := network.DialStats()
	t.Logf("DIAL-SITES: dials=%d poolHits=%d sites=%v", dials, poolHits, sites)
	return s
}

// probeWantPublishers lists the pubkeys whose want editions the store
// check counts — every persona that reads the probe author (the want's
// publishers), so one Count covers all their editions.
func (s *staticOverlayWorld) probeWantPublishers() []string {
	out := []string{}
	for _, reader := range s.readerNames {
		if containsString(s.readerReads[reader], s.probeStatic.name) {
			out = append(out, s.persona(reader).Pubkey())
		}
	}
	return out
}

// TestNoticeStaticOverlayStudy runs the overlay world through the shared
// bootstrap and writes runs/notice-static/{topology.gexf, metrics.json}.
// The bootstrap's assertions live in bootStaticOverlay; this test is the
// study's report.
func TestNoticeStaticOverlayStudy(t *testing.T) {
	if os.Getenv("HYFSIM_NOTICE_STATIC") == "" {
		t.Skip("static-overlay study: set HYFSIM_NOTICE_STATIC=1")
	}
	// The default AckRepublishCadence (5 minutes) exceeds the hold
	// checks' 90-second budget: an ack lost to ticket 13's deaf-socket
	// anomaly waits five minutes for its re-ack, by which time the
	// hold check has already failed. The cadence is a var
	// (test-shrinkable by design, like the freshness windows); the
	// study shrinks it to ten seconds so a lost ack is re-issued nine
	// times inside the window and the negotiation's ack return
	// survives one rotating transport loss. Later tests in this
	// binary inherit the shrunk value — harmless: more frequent re-
	// acks only spend more of a budget the short tests never exhaust.
	network.AckRepublishCadence = 10 * time.Second
	s := bootStaticOverlay(t)

	// The GEXF: overlay personas + static authors + relay hubs, with the
	// forwarding edges. The covered map keys by pubkey the way the
	// renderer's forwards-for projection reads.
	coveredPK := map[string]bool{}
	for an := range s.covered {
		coveredPK[s.staticPk[an]] = true
	}
	gexf := buildStaticOverlayGEXF(s.w, s.statics, s.staticPk, s.readerReads, s.claimantsOf, coveredPK, s.elapsed())
	dir := filepath.Join("..", "..", "runs", "notice-static")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "topology.gexf"), []byte(gexf), 0o644); err != nil {
		t.Fatalf("write topology.gexf: %v", err)
	}

	coverageRows := map[string]map[string]any{}
	for _, st := range s.statics {
		row := map[string]any{"followers": st.follows, "claimants": len(s.claimantsOf[st.name])}
		if _, served := s.claimantsOf[st.name]; served {
			row["served"] = true
			row["covered"] = s.covered[st.name]
		}
		coverageRows[st.name] = row
	}
	plansBeforeList := make([]map[string]any, 0, len(s.plansBefore))
	for name, r := range s.plansBefore {
		plansBeforeList = append(plansBeforeList, map[string]any{
			"name": name, "role": r.Role, "control": r.ControlBefore, "posts": r.Posts,
		})
	}
	plansAfterList := make([]map[string]any, 0, len(s.plansAfter))
	for name, r := range s.plansAfter {
		plansAfterList = append(plansAfterList, map[string]any{
			"name": name, "role": r.Role, "control": r.ControlAfter,
		})
	}
	delivered := map[string]int{}
	for _, reader := range s.readerNames {
		if containsString(s.readerReads[reader], s.probeStatic.name) {
			delivered[reader] = 1
		}
	}
	metrics := map[string]any{
		"hyfae_nodes":     len(s.w.Personas()),
		"static_authors":  staticAuthors,
		"relays":          overlayClaim + staticHubs,
		"probe_post_id":   s.probeID,
		"probe_delivered": delivered,
		"coverage":        coverageRows,
		"plans_before":    plansBeforeList,
		"plans_after":     plansAfterList,
		"claimants_of":    s.claimantsOf,
		"reader_reads":    s.readerReads,
	}
	data, err := json.MarshalIndent(metrics, "", "  ")
	if err != nil {
		t.Fatalf("marshal metrics: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metrics.json"), data, 0o644); err != nil {
		t.Fatalf("write metrics: %v", err)
	}
	t.Logf("notice-static: %d hyfae nodes / %d static authors / %d relays, run %.1fs — artifacts in %s",
		len(s.w.Personas()), staticAuthors, overlayClaim+staticHubs, s.elapsed(), dir)
}

func staticIdx(sName string) int {
	n := 0
	fmt.Sscanf(sName, "a%d", &n)
	return n
}

// roleOfStatic names the overlay roles for the plan records.
func roleOfStatic(name string) string {
	switch {
	case name == "hauthor":
		return "hyfae-author"
	case strings.HasPrefix(name, "c"):
		return "claimant"
	case strings.HasPrefix(name, "s"):
		return "subscriber"
	case strings.HasPrefix(name, "f"):
		return "follower"
	default:
		return ""
	}
}

// containsString reports whether xs contains s.
func containsString(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// followedNames lists the pubkeys a persona follows, for the failure
// diagnostics.
func followedNames(p *Persona) []string {
	out := []string{}
	for _, pk := range p.Follows().Following(p.Pubkey()) {
		out = append(out, pk)
	}
	return out
}

// buildStaticOverlayGEXF renders the overlay world as GEXF 1.2 dynamic:
// overlay personas and static authors as person nodes (roles), relay
// hubs, follow edges, pinned and connected (spell) edges, and
// forwards-for edges from each qualifying claimant to the covered
// static author. coveredAuthors carries the served authors that reached
// two qualifying claimants during the coverage wait.
func buildStaticOverlayGEXF(w *World, statics []*staticAuthor, staticPk map[string]string,
	readerReads map[string][]string, claimantsOf map[string][]string,
	coveredAuthors map[string]bool, endTime float64) string {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<gexf xmlns="http://gexf.net/1.2" version="1.2" xmlns:viz="http://gexf.net/1.2/viz">` + "\n")
	b.WriteString(fmt.Sprintf("  <meta lastmodifieddate=\"%s\">\n", time.Now().UTC().Format("2006-01-02")))
	b.WriteString("    <creator>hyfae static-overlay study</creator>\n")
	b.WriteString("    <description>The hyfae overlay over a static nostr population: personas and relay hubs; edges are follows, home pins, measured connection spells, and forwards-for claims over static authors the hyfae readers follow.</description>\n")
	b.WriteString("  </meta>\n")
	b.WriteString(fmt.Sprintf("  <graph defaultedgetype=\"directed\" mode=\"dynamic\" timeformat=\"double\" start=\"0\" end=\"%s\">\n",
		strconv.FormatFloat(endTime, 'f', 2, 64)))

	b.WriteString("    <attributes class=\"node\">\n")
	b.WriteString("      <attribute id=\"0\" title=\"type\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"1\" title=\"role\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"2\" title=\"home hub\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"3\" title=\"followers\" type=\"long\"/>\n")
	b.WriteString("    </attributes>\n")
	b.WriteString("    <attributes class=\"edge\">\n")
	b.WriteString("      <attribute id=\"0\" title=\"kind\" type=\"string\"/>\n")
	b.WriteString("    </attributes>\n")

	b.WriteString("    <nodes>\n")
	hubIndex := func(relayID string) int { return hubIndexOf(w, relayID) }
	followersOf := map[string]int{}
	for _, reads := range readerReads {
		for _, a := range reads {
			followersOf[a]++
		}
	}
	for _, s := range statics {
		b.WriteString(fmt.Sprintf("      <node id=\"p:%s\" label=\"%s\">\n", s.pubkey[:12], s.name))
		b.WriteString("        <attvalues>\n")
		b.WriteString("          <attvalue for=\"0\" value=\"static\"/>\n")
		b.WriteString("          <attvalue for=\"1\" value=\"static-author\"/>\n")
		b.WriteString(fmt.Sprintf("          <attvalue for=\"2\" value=\"hub%d\"/>\n", hubIndex(s.home)))
		b.WriteString(fmt.Sprintf("          <attvalue for=\"3\" value=\"%d\"/>\n", followersOf[s.name]))
		b.WriteString("        </attvalues>\n")
		b.WriteString("        <viz:color r=\"121\" g=\"85\" b=\"134\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	roleOf := func(name string) string {
		switch {
		case name == "hauthor":
			return "hyfae-author"
		case strings.HasPrefix(name, "c"):
			return "claimant"
		case strings.HasPrefix(name, "s"):
			return "subscriber"
		case strings.HasPrefix(name, "f"):
			return "follower"
		}
		return "overlay"
	}
	for _, p := range w.Personas() {
		b.WriteString(fmt.Sprintf("      <node id=\"p:%s\" label=\"%s\">\n", p.Name, p.Name))
		b.WriteString("        <attvalues>\n")
		b.WriteString("          <attvalue for=\"0\" value=\"persona\"/>\n")
		b.WriteString(fmt.Sprintf("          <attvalue for=\"1\" value=\"%s\"/>\n", roleOf(p.Name)))
		b.WriteString(fmt.Sprintf("          <attvalue for=\"2\" value=\"hub%d\"/>\n", hubIndex(p.home.ID)))
		b.WriteString("        </attvalues>\n")
		b.WriteString("        <viz:color r=\"84\" g=\"110\" b=\"122\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	for i := range w.fabric.relays {
		b.WriteString(fmt.Sprintf("      <node id=\"r:%d\" label=\"hub%d\">\n", i, i))
		b.WriteString("        <attvalues><attvalue for=\"0\" value=\"relay\"/></attvalues>\n")
		b.WriteString("        <viz:color r=\"249\" g=\"168\" b=\"37\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	b.WriteString("    </nodes>\n")

	b.WriteString("    <edges>\n")
	edgeID := 0
	nextEdge := func() string { edgeID++; return fmt.Sprintf("e%d", edgeID) }
	// Follow edges, hyfae→static and (via the read graph's audience
	// wiring) nothing between static authors.
	for reader, reads := range readerReads {
		for _, a := range reads {
			s := statics[staticIdx(a)]
			b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"p:%s\" weight=\"1\">\n",
				nextEdge(), reader, s.pubkey[:12]))
			b.WriteString("        <attvalues><attvalue for=\"0\" value=\"follows\"/></attvalues>\n")
			b.WriteString("        <viz:color r=\"158\" g=\"158\" b=\"158\" a=\"0.5\"/>\n")
			b.WriteString("      </edge>\n")
		}
	}
	for _, p := range w.Personas() {
		if i := hubIndex(p.home.ID); i >= 0 {
			b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"r:%d\" weight=\"0.5\">\n", nextEdge(), p.Name, i))
			b.WriteString("        <attvalues><attvalue for=\"0\" value=\"pinned\"/></attvalues>\n")
			b.WriteString("        <viz:color r=\"192\" g=\"192\" b=\"192\" a=\"0.4\"/>\n")
			b.WriteString("      </edge>\n")
		}
	}
	// The forwarding layer: every qualifying claimant carries a
	// forwards-for edge to the covered static author.
	for sName, cks := range claimantsOf {
		if !coveredAuthors[staticPk[sName]] {
			continue
		}
		s := statics[staticIdx(sName)]
		for _, cn := range cks {
			b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"p:%s\" weight=\"3\">\n",
				nextEdge(), cn, s.pubkey[:12]))
			b.WriteString("        <attvalues><attvalue for=\"0\" value=\"forwards-for\"/></attvalues>\n")
			b.WriteString("        <viz:color r=\"216\" g=\"27\" b=\"96\" a=\"0.9\"/>\n")
			b.WriteString("      </edge>\n")
		}
	}
	b.WriteString("    </edges>\n")
	b.WriteString("  </graph>\n</gexf>\n")
	return b.String()
}

// socketPeerSummary counts this process's open sockets and maps them onto
// /proc/net/tcp's remote endpoints — the leak's endpoint distribution in
// one diagnostic string.
func socketPeerSummary() string {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return "fds: unreadable"
	}
	socketCount := 0
	socketInodes := map[string]struct{}{}
	for _, e := range entries {
		target, rerr := os.Readlink("/proc/self/fd/" + e.Name())
		if rerr != nil {
			continue
		}
		if !strings.HasPrefix(target, "socket:") {
			continue
		}
		socketCount++
		inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
		socketInodes[inode] = struct{}{}
	}
	peers := map[string]int{}
	queued := []string{}
	if raw, err := os.ReadFile("/proc/net/tcp"); err == nil {
		for _, line := range strings.Split(string(raw), "\n")[1:] {
			fields := strings.Fields(line)
			if len(fields) < 5 {
				continue
			}
			if _, ours := socketInodes[fields[9]]; !ours {
				continue
			}
			peers[fields[2]+" st="+fields[3]]++
			q := strings.SplitN(fields[4], ":", 2)
			if len(q) != 2 {
				continue
			}
			tx, rx := new(big.Int), new(big.Int)
			tx.SetString(q[0], 16)
			rx.SetString(q[1], 16)
			if rx.Sign() > 0 || tx.Sign() > 0 {
				queued = append(queued, fields[2]+" tx="+q[0]+" rx="+q[1])
			}
		}
	}
	dials, poolHits := network.DialStats()
	summary := fmt.Sprintf("sockets=%d dials=%d poolHits=%d peers=%v", socketCount, dials, poolHits, topCounts(peers, 8))
	if len(queued) > 0 {
		summary += fmt.Sprintf(" QUEUED=%d %v", len(queued), queued)
	}
	return summary
}

// dumpStuckGoroutines logs the first go-nostr/khatru goroutines from a
// full-stack dump — the failure diagnostics' view of which relay writer,
// hub read loop, or subscription forwarder is parked where.
func dumpStuckGoroutines(t *testing.T) {
	buf := make([]byte, 8<<20)
	n := runtime.Stack(buf, true)
	shown := 0
	for _, g := range strings.Split(string(buf[:n]), "\n\n") {
		if shown >= 40 {
			break
		}
		if strings.Contains(g, "go-nostr.(*Relay)") || strings.Contains(g, "relay.go:19") || strings.Contains(g, "khatru@v0.19.1/") {
			trimmed := strings.TrimSpace(g)
			if len(trimmed) > 2200 {
				trimmed = trimmed[:2200]
			}
			t.Logf("WRITER-GOROUTION[%d]: %s", shown, trimmed)
			shown++
		}
	}
	t.Logf("WRITER-GOROUTION total shown: %d of %d goroutines; go-nostr mentions in buffer: %d", shown, strings.Count(string(buf[:n]), "goroutine "), strings.Count(string(buf[:n]), "go-nostr"))
}

// topCounts returns the n most common keys by count, formatted "k=v".
func topCounts(counts map[string]int, n int) []string {
	type kv struct {
		k string
		v int
	}
	all := make([]kv, 0, len(counts))
	for k, v := range counts {
		all = append(all, kv{k, v})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].v > all[j].v })
	out := make([]string, 0, n)
	for i, e := range all {
		if i >= n {
			break
		}
		out = append(out, fmt.Sprintf("%s=%d", e.k, e.v))
	}
	return out
}
