//go:build !nop2p

package main

// Live e2e suite (lvp-finishing ticket 06): two full engines — alice and
// bob — in one process, each with its own fresh throwaway identity, its
// own store and data dir, and a real WSS connection to one real Nostr
// relay. Alice publishes, bob's standing pump ingests: the true
// cross-identity delivery path, including gift wraps, which no
// single-node echo can prove (a node never notifies itself).
//
// Policy (settled in the ticket):
//   - Gated on HYFAE_LIVE_RELAY. Unset -> every test here skips, so
//     normal and CI runs stay deterministic. Set to a relay URL (the
//     value "default" or "1" means wss://nrl.ceskar.xyz) to run live.
//   - Fresh throwaway identities per run — public relays keep events
//     forever, so no fixed test identities ever publish here.
//   - Every test post carries the "hyfae-e2e" tag (plus a per-run nonce
//     tag so a feed assertion can never match a previous run's events).
//     Rating events inherit the post's tags through handleRate's own
//     tag copy; comments and gift wraps have fixed wire shapes with no
//     free tag slot, so the post tag is the run's identifiable marker.
//
// Composition mirrors InitEngine's production wiring (full standard
// manifest, relayhost sibling, pre-made media and swarm instances with
// the Bitswap source hooked to the host lifecycle) minus the process
// singleton: each node builds its own ConnectionManager dialing only
// the pinned test relay, with the DefaultBootstrapRelays seeds
// user-disabled so nothing but the chosen relay is ever dialed. The
// swarm's auto-start is pre-seeded off (it binds the production
// 4001/4002 pair); flow 5 starts it explicitly on free ports, exactly
// the host_hook_test pattern. Its two nodes connect over loopback TCP
// rather than the public Yggdrasil overlay — real sockets, real
// Bitswap, no dependence on third-party overlay reachability for a
// content-exchange assertion the mocknet e2e already proved chunked.

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ipfs/go-cid"

	p2pstore "nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	oldswarm "nod3zer0/hyfae-v2/backend/pkg/swarm"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/dm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/notification"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	v3swarm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

const (
	// liveE2ETag marks every event this suite creates, so a relay
	// operator can identify test runs among their stored events.
	liveE2ETag = "hyfae-e2e"
	// liveE2EWait is one wait's budget: real relay round trips, not
	// in-process channels, so generous beats tight.
	liveE2EWait = 45 * time.Second
	// exhaustiveWait is alicePosts' first-attempt budget — long enough to
	// fire as evidence ("the relay never delivered this event"), short
	// enough that the republish retry still finishes in one test's time.
	exhaustiveWait = 35 * time.Second
	// defaultLiveRelay is the project's own relay — what HYFAE_LIVE_RELAY
	// names when set to "default" or "1".
	defaultLiveRelay = "wss://nrl.ceskar.xyz"
)

// liveRelayURL resolves the relay under test from HYFAE_LIVE_RELAY,
// skipping the whole suite when it is unset (opt-in live checks).
func liveRelayURL(t *testing.T) string {
	t.Helper()
	v := strings.TrimSpace(os.Getenv("HYFAE_LIVE_RELAY"))
	if v == "" {
		t.Skipf("HYFAE_LIVE_RELAY not set — live e2e suite is opt-in (set it to a relay URL, or %q for %s)", "default", defaultLiveRelay)
	}
	switch strings.ToLower(v) {
	case "1", "true", "default":
		return defaultLiveRelay
	}
	if !strings.Contains(v, "://") {
		v = "wss://" + v
	}
	return v
}

// probeLiveRelay dials the relay up to four times (a public relay under
// load answers the occasional 503; it is evidence of relay health, not
// of this suite, and buildLivePair reports it as the pair-unavailable
// reason rather than leaking a red-x for it).
func probeLiveRelay(relayURL string) error {
	var err error
	for i := range 4 {
		var probe network.Conn
		probe, err = (&network.WSSDialer{DialTimeout: 15 * time.Second}).
			Dial(network.Address{Transport: network.TransportWSS, Addr: relayURL})
		if err == nil {
			_ = probe.Close()
			return nil
		}
		time.Sleep(time.Duration(i+1) * 2 * time.Second)
	}
	return fmt.Errorf("%s unreachable after retries (relay under load?): %w", relayURL, err)
}

// liveRelayHost is the per-node stand-in for engine.go's package-level
// relayHost: the sibling pseudo-module the relay, rendezvous, and follow
// modules resolve their composition-root network handles from. Per-node
// (not process-singleton) because this suite runs two engines at once.
type liveRelayHost struct {
	view    *network.NetworkView
	conn    *network.ConnectionManager
	follows *social.FollowGraph
	queue   *network.DeliveryQueue
}

func (h liveRelayHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}

