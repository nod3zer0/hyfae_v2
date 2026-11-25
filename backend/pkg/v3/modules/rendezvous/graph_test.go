// network-map-v2 ticket 01: the rendezvous.graph read and the NIP-65
// relay-list ingestion that feeds its relay edges (and, as a side
// effect, coverage.get's reachable-follows count — nothing else in v3
// ever populated the view's relay lists).
package rendezvous_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// relayListEvent builds and signs a kind-10002 event for author with
// the given (url, marker) pairs — read=inbox, write=outbox, empty
// marker=both.
func relayListEvent(t *testing.T, author string, relays [][2]string, createdAt int64) *nostr.Event {
	t.Helper()
	evt := &nostr.Event{Kind: 10002, PubKey: author, CreatedAt: nostr.Timestamp(createdAt)}
	for _, r := range relays {
		evt.Tags = append(evt.Tags, nostr.Tag{"r", r[0], r[1]})
	}
	return evt
}

// TestGraph_IngestsRelayLists pins the wire leg: a kind-10002 event
// delivered through the engine lands in the persisted table (guarded
// replacement), the live view (write-through), and the next graph
// read's relay edges.
func TestGraph_IngestsRelayLists(t *testing.T) {
	we, id, store := watermarkSetup(t)
	ctx := context.Background()

	// Alice is a direct follow and bob is her follow, so both relay
	// advertisers are people in the map. Their relay edges must connect
	// those people; self's separately stored relay rows are not a
	// substitute for peers' advertised relay use.
	require.NoError(t, store.Follows().ReplaceAll(ctx, id.Signer.Pubkey(), []string{"alice"}, 100))
	require.NoError(t, store.Follows().ReplaceAll(ctx, "alice", []string{"bob"}, 100))

	// alice advertises an outbox and an inbox relay; bob shares
	// alice's outbox.
	we.e.DeliverEvent(relayListEvent(t, "alice", [][2]string{
		{"wss://a.example", "write"},
		{"wss://b.example", "read"},
	}, 100))
	we.e.DeliverEvent(relayListEvent(t, "bob", [][2]string{
		{"wss://a.example", "write"},
	}, 100))

	// Persisted: the guarded replacement landed.
	aliceRelays, err := store.NodeRelayLists().List(ctx, "alice")
	require.NoError(t, err)
	assert.Len(t, aliceRelays, 2)

	// View: the write-through is visible to coverage.get's reads.
	assert.NotEmpty(t, we.h.view.OutboxRelays("alice"))

	// Graph read: relay edges grouped per relay, kind resolved from
	// the union of advertised roles, users sorted.
	var resp struct {
		People []struct {
			Pubkey string `json:"pubkey"`
		} `json:"people"`
		Relays []struct {
			URL   string   `json:"url"`
			Kind  string   `json:"kind"`
			Users []string `json:"users"`
		} `json:"relays"`
	}
	require.NoError(t, json.Unmarshal(invoke(t, we.e, "graph", struct{}{}), &resp))
	people := make([]string, 0, len(resp.People))
	for _, person := range resp.People {
		people = append(people, person.Pubkey)
	}
	assert.Equal(t, []string{"alice", "bob"}, people,
		"the direct follow and their follow must both have relay edges available to the renderer")
	byURL := map[string]struct {
		Kind  string
		Users []string
	}{}
	for _, r := range resp.Relays {
		byURL[r.URL] = struct {
			Kind  string
			Users []string
		}{r.Kind, r.Users}
	}
	assert.Equal(t, "outbox", byURL["wss://a.example"].Kind)
	assert.Equal(t, []string{"alice", "bob"}, byURL["wss://a.example"].Users)
	assert.Equal(t, "inbox", byURL["wss://b.example"].Kind)
	assert.Equal(t, []string{"alice"}, byURL["wss://b.example"].Users)
}