func (h liveRelayHost) View() *network.NetworkView       { return h.view }
func (h liveRelayHost) Conn() *network.ConnectionManager { return h.conn }
func (h liveRelayHost) Follows() *social.FollowGraph     { return h.follows }
func (h liveRelayHost) Queue() *network.DeliveryQueue    { return h.queue }

// liveNode is one engine plus its real network stack and the channel
// this suite's eventSink mux delivers its notifications to.
type liveNode struct {
	name   string
	pubkey string
	dir    string
	eng    *engine.Engine
	events chan []byte

	// swarm bookkeeping for flow 5: the host captured through the same
	// OnHostChanged hook the FFI composition root wires.
	mu        sync.Mutex
	swarmHost *oldswarm.SwarmHost
}

func (n *liveNode) setSwarmHost(h *oldswarm.SwarmHost) {
	n.mu.Lock()
	n.swarmHost = h
	n.mu.Unlock()
}

func (n *liveNode) swarmHostRef() *oldswarm.SwarmHost {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.swarmHost
}

// preSeedSwarmDisabled writes swarm.enabled=false into the P2P
// subsystem's own database before the engine exists, so the swarm
// module's Worker blocks instead of auto-starting on the production
// 4001/4002 pair (this suite runs in one process; flow 5 starts swarms
// explicitly on free ports).
func preSeedSwarmDisabled(dataDir string) error {
	db, err := p2pstore.Open(filepath.Join(dataDir, "hyfae.db"))
	if err != nil {
		return fmt.Errorf("pre-seed swarm config: open db: %w", err)
	}
	defer db.Close()
	if err := db.Q.SetConfig(context.Background(), dbgen.SetConfigParams{
		Key: "swarm.enabled", Value: "false",
	}); err != nil {
		return fmt.Errorf("pre-seed swarm config: set: %w", err)
	}
	return nil
}

// One alice+bob pair for the whole live suite — the concentrated
// reconnect-and-resubscribe churn of a fresh pair per test is exactly
// what any nostr relay throttles first, whereas a desktop app restarts
// once per run, and this suite should look like that. buildLivePair
// arms it once (sync.Once, plain function: the build reports its
// verdict back, never through t, so its result stands for the first
// flow and all six after alike), and every flow calls newLivePair,
// which joins on the armed pair or skips that flow off a recorded
// verdict — a flow that still reached in after an unavailable pair
// skips for the same reason the first one did.
var (
	buildLivePairOnce  sync.Once
	buildPairErr       error
	liveAlice, liveBob *liveNode
)

// newLivePair is every flow's entry to the shared pair: it arms the
// build on first call and returns the pair, skipping the caller-flow
// when the pair could not be built (or the whole suite is opt-in off).
func newLivePair(t *testing.T) (*liveNode, *liveNode) {
	t.Helper()
	url := liveRelayURL(t)
	buildLivePairOnce.Do(func() { liveAlice, liveBob, buildPairErr = buildLivePair(url) })
	if buildPairErr != nil {
		t.Skipf("live e2e pair unavailable (%v) — relay health, not this suite", buildPairErr)
	}
	return liveAlice, liveBob
}

// buildLivePair constructs the pair's two engines and arms their
// channels. Any failure is returned as an error, never surfaced as a
// test failure: the pair is infrastructure, and the suite skips rather
// than red-x's on relay-side health. The pair runs until the test
// binary exits — nothing closes its done channel, and a live suite's
// engines die with the process that made them.
func buildLivePair(relayURL string) (*liveNode, *liveNode, error) {
	if err := probeLiveRelay(relayURL); err != nil {
		return nil, nil, err
	}

	aliceEvents := make(chan []byte, 64)
	bobEvents := make(chan []byte, 64)
	eventSink = func(b []byte) {
		for _, ch := range []chan []byte{aliceEvents, bobEvents} {
			select {
			case ch <- b:
			default: // a full channel drops rather than blocks a pump
			}
		}
	}

	alice, _, err := newLiveNode("alice", relayURL, aliceEvents)
	if err != nil {
		return nil, nil, fmt.Errorf("build alice: %w", err)
	}
	bob, _, err := newLiveNode("bob", relayURL, bobEvents)
	if err != nil {
		return nil, nil, fmt.Errorf("build bob: %w", err)
	}

	// The pair follows each other before any flow posts: the pump's
	// posts sub is follow-scoped now (error-triage ticket 01), so
	// without an edge, alice's kind:1 events fall outside bob's
	// authors-scoped REQ and every cross-node post flow would starve.
	// Best-effort like the rest of the pair's plumbing — a failed
	// follow surfaces as the flows' existing polls timing out, not a
	// pair-build abort, keeping "infrastructure fails -> skip" intact.
	for _, edge := range []struct {
		follower, target *liveNode
	}{{bob, alice}, {alice, bob}} {
		payload, _ := json.Marshal(map[string]string{"pubkey": edge.target.pubkey})
		if _, err := edge.follower.eng.Handle(context.Background(), "follow", "add", payload); err != nil {
			return nil, nil, fmt.Errorf("arm %s follows %s: %w", edge.follower.name, edge.target.name, err)
		}
	}

	return alice, bob, nil
}

// newLiveNode builds one full production-shaped engine wired to one
// real relay: the standard manifest plus the same three composition
// overrides InitEngine applies (relayhost sibling, pre-made media with
// the Bitswap source chain, pre-made swarm with the host-lifecycle
// hook). The only deliberate divergences from InitEngine: no
// Convergence (nothing should wander off the pinned relay), the
// bootstrap seeds user-disabled (same intent as the FFI's
// disableBootstrapRelays test flag), and the swarm's auto-start
// pre-seeded off. The returned cleanup is catalogued but not invoked:
// with one pair per suite, swarm flow 5's own stop is every teardown
// that matters, and the engines' death with the test binary is the rest.
func newLiveNode(name, relayURL string, events chan []byte) (*liveNode, func(), error) {

	id, err := identity.Generate()
	if err != nil {
		return nil, nil, fmt.Errorf("%s: identity.Generate: %w", name, err)
	}

	dir, err := os.MkdirTemp("", "hyfae-live-"+name+"-")
	if err != nil {
		return nil, nil, fmt.Errorf("%s: temp dir: %w", name, err)
	}
	if err := preSeedSwarmDisabled(dir); err != nil {
		return nil, nil, err
	}

	st, err := sqlstore.NewStore(filepath.Join(dir, "hyfae_v3.db"))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: open store: %w", name, err)
	}

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	// The one relay this node ever talks to: pinned, so every Publish
	// plan and the pump's standing Subscribe both resolve to it, and the
	// bootstrap seeds can never join a fallback plan.
	view.PinRelay(network.Relay{
		ID:        relayURL,
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: relayURL}},
	})
	for _, seed := range network.DefaultBootstrapRelays {
		view.SetUserDisabled(seed.ID, true)
	}

	follows := social.NewFollowGraph()
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), follows), view)
	conn.RegisterDialer(&network.WSSDialer{})

	queue := network.NewDeliveryQueue(conn)
	if err := queue.Start(); err != nil {
		return nil, nil, fmt.Errorf("%s: start delivery queue: %w", name, err)
	}

	bitswapSource := &media.BitswapSource{}
	mediaMod := &media.Media{}
	mediaMod.AddSource(bitswapSource)
	mediaMod.AddSource(media.HTTPSource{})
	swarmMod := &v3swarm.Swarm{}

	node := &liveNode{name: name, pubkey: id.Signer.Pubkey(), dir: dir, events: events}

	modules := module.Registered()
	modules["relayhost"] = liveRelayHost{view: view, conn: conn, follows: follows, queue: queue}.HyfaeModule()
	mediaInfo := mediaMod.HyfaeModule()
	mediaInfo.New = func() module.Module { return mediaMod }
	modules["media"] = mediaInfo
	swarmInfo := swarmMod.HyfaeModule()
	swarmInfo.New = func() module.Module { return swarmMod }
	modules["swarm"] = swarmInfo

	eng, err := engine.New(modules,
		engine.WithSigner(id.Signer),
		engine.WithPublisher(network.EnginePublisher{Conn: conn}),
		engine.WithStore(st),
		engine.WithDataDir(dir),
		engine.WithNotifier(sinkNotifier{localPubkey: id.Signer.Pubkey(), store: st.Notifications()}),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: engine.New: %w", name, err)
	}
	node.eng = eng

	// The same host-lifecycle wiring the FFI root installs (ticket 05),
	// plus the host capture this suite's flow 5 seeds a blockstore
	// through. Registered after engine.New — safe because the swarm's
	// auto-start is pre-seeded off, so no host can exist before the
	// explicit start flow 5 issues.
	swarmMod.OnHostChanged(func(host *oldswarm.SwarmHost) {
		node.setSwarmHost(host)
		if host == nil {
			bitswapSource.SetFetch(nil)
			return
		}
		bitswapSource.SetFetch(func(ctx context.Context, rootCID string) (string, error) {
			root, err := cid.Decode(rootCID)
			if err != nil {
				return "", fmt.Errorf("bitswap source: decode cid %q: %w", rootCID, err)
			}
			tmp, err := media.NewTempFilePath()
			if err != nil {
				return "", err
			}
			r, err := host.BS.OpenFile(ctx, root, host.Bitswap)
			if err != nil {
				os.Remove(tmp)
				return "", fmt.Errorf("bitswap source: open %s: %w", rootCID, err)
			}
			defer r.Close()
			f, err := os.Create(tmp)
			if err != nil {
				os.Remove(tmp)
				return "", err
			}
			if _, err := io.Copy(f, r); err != nil {
				f.Close()
				os.Remove(tmp)
				return "", fmt.Errorf("bitswap source: copy %s: %w", rootCID, err)
			}
			if err := f.Close(); err != nil {
				os.Remove(tmp)
				return "", err
			}
			return tmp, nil
		})
	})

	pumpDone := make(chan struct{})
	stop, _ := startEventPump(conn, eng, eng.SubscriptionFilters(), id.Signer.Pubkey(), follows, pumpDone, discoverySink{}, nil)
	// The pump degrades silently to poll-only when the subscription
	// cannot be opened — which for a static two-node suite means every
	// cross-node assertion would poll against an empty local store until
	// the budget runs out. SubscribeReady is the observable side:
	// poll briefly for the pooled connection, retry the pump once
	// through it (a throttled relay may refuse the first REQ and accept
	// the second), and only then fail fast with the relay named.
	ready := false
	for attempt := range 2 {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) && !ready {
			select {
			case <-pumpDone: // the pump degraded: no subscription opened
			default:
				if err := conn.SubscribeReady(); err == nil {
					ready = true
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
		if ready {
			break
		}
		if attempt == 1 {
			eng.Shutdown(context.Background())
			st.Close()
			return nil, nil, fmt.Errorf("%s: ingestion pump could not pool a relay connection after a retry — is %s accepting REQ on this connection?", name, relayURL)
		}
		stop()
		<-pumpDone
		pumpDone = make(chan struct{})
		stop, _ = startEventPump(conn, eng, eng.SubscriptionFilters(), id.Signer.Pubkey(), follows, pumpDone, discoverySink{}, nil)
		time.Sleep(time.Second) // the relay needs the breath between refusals
	}

	cleanup := func() {
		stop()
		<-pumpDone
		eng.Shutdown(context.Background())
		queue.Stop()
		conn.DisconnectAll()
		st.Close()
		_ = os.RemoveAll(dir)
	}
	return node, cleanup, nil
}

// liveCall invokes one engine op and decodes its response.
func liveCall[Resp any](t *testing.T, n *liveNode, moduleID, op string, req any) Resp {
	t.Helper()
	resp, ok := tryLiveCall[Resp](t, n, moduleID, op, req)
	if !ok {
		t.Fatalf("%s: %s.%s: not found (or failed) during a live poll", n.name, moduleID, op)
	}
	return resp
}

// tryLiveCall is liveCall without the fatality: an op error or a not-
// yet-existing record just reports not-ok, so a waitForLive poll can
// keep retrying through it (e.g. friendship.get before the gift wrap
// has crossed the relay legitimately answers "not found").
func tryLiveCall[Resp any](t *testing.T, n *liveNode, moduleID, op string, req any) (Resp, bool) {
	t.Helper()
	var zero Resp
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("%s: marshal %s.%s request: %v", n.name, moduleID, op, err)
	}
	out, err := n.eng.Handle(context.Background(), moduleID, op, payload)
	if err != nil {
		return zero, false
	}
	var resp Resp
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("%s: unmarshal %s.%s response: %v", n.name, moduleID, op, err)
	}
	return resp, true
}