// TestGraph_StaleRelayListCannotResurrect proves the replaceable-list
// guard end-to-end: a late replay of an older kind-10002 edition
// cannot resurrect a relay the newer edition removed.
func TestGraph_StaleRelayListCannotResurrect(t *testing.T) {
	we, _, store := watermarkSetup(t)
	ctx := context.Background()

	we.e.DeliverEvent(relayListEvent(t, "alice", [][2]string{
		{"wss://old.example", "write"},
	}, 200))
	we.e.DeliverEvent(relayListEvent(t, "alice", [][2]string{
		{"wss://new.example", "write"},
	}, 100)) // backdated replay

	relays, err := store.NodeRelayLists().List(ctx, "alice")
	require.NoError(t, err)
	require.Len(t, relays, 1)
	assert.Equal(t, "wss://old.example", relays[0].RelayID)
}

// TestGraph_PeopleUnionAndAxes pins the read's people half: follows
// UNION trust targets, with follower/friend flags, per-tag and overall
// trust from the self vector, self's own compass agreement, and names
// joined from the nodes table.
func TestGraph_PeopleUnionAndAxes(t *testing.T) {
	we, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()
	ctx := context.Background()

	// alice: followed, trusted under "" and "rust", rated +0.5, named.
	store.Follows().ReplaceAll(ctx, self, []string{"alice"}, 100)
	require.NoError(t, store.WoT().SaveSelfRating(ctx, "", "alice", wot.FromLean(0.7, wot.OverrideMass), time.Now()))
	require.NoError(t, store.WoT().SaveSelfRating(ctx, "rust", "alice", wot.FromLean(0.9, wot.OverrideMass), time.Now()))
	require.NoError(t, store.Nodes().Save(ctx, social.Node{Pubkey: "alice", Name: "Alice", UpdatedAt: 1}))
	require.NoError(t, store.Notes().Save(ctx, network.Note{
		ID: "p1", Content: "rated", Timestamp: time.Unix(1, 0).UTC(),
		Author: social.Contact{Node: social.NewNode("alice", "")}, Kind: 1,
	}))
	require.NoError(t, store.Ratings().Save(ctx, repository.Rating{
		PostID: "p1", RaterPubkey: self, AuthorPubkey: "alice",
		Agreement: 0.5, Quality: 0.8, CreatedAt: 1, Source: "compass",
	}))
	// bob: NOT followed, only a trust target — still a person ("some
	// trust value about" them), with no agreement and no name. bob also
	// follows self, so the Follower flag is observable inside the set.
	require.NoError(t, store.WoT().SaveSelfRating(ctx, "", "bob", wot.FromLean(0.3, wot.OverrideMass), time.Now()))
	store.Follows().ReplaceAll(ctx, "bob", []string{self}, 100)
	// carol: follows self but is neither followed nor trusted — NOT one
	// of "the people we know" (the user's union), so she must not
	// appear as a person row at all.
	store.Follows().ReplaceAll(ctx, "carol", []string{self}, 100)

	var resp struct {
		Self   string `json:"self"`
		People []struct {
			Pubkey         string             `json:"pubkey"`
			Name           string             `json:"name"`
			Followed       bool               `json:"followed"`
			Follower       bool               `json:"follower"`
			Friend         string             `json:"friend"`
			Trust          float64            `json:"trust"`
			TrustFound     bool               `json:"trustFound"`
			TrustTags      map[string]float64 `json:"trustTags"`
			Agreement      float64            `json:"agreement"`
			AgreementFound bool               `json:"agreementFound"`
		} `json:"people"`
	}
	require.NoError(t, json.Unmarshal(invoke(t, we.e, "graph", struct{}{}), &resp))
	assert.Equal(t, self, resp.Self)

	byPK := map[string]struct {
		Name           string
		Followed       bool
		Follower       bool
		Trust          float64
		TrustFound     bool
		TrustTags      map[string]float64
		Agreement      float64
		AgreementFound bool
	}{}
	for _, p := range resp.People {
		byPK[p.Pubkey] = struct {
			Name           string
			Followed       bool
			Follower       bool
			Trust          float64
			TrustFound     bool
			TrustTags      map[string]float64
			Agreement      float64
			AgreementFound bool
		}{p.Name, p.Followed, p.Follower, p.Trust, p.TrustFound, p.TrustTags, p.Agreement, p.AgreementFound}
	}

	alice := byPK["alice"]
	assert.Equal(t, "Alice", alice.Name)
	assert.True(t, alice.Followed)
	assert.False(t, alice.Follower)
	assert.True(t, alice.TrustFound)
	// OverrideMass scales only the evidence on the stated side: positive
	// leans project as (r+1)/(r+2), not as the retired two-sided mean.
	assert.InDelta(t, wot.FromLean(0.7, wot.OverrideMass).P(), alice.Trust, 1e-9)
	assert.InDelta(t, wot.FromLean(0.9, wot.OverrideMass).P(), alice.TrustTags["rust"], 1e-9)
	assert.True(t, alice.AgreementFound)
	assert.InDelta(t, 0.5, alice.Agreement, 1e-9)

	bob := byPK["bob"]
	assert.False(t, bob.Followed)
	assert.True(t, bob.Follower, "bob follows self — the flag reads KnownFollowers")
	assert.True(t, bob.TrustFound)
	assert.InDelta(t, wot.FromLean(0.3, wot.OverrideMass).P(), bob.Trust, 1e-9)
	assert.False(t, bob.AgreementFound)

	_, carolPresent := byPK["carol"]
	assert.False(t, carolPresent,
		"a follower who is neither followed nor trusted is not one of the people we know")
}