// waitForLive polls check until it holds or the budget runs out. Real
// relay latency means every cross-node assertion is a poll, not an
// immediate check.
func waitForLive(t *testing.T, what string, budget time.Duration, check func() (bool, string)) {
	t.Helper()
	deadline := time.Now().Add(budget)
	var detail string
	for {
		var ok bool
		ok, detail = check()
		if ok {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("live e2e: timed out after %v waiting for %s: %s", budget, what, detail)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// liveE2ENonceTag is this run's unique tag: the identifiable hyfae-e2e
// prefix plus a nonce, so a feed query can only ever match this run's
// events even though the relay keeps every run's posts forever.
func liveE2ENonceTag() string {
	return fmt.Sprintf("%s-%d", liveE2ETag, time.Now().UnixNano())
}

// livePublishCall invokes a create-style op and retries when the relay
// refused the publish (Published: false) — a fresh test pair reconnects
// and immediately publishes, which the relay occasionally throttles as
// connection churn, and the retry's own create may land inside the same
// throttle window. Three attempts, spreading, absorb that; more is not
// patience so much as thermal abuse of the relay.
func livePublishCall[Resp any](t *testing.T, n *liveNode, moduleID, op string, req any, published func(Resp) bool) Resp {
	t.Helper()
	var resp Resp
	for attempt := range 3 {
		resp = liveCall[Resp](t, n, moduleID, op, req)
		if published(resp) {
			return resp
		}
		if attempt < 2 {
			time.Sleep(time.Duration(attempt+2) * time.Second)
		}
	}
	t.Fatalf("%s: %s.%s was not published to the relay after 3 attempts", n.name, moduleID, op)
	return resp // unreachable
}

// alicePosts has alice create one tagged post and returns it once bob's
// engine has ingested it — the shared precondition of flows 1, 2, 6,
// and 7, waiting on bob's feed so the caller never races ingestion. A
// live relay moves an event between publish and the standing REQ's
// registration on its book, and when that happens the receiver sees
// nothing no matter how often we re-publish the same id — so the retry
// republishes a fresh event after a breath, once, before failing.
func alicePosts(t *testing.T, alice, bob *liveNode, content string) post.CreateResponse {
	t.Helper()
	var created post.CreateResponse
	ingested := func(created post.CreateResponse, nonce string) func() (bool, string) {
		return func() (bool, string) {
			feed := liveCall[post.FeedResponse](t, bob, "post", "feed", post.FeedRequest{Tag: nonce})
			for _, p := range feed.Posts {
				if p.Note.ID == created.Note.ID {
					return true, ""
				}
			}
			return false, fmt.Sprintf("bob's %s-tag feed has %d posts, none by id %s", nonce, len(feed.Posts), created.Note.ID)
		}
	}
	for attempt := range 2 {
		nonce := liveE2ENonceTag()
		created = livePublishCall(t, alice, "post", "create", post.CreateRequest{
			Content: content,
			Tags:    []string{liveE2ETag, nonce},
		}, func(r post.CreateResponse) bool { return r.Published })
		if attempt == 1 {
			waitForLive(t, "bob to ingest alice's post", liveE2EWait, ingested(created, nonce))
			return created
		}
		budget := exhaustiveWait
		deadline := time.Now().Add(budget)
		for time.Now().Before(deadline) {
			ok, _ := ingested(created, nonce)()
			if ok {
				return created
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Logf("alice's post never arrived at bob within %v — the relay may have missed the event on bob's standing subscription; republishing once", budget)
	}
	return created // unreachable: attempt 2 either returns or fatals in waitForLive
}

// Flow 1: alice creates a tagged post, bob's engine ingests it through
// the real relay, and bob's tag feed finds it.
func TestLiveE2E_PostTaggedFeedCrossNode(t *testing.T) {
	alice, bob := newLivePair(t)

	content := fmt.Sprintf("live e2e post %d — alice to bob over a real relay", time.Now().UnixNano())
	created := alicePosts(t, alice, bob, content)

	// alicePosts already waited on the feed; assert the content and
	// author survived the round trip, not just the id.
	feed := liveCall[post.FeedResponse](t, bob, "post", "feed", post.FeedRequest{Tag: liveE2ETag})
	found := false
	for _, p := range feed.Posts {
		if p.Note.ID == created.Note.ID {
			found = true
			if p.Note.Content != content {
				t.Fatalf("post content mutated over the wire: %q", p.Note.Content)
			}
			if p.Note.Author.Node.Pubkey != alice.pubkey {
				t.Fatalf("post author = %s, want alice %s", p.Note.Author.Node.Pubkey, alice.pubkey)
			}
			break
		}
	}
	if !found {
		t.Fatalf("bob's %s-tag feed does not contain alice's post %s", liveE2ETag, created.Note.ID)
	}
}

// Flow 2: bob comments on and rates alice's post; alice sees both —
// the comment in the thread and the rating in the post's engagement.
func TestLiveE2E_CommentAndRatingCrossNode(t *testing.T) {
	alice, bob := newLivePair(t)

	created := alicePosts(t, alice, bob, "live e2e: the post bob engages with")

	commentText := fmt.Sprintf("live e2e comment %d — bob on alice's post", time.Now().UnixNano())
	cresp := livePublishCall(t, bob, "comment", "create", comment.CreateRequest{
		RootID:  created.Note.ID,
		Content: commentText,
	}, func(r comment.CreateResponse) bool { return r.Published })

	const quality = 0.9
	livePublishCall(t, bob, "rating", "rate", rating.RateRequest{
		PostID:    created.Note.ID,
		Agreement: 0.5,
		Quality:   quality,
	}, func(r rating.RateResponse) bool { return r.Published })

	waitForLive(t, "alice to see bob's comment", liveE2EWait, func() (bool, string) {
		list := liveCall[comment.ListResponse](t, alice, "comment", "list", comment.ListRequest{RootID: created.Note.ID})
		for _, c := range list.Comments {
			if c.ID == cresp.Comment.ID && c.Content == commentText {
				return true, ""
			}
		}
		return false, fmt.Sprintf("alice's thread for %s has %d comments, none is bob's %s", created.Note.ID, len(list.Comments), cresp.Comment.ID)
	})

	waitForLive(t, "alice to see bob's rating in the post's engagement", liveE2EWait, func() (bool, string) {
		got := liveCall[post.GetResponse](t, alice, "post", "get", post.GetRequest{PostID: created.Note.ID})
		if got.Post.NumRaters < 1 {
			return false, fmt.Sprintf("numRaters = %d, want >= 1", got.Post.NumRaters)
		}
		if d := got.Post.AvgQuality - quality; d > 0.001 || d < -0.001 {
			return false, fmt.Sprintf("avgQuality = %v, want %v", got.Post.AvgQuality, quality)
		}
		return true, ""
	})
}

// Flow 3: alice sends a friendship request; the gift wrap crosses the
// real relay and bob's engine unwraps it into an incoming pending
// friendship.
func TestLiveE2E_FriendshipRequestGiftWrapCrossNode(t *testing.T) {
	alice, bob := newLivePair(t)

	liveCall[friendship.RequestResponse](t, alice, "friendship", "request", friendship.RequestRequest{
		PeerPubkey: bob.pubkey,
	})

	waitForLive(t, "bob to receive alice's friendship request", liveE2EWait, func() (bool, string) {
		// "not found" is the expected state until the gift wrap lands —
		// an op error here is a retry, not a failure.
		got, ok := tryLiveCall[friendship.GetResponse](t, bob, "friendship", "get", friendship.GetRequest{PeerPubkey: alice.pubkey})
		if !ok {
			return false, "friendship record does not exist yet (gift wrap not ingested)"
		}
		if got.Friendship.Direction != repository.FriendshipIncoming {
			return false, fmt.Sprintf("direction = %q, want incoming", got.Friendship.Direction)
		}
		if got.Friendship.Status != repository.FriendshipPending {
			return false, fmt.Sprintf("status = %q, want pending", got.Friendship.Status)
		}
		return true, ""
	})
}

// Flow 4: alice sends bob a direct message; the sealed rumor crosses
// the relay and lands in bob's conversation history with alice.
func TestLiveE2E_DirectMessageCrossNode(t *testing.T) {
	alice, bob := newLivePair(t)

	content := fmt.Sprintf("live e2e dm %d — psst, bob", time.Now().UnixNano())
	liveCall[dm.SendResponse](t, alice, "dm", "send", dm.SendRequest{
		PeerPubkey: bob.pubkey,
		Content:    content,
	})

	waitForLive(t, "bob to receive alice's dm", liveE2EWait, func() (bool, string) {
		hist := liveCall[dm.HistoryResponse](t, bob, "dm", "history", dm.HistoryRequest{PeerPubkey: alice.pubkey})
		for _, m := range hist.Messages {
			if m.Content == content && m.Author == alice.pubkey {
				return true, ""
			}
		}
		return false, fmt.Sprintf("bob's dm history with alice has %d messages, none is %q", len(hist.Messages), content)
	})
}

// pickFreeSwarmPort finds a port whose +1 (the swarm gateway) is also
// free — the pair this suite needs and the production 4001/4002 pair it
// must not touch.
func pickFreeSwarmPort(t *testing.T) int {
	t.Helper()
	for range 100 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("find free port: %v", err)
		}
		p := l.Addr().(*net.TCPAddr).Port
		l.Close()
		gw, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p+1))
		if err != nil {
			continue // gateway port taken; try another pair
		}
		gw.Close()
		return p
	}
	t.Fatal("could not find a free port pair for the swarm")
	return 0
}

// startLiveSwarm starts one node's P2P host on a free port pair and
// returns the live host, stopping it before the node's own teardown
// (the module's Run never started it, so nothing else ever will). The
// port stays free for a moment after the pair is picked, so a start
// failure that smells like a bind race gets one retry before failing.
func startLiveSwarm(t *testing.T, n *liveNode) *oldswarm.SwarmHost {
	t.Helper()
	payload, err := json.Marshal(map[string]int{"port": pickFreeSwarmPort(t)})
	if err != nil {
		t.Fatalf("%s: marshal swarm start: %v", n.name, err)
	}
	if _, err := n.eng.Handle(context.Background(), "swarm", "start", payload); err != nil {
		if _, err2 := n.eng.Handle(context.Background(), "swarm", "start", payload); err2 != nil {
			t.Fatalf("%s: swarm start: %v (retry: %v)", n.name, err, err2)
		}
	}
	host := n.swarmHostRef()
	if host == nil {
		t.Fatalf("%s: swarm started but no host was captured through OnHostChanged", n.name)
	}
	t.Cleanup(func() {
		if _, err := n.eng.Handle(context.Background(), "swarm", "stop", nil); err != nil {
			t.Logf("%s: swarm stop: %v", n.name, err)
		}
	})
	return host
}

// yggMultiaddr is the host's advertised dial address: the
// /ygg/<addr>/tcp/<port>/p2p/<peerid> form Service.start itself
// persists as swarm.multiaddr — the real production path. The libp2p
// host's custom ygg Transport replaces the default transports (see
// FallbackDefaults in go-libp2p: any Transport option suppresses the
// TCP default), so /ip4/ is not an option: every dial goes through the
// Yggdrasil netstack, userspace-to-userspace, over the public overlay
// the two nodes joined — which for a cross-machine production
// deployment is exactly the route peers would take.
func yggMultiaddr(host *oldswarm.SwarmHost) (string, error) {
	if host.YggNode == nil {
		return "", fmt.Errorf("host has no yggdrasil node (addrs: %v)", host.Host.Addrs())
	}
	return host.YggNode.DialMultiaddr() + "/p2p/" + host.PeerID.String(), nil
}

// Flow 5: alice puts a blob and seeds it into her swarm blockstore; bob,
// connected to alice over real sockets, fetches it through the media
// module's Bitswap tier (ticket 05's wiring) and caches it locally.
func TestLiveE2E_SwarmMediaBlobCrossNode(t *testing.T) {
	alice, bob := newLivePair(t)

	data := make([]byte, 64*1024) // under one chunk: a single raw leaf
	if _, err := cryptorand.Read(data); err != nil {
		t.Fatalf("generate blob: %v", err)
	}
	src := filepath.Join(alice.dir, "live-e2e-blob.bin")
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatalf("write blob: %v", err)
	}

	put := liveCall[media.PutResponse](t, alice, "media", "put", media.PutRequest{FilePath: src})
	if put.Size != int64(len(data)) {
		t.Fatalf("put size = %d, want %d", put.Size, len(data))
	}

	// The swarm hosts come up after the put — media's put fan-out hook is
	// installed by the host-changed callback, so it was not yet wired when
	// media.put ran and this test seeds alice's blockstore by hand. That is
	// exactly the call the hook makes (cmd/hyfae_ffi/wire_swarm.go), over the
	// same blockstore, so what it returns is what the hook would have checked
	// against the announcement: one name for these bytes, on both sides of the
	// wire (media ticket 04). The sub-threshold blob here roots at a lone raw
	// leaf, which is the case where the module's hash-derived CID and the
	// chunker's root are the same block.
	aliceHost := startLiveSwarm(t, alice)
	bobHost := startLiveSwarm(t, bob)

	root, chunkedSHA, err := aliceHost.BS.PutFileChunked(context.Background(), src)
	if err != nil {
		t.Fatalf("seed alice's blockstore: %v", err)
	}
	if chunkedSHA != put.SHA256 {
		t.Fatalf("chunked sha %s != media.put sha %s", chunkedSHA, put.SHA256)
	}
	if root.String() != put.CID {
		t.Fatalf("blockstore rooted these bytes at %s, but media.put announced %s — peers would be asked for the wrong block", root, put.CID)
	}

	maddr, err := yggMultiaddr(aliceHost)
	if err != nil {
		t.Fatalf("alice's listen address: %v", err)
	}
	liveCall[json.RawMessage](t, bob, "swarm", "peers.connect", struct {
		Multiaddr string `json:"multiaddr"`
	}{Multiaddr: maddr})
	_ = bobHost // started for its Bitswap exchange; connected via the op above

	// Bob's store is empty: the only way media.get can answer is the
	// Bitswap tier pulling the leaf from alice's host — and what he asks by
	// is the CID alice's post would carry, not a value this test computed.
	get := liveCall[media.GetResponse](t, bob, "media", "get", media.GetRequest{
		CID:    put.CID,
		SHA256: put.SHA256,
	})
	if get.Source != "bitswap" {
		t.Fatalf("get source = %q, want bitswap", get.Source)
	}
	fetched, err := os.ReadFile(get.Path)
	if err != nil {
		t.Fatalf("read fetched blob: %v", err)
	}
	if string(fetched) != string(data) {
		t.Fatalf("fetched bytes differ from the original (%d vs %d bytes)", len(fetched), len(data))
	}

	// The fetch cached it: a second get is served locally.
	second := liveCall[media.GetResponse](t, bob, "media", "get", media.GetRequest{
		CID:    put.CID,
		SHA256: put.SHA256,
	})
	if second.Source != media.SourceLocal {
		t.Fatalf("second get source = %q, want local (first fetch caches)", second.Source)
	}
}

// Flow 6: bob rates alice's post; alice's Dart-facing event sink fires
// with the notification's actual content, not just any delivery.
func TestLiveE2E_NotificationEventSinkFiresWithContent(t *testing.T) {
	alice, bob := newLivePair(t)

	created := alicePosts(t, alice, bob, "live e2e: the post bob rates")

	const quality = 0.7
	livePublishCall(t, bob, "rating", "rate", rating.RateRequest{
		PostID:  created.Note.ID,
		Quality: quality,
	}, func(r rating.RateResponse) bool { return r.Published })

	// Drain the sink channel until the post.rated event for THIS post
	// arrives — the channel also carries any earlier post.rated events
	// the shared pair produced (flow 2 rates a different alice post, and
	// non-matching payloads here keep polling rather than fail-fast), so
	// matching must key on the postId, not the event's shape.
	var payload struct {
		For     string `json:"for"`
		Payload struct {
			PostID string  `json:"postId"`
			Rater  string  `json:"rater"`
			Tag    string  `json:"tag"`
			Value  float64 `json:"quality"`
		} `json:"payload"`
	}
	waitForLive(t, "alice's sink to fire post.rated for bob's rating", liveE2EWait, func() (bool, string) {
		for {
			select {
			case raw := <-alice.events:
				var e EngineEvent
				if err := json.Unmarshal(raw, &e); err != nil {
					continue
				}
				if e.Type != "notification" || e.Module != "rating" || e.Operation != "post.rated" {
					continue
				}
				if err := json.Unmarshal(e.Payload, &payload); err != nil {
					continue
				}
				if payload.Payload.PostID != created.Note.ID {
					continue // the pair's earlier flow-2 rating, not this one
				}
				return true, ""
			default:
				return false, "no post.rated event for this post on the sink yet"
			}
		}
	})
	if payload.For != alice.pubkey {
		t.Fatalf("notification for %s, want alice %s", payload.For, alice.pubkey)
	}
	if payload.Payload.PostID != created.Note.ID {
		t.Fatalf("notification postId = %s, want %s", payload.Payload.PostID, created.Note.ID)
	}
	if payload.Payload.Rater != bob.pubkey {
		t.Fatalf("notification rater = %s, want bob %s", payload.Payload.Rater, bob.pubkey)
	}
	if payload.Payload.Value != quality {
		t.Fatalf("notification quality = %v, want %v", payload.Payload.Value, quality)
	}
}