// TestGraph_RatedAndTwoHopPeople reproduces the network map's missing
// people: a rated author is evidence even without a follow or explicit
// trust override, and a stored second-hop follow is in scope while a
// third hop and an unrelated follower are not.
func TestGraph_RatedAndTwoHopPeople(t *testing.T) {
	we, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()
	ctx := context.Background()

	require.NoError(t, store.Follows().ReplaceAll(ctx, self, []string{"alice"}, 100))
	require.NoError(t, store.Follows().ReplaceAll(ctx, "alice", []string{"bob"}, 100))
	require.NoError(t, store.Follows().ReplaceAll(ctx, "bob", []string{"carol"}, 100))
	require.NoError(t, store.Follows().ReplaceAll(ctx, "erin", []string{self}, 100))

	require.NoError(t, store.Notes().Save(ctx, network.Note{
		ID: "rated-post", Content: "rated without following", Timestamp: time.Unix(1, 0).UTC(),
		Author: social.Contact{Node: social.NewNode("dave", "")}, Kind: 1,
	}))
	require.NoError(t, store.Ratings().Save(ctx, repository.Rating{
		PostID: "rated-post", RaterPubkey: self, AuthorPubkey: "dave",
		Agreement: 0.4, Quality: 0.8, CreatedAt: 1, Source: repository.RatingSourceCompass,
	}))

	var resp struct {
		People []struct {
			Pubkey         string `json:"pubkey"`
			Followed       bool   `json:"followed"`
			TrustFound     bool   `json:"trustFound"`
			AgreementFound bool   `json:"agreementFound"`
		} `json:"people"`
	}
	require.NoError(t, json.Unmarshal(invoke(t, we.e, "graph", struct{}{}), &resp))
	byPK := make(map[string]bool, len(resp.People))
	for _, person := range resp.People {
		byPK[person.Pubkey] = true
		switch person.Pubkey {
		case "bob":
			assert.False(t, person.Followed, "second-hop membership must not be misreported as a direct follow")
			assert.False(t, person.TrustFound, "a follow edge is not a trust assertion")
			assert.False(t, person.AgreementFound, "an unrated second hop has no agreement axis")
		case "dave":
			assert.False(t, person.TrustFound, "a post rating is not an explicit trust override")
			assert.True(t, person.AgreementFound, "the rating that admitted dave supplies his agreement axis")
		}
	}
	assert.Equal(t, map[string]bool{"alice": true, "bob": true, "dave": true}, byPK,
		"want direct follows, one stored follow hop beyond them, and rated authors only")
}

func TestGraph_FollowEdgesPreserveActualParents(t *testing.T) {
	we, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()
	ctx := context.Background()

	require.NoError(t, store.Follows().ReplaceAll(ctx, self, []string{"alice"}, 100))
	require.NoError(t, store.Follows().ReplaceAll(ctx, "alice", []string{"bob", "carol"}, 100))
	require.NoError(t, store.Follows().ReplaceAll(ctx, "bob", []string{"dave"}, 100))
	require.NoError(t, store.Follows().ReplaceAll(ctx, "erin", []string{self}, 100))

	var resp struct {
		People []struct {
			Pubkey string `json:"pubkey"`
		} `json:"people"`
		Follows []struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"follows"`
	}
	require.NoError(t, json.Unmarshal(invoke(t, we.e, "graph", struct{}{}), &resp))
	edges := make([]string, 0, len(resp.Follows))
	for _, edge := range resp.Follows {
		edges = append(edges, edge.From+":"+edge.To)
	}
	assert.ElementsMatch(t, []string{
		self + ":alice",
		"alice:bob",
		"alice:carol",
	}, edges, "the second hop ends at bob and carol; third-hop dave and unrelated erin must not appear")
	present := make([]string, 0, len(resp.People))
	for _, person := range resp.People {
		present = append(present, person.Pubkey)
	}
	assert.ElementsMatch(t, []string{"alice", "bob", "carol"}, present)
}

// TestGraph_SelfNeverARow pins the self-exclusion rule: self renders
// as its own node, never a person row.
func TestGraph_SelfNeverARow(t *testing.T) {
	we, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()
	ctx := context.Background()

	// Self trusts itself (the ApplyLocalTrust convention can produce
	// self rows); self follows itself is rejected by follow.add, so
	// seed the trust directly.
	require.NoError(t, store.WoT().SaveSelfRating(ctx, "", self, wot.FromLean(1, wot.OverrideMass), time.Now()))

	var resp struct {
		People []struct {
			Pubkey string `json:"pubkey"`
		} `json:"people"`
	}
	require.NoError(t, json.Unmarshal(invoke(t, we.e, "graph", struct{}{}), &resp))
	for _, p := range resp.People {
		assert.NotEqual(t, self, p.Pubkey, "self must never be a person row")
	}
}

// TestGraph_EmptyIsHonestZero pins the day-zero shape: no follows, no
// trust, no relay lists — an empty graph, not an error and not a
// fabricated one.
func TestGraph_EmptyIsHonestZero(t *testing.T) {
	we, _, _ := watermarkSetup(t)

	out := invoke(t, we.e, "graph", struct{}{})
	var resp struct {
		People     []json.RawMessage `json:"people"`
		Relays     []json.RawMessage `json:"relays"`
		SelfRelays []json.RawMessage `json:"selfRelays"`
	}
	require.NoError(t, json.Unmarshal(out, &resp))
	assert.Empty(t, resp.People)
	assert.Empty(t, resp.Relays)
}

// servingDialer answers queries with canned notes — the fake network
// shape a fetch op needs (fakeDialer's connections return nothing).
// Every dial and every query is recorded so tests can pin the query
// plan's target choice, not just that some dial succeeded.
type servingDialer struct {
	notes   []network.Note
	dials   []string
	queryFn func(network.Filter) ([]network.Note, error)
}

func (servingDialer) Transport() network.Transport { return network.TransportWSS }

type servingConn struct {
	ep      network.Endpoint
	notes   []network.Note
	queryFn func(network.Filter) ([]network.Note, error)
}

func (c *servingConn) Endpoint() network.Endpoint { return c.ep }

func (c *servingConn) Healthy() bool              { return true }
func (c *servingConn) Publish(network.Note) error { return nil }
func (c *servingConn) Query(f network.Filter) ([]network.Note, error) {
	if c.queryFn != nil {
		return c.queryFn(f)
	}
	return c.notes, nil
}
func (c *servingConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	ch := make(chan network.Note)
	return ch, func() { close(ch) }, nil
}
func (c *servingConn) Close() error { return nil }

func (d *servingDialer) Dial(addr network.Address) (network.Conn, error) {
	d.dials = append(d.dials, addr.Addr)
	return &servingConn{
		ep:      network.Endpoint{Relay: network.Relay{ID: addr.Addr, Addresses: []network.Address{addr}}, Address: addr},
		notes:   d.notes,
		queryFn: d.queryFn,
	}, nil
}

// TestGraph_RelayListFetch pins the history leg (network-map-v2 ticket
// 04): a kind-10002 published before this session never arrives on the
// pump's since-cutoff live tail, so relayList.fetch owns it — an
// empty request derives the evidenced people set itself, queries the
// network, and feeds results through the same
// ingest the subscription uses.
func TestGraph_RelayListFetch(t *testing.T) {
	we, id, store := watermarkSetup(t)
	self := id.Signer.Pubkey()
	ctx := context.Background()

	// Self follows alice, whose advertised outbox relay is the one
	// endpoint the query plan will dial (GetOptimalRelays reads the
	// view's outbox entries for the named authors). bob is a trust
	// target nobody follows — the union's other half, whose list must
	// be fetched just the same. The follow is written to the STORE
	// (production's source of truth — the people set reads it) plus
	// the view's relay list (what the query planner reads), the two
	// halves the follow module keeps in sync.
	store.Follows().ReplaceAll(ctx, self, []string{"alice"}, 100)
	we.h.view.SetRelayList("alice", []network.Relay{{
		ID:        "wss://serving.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://serving.example"}},
		Type:      network.RelayOutbox,
	}})
	require.NoError(t, store.WoT().SaveSelfRating(ctx, "", "bob", wot.FromLean(0.3, wot.OverrideMass), time.Now()))

	// The history only the fetch can see: relay lists sitting on the
	// outbox relay, never delivered on the wire leg. The dialer
	// records its dials and the requested authors so the test can pin
	// the query plan's target choice (review fix: answering any
	// address proved only that some dial succeeded).
	evt := relayListEvent(t, "alice", [][2]string{
		{"wss://a.example", "write"},
	}, 100)
	raw, err := json.Marshal(evt)
	require.NoError(t, err)
	var queried *network.Filter
	dialer := &servingDialer{notes: []network.Note{{
		ID:     "list-alice",
		Kind:   10002,
		Author: social.Contact{Node: social.NewNode("alice", "")},
		Raw:    raw,
	}}}
	dialer.queryFn = func(f network.Filter) ([]network.Note, error) {
		queried = &f
		return dialer.notes, nil
	}
	we.h.conn.RegisterDialer(dialer)

	var fetchResp struct {
		Fetched int `json:"fetched"`
	}
	require.NoError(t, json.Unmarshal(
		invoke(t, we.e, "relayList.fetch", struct{}{}), &fetchResp))
	assert.Equal(t, 1, fetchResp.Fetched)
	// The query plan chose alice's outbox relay (GetOptimalRelays'
	// author-based planning), and the canned note's author is one of
	// the requested people — the plan, not luck, delivered the list.
	assert.Equal(t, []string{"wss://serving.example"}, dialer.dials)
	assert.Contains(t, queried.Authors, "alice")

	// The fetched list landed in the store and the view — the same
	// guards and write-through the subscription path applies.
	relays, err := store.NodeRelayLists().List(ctx, "alice")
	require.NoError(t, err)
	require.Len(t, relays, 1)
	assert.Equal(t, "wss://a.example", relays[0].RelayID)
	assert.NotEmpty(t, we.h.view.OutboxRelays("alice"))

	// And the graph read now carries the relay edge: the map answers
	// "which relays does alice use" without waiting for her to
	// republish.
	var graphResp struct {
		Relays []struct {
			URL   string   `json:"url"`
			Users []string `json:"users"`
		} `json:"relays"`
	}
	require.NoError(t, json.Unmarshal(invoke(t, we.e, "graph", struct{}{}), &graphResp))
	require.Len(t, graphResp.Relays, 1)
	assert.Equal(t, "wss://a.example", graphResp.Relays[0].URL)
	assert.Contains(t, graphResp.Relays[0].Users, "alice")
}

// TestGraph_RelayListFetch_EmptyIsNoop pins the day-zero shape: no
// follows and no trust targets means nothing to fetch, an empty
// response, never an error or a network round trip — a dialer that
// would answer if dialed proves the op never even planned one.
func TestGraph_RelayListFetch_EmptyIsNoop(t *testing.T) {
	we, _, _ := watermarkSetup(t)
	dialer := &servingDialer{notes: []network.Note{{
		ID: "would-be-fetched", Kind: 10002,
		Author: social.Contact{Node: social.NewNode("alice", "")},
	}}}
	we.h.conn.RegisterDialer(dialer)

	var fetchResp struct {
		Fetched int `json:"fetched"`
	}
	require.NoError(t, json.Unmarshal(
		invoke(t, we.e, "relayList.fetch", struct{}{}), &fetchResp))
	assert.Equal(t, 0, fetchResp.Fetched)
	assert.Empty(t, dialer.dials, "no people means no dial, not a query that finds nothing")
}