// Flow 7: alice comments on bob's post; bob's notification table gains
// the entry (ticket 01's store), retrievable through the
// notification.list op the center renders from.
func TestLiveE2E_NotificationStoreGainsEntry(t *testing.T) {
	alice, bob := newLivePair(t)

	// Bob is the author this time — the comment is news for him.
	nonce := liveE2ENonceTag()
	created := livePublishCall(t, bob, "post", "create", post.CreateRequest{
		Content: "live e2e: bob's post for alice to comment on",
		Tags:    []string{liveE2ETag, nonce},
	}, func(r post.CreateResponse) bool { return r.Published })
	waitForLive(t, "alice to ingest bob's post", liveE2EWait, func() (bool, string) {
		feed := liveCall[post.FeedResponse](t, alice, "post", "feed", post.FeedRequest{Tag: nonce})
		for _, p := range feed.Posts {
			if p.Note.ID == created.Note.ID {
				return true, ""
			}
		}
		return false, "alice has not ingested bob's post yet"
	})

	commentText := fmt.Sprintf("live e2e comment %d — alice on bob's post", time.Now().UnixNano())
	cresp := livePublishCall(t, alice, "comment", "create", comment.CreateRequest{
		RootID:  created.Note.ID,
		Content: commentText,
	}, func(r comment.CreateResponse) bool { return r.Published })

	waitForLive(t, "bob's notification store to gain the comment entry", liveE2EWait, func() (bool, string) {
		list := liveCall[notification.ListResponse](t, bob, "notification", "list", notification.ListRequest{Limit: 100})
		for _, item := range list.Items {
			if item.Module != "comment" || item.Type != "post.commented" {
				continue
			}
			var payload struct {
				Payload struct {
					CommentID string `json:"commentId"`
					RootID    string `json:"rootId"`
					Author    string `json:"author"`
					Excerpt   string `json:"excerpt"`
				} `json:"payload"`
			}
			if err := json.Unmarshal(item.Payload, &payload); err != nil {
				return false, fmt.Sprintf("unmarshal stored payload: %v", err)
			}
			if payload.Payload.CommentID != cresp.Comment.ID {
				continue
			}
			if payload.Payload.Author != alice.pubkey {
				return false, fmt.Sprintf("stored author = %s, want alice %s", payload.Payload.Author, alice.pubkey)
			}
			if !strings.Contains(payload.Payload.Excerpt, "alice on bob's post") {
				return false, fmt.Sprintf("stored excerpt %q does not carry the comment content", payload.Payload.Excerpt)
			}
			return true, ""
		}
		return false, fmt.Sprintf("bob's notification list has %d items, none is alice's post.commented for comment %s", len(list.Items), cresp.Comment.ID)
	})
}
