// Package search_test proves the unified search module against a real
// engine with a real store: the people scope over ingested kind-0
// metadata, the tags scope over the post census, and the articles
// scope over wiki revisions -- the three day-one scopes the ticket
// resolved, plus the scope-filtering and limit contracts.
package search_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/search"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

type searchNetworkHost struct {
	backfill *network.Backfill
}

func (h *searchNetworkHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: relay.HostID, New: func() module.Module { return h }}
}

func (h *searchNetworkHost) Backfill() *network.Backfill { return h.backfill }

// SearchWants satisfies the search module's standing-queries seam (the
// search-visibility ticket) by delegating to the Backfill it already
// carries — the same shape the production relayhost's accessor keeps.
func (h *searchNetworkHost) SearchWants() []network.SearchWantReadout {
	if h.backfill == nil {
		return nil
	}
	return h.backfill.SearchWants()
}

func newSetup(t *testing.T) (*engine.Engine, *sqlstore.SQLStore) {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	e, err := engine.New(map[string]module.ModuleInfo{
		"search": (&search.Search{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	return e, store
}

func query(t *testing.T, e *engine.Engine, req search.QueryRequest) search.QueryResponse {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	out, err := e.Handle(context.Background(), "search", "query", raw)
	if err != nil {
		t.Fatalf("search.query: %v", err)
	}
	var resp search.QueryResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return resp
}

func seedNode(t *testing.T, store *sqlstore.SQLStore, pubkey, name string) {
	t.Helper()
	if err := store.Nodes().Save(context.Background(), social.Node{Pubkey: pubkey, Name: name}); err != nil {
		t.Fatalf("seed node %s: %v", name, err)
	}
}

func seedPost(t *testing.T, store *sqlstore.SQLStore, id, author, content string, tags ...string) {
	t.Helper()
	arrived := time.Unix(1000, 0)
	if err := store.Notes().Save(context.Background(), network.Note{
		ID: id, Kind: 1, Content: content,
		Author:    social.Contact{Node: social.NewNode(author, "")},
		Tags:      tags,
		Timestamp: time.Unix(1000, 0),
		// The pre-want fixture needs its ARRIVAL predating the want too:
		// the gather's since-bound reads ingested_at, which saveUngated
		// stamps at store-now for a nil ArrivedAt — a stamp that would
		// land after the want and wrongly count this row as gathered.
		ArrivedAt: &arrived,
	}); err != nil {
		t.Fatalf("seed post %s: %v", id, err)
	}
}

func seedRevision(t *testing.T, store *sqlstore.SQLStore, id, dTag, title, author string, createdAt int64) {
	t.Helper()
	if err := store.Wiki().SaveRevision(context.Background(), repository.WikiRevision{
		ID: id, DTag: dTag, Title: title, Content: "body",
		AuthorPubkey: author, CreatedAt: createdAt, RawEvent: []byte(`{}`),
	}); err != nil {
		t.Fatalf("seed revision %s: %v", id, err)
	}
}

// TestQuery_PeopleScope pins the people half: name substring matching
// (case-insensitive) over ingested nodes, ranked name-first, and the
// npub/hex prefix matching the follow dialog's paste path folds into.
func TestQuery_PeopleScope(t *testing.T) {
	e, store := newSetup(t)

	alice := strings.Repeat("aa", 32)
	bob := strings.Repeat("bb", 32)
	seedNode(t, store, alice, "Alice Arcadia")
	seedNode(t, store, bob, "Bob")

	resp := query(t, e, search.QueryRequest{Query: "ali"})
	if len(resp.People) != 1 || resp.People[0].Pubkey != alice || resp.People[0].Name != "Alice Arcadia" {
		t.Fatalf("people = %+v, want only Alice", resp.People)
	}

	// Case-insensitive on the query side too.
	resp = query(t, e, search.QueryRequest{Query: "ALICE"})
	if len(resp.People) != 1 || resp.People[0].Pubkey != alice {
		t.Fatalf("people = %+v, want Alice on a case-different query", resp.People)
	}

	// Key-prefix: a query that looks like a key finds by pubkey prefix.
	resp = query(t, e, search.QueryRequest{Query: strings.Repeat("aa", 16)})
	if len(resp.People) != 1 || resp.People[0].Pubkey != alice {
		t.Fatalf("people = %+v, want Alice on a pubkey-prefix query", resp.People)
	}
}

// TestQuery_TagsScope pins the tags half: prefix-matched census rows.
func TestQuery_TagsScope(t *testing.T) {
	e, store := newSetup(t)

	author := strings.Repeat("aa", 32)
	seedPost(t, store, "p1", author, "one", "mycology", "mushrooms")
	seedPost(t, store, "p2", author, "two", "mycology")
	seedPost(t, store, "p3", author, "three", "other")

	resp := query(t, e, search.QueryRequest{Query: "my"})
	if len(resp.Tags) != 1 || resp.Tags[0].Tag != "mycology" || resp.Tags[0].Count != 2 {
		t.Fatalf("tags = %+v, want mycology with count 2", resp.Tags)
	}
}

// TestQuery_ArticlesScope pins the articles half: newest-revision-per-
// article dedup, the same rule wiki's own search provider applies.
func TestQuery_ArticlesScope(t *testing.T) {
	e, store := newSetup(t)

	author := strings.Repeat("aa", 32)
	other := strings.Repeat("bb", 32)
	seedRevision(t, store, "r1", "my-article", "Golang Basics", author, 100)
	seedRevision(t, store, "r2", "my-article", "Golang Basics v2", author, 200) // newer revision, same article
	seedRevision(t, store, "r3", "their-article", "Golang Forks", other, 300)   // different author's article

	resp := query(t, e, search.QueryRequest{Query: "golang"})
	if len(resp.Articles) != 2 {
		t.Fatalf("articles = %+v, want two articles (one per author)", resp.Articles)
	}
	// The author's newest revision wins within their article.
	for _, hit := range resp.Articles {
		if hit.AuthorPubkey == author && hit.Title != "Golang Basics v2" {
			t.Fatalf("author's hit = %+v, want the newer revision's title", hit)
		}
	}
}

// TestQuery_PostsScope pins full-content matching over kind:1 posts:
// terms combine without requiring their original order, non-post notes are
// excluded, and the response carries the local post rather than a bare id.
func TestQuery_PostsScope(t *testing.T) {
	e, store := newSetup(t)
	author := strings.Repeat("aa", 32)
	seedPost(t, store, "hit", author, "a decentralized mycology network", "mycology")
	seedPost(t, store, "miss", author, "a different topic", "other")
	if err := store.Notes().Save(context.Background(), network.Note{
		ID: "comment", Kind: 1111, Content: "network mycology",
		Author: social.Contact{Node: social.NewNode(author, "")}, Timestamp: time.Unix(1001, 0),
	}); err != nil {
		t.Fatalf("seed comment: %v", err)
	}

	resp := query(t, e, search.QueryRequest{Query: "network mycology", Scopes: []string{"posts"}})
	if len(resp.Posts) != 1 || resp.Posts[0].ID != "hit" || resp.Posts[0].AuthorPubkey != author {
		t.Fatalf("posts = %+v, want only hit", resp.Posts)
	}
	if len(resp.Posts[0].Tags) != 1 || resp.Posts[0].Tags[0] != "mycology" {
		t.Fatalf("post tags = %+v, want mycology", resp.Posts[0].Tags)
	}
	if len(resp.People) != 0 || len(resp.Tags) != 0 || len(resp.Articles) != 0 {
		t.Fatalf("posts scope leaked into other sections: %+v", resp)
	}
}

// TestQuery_ScopeFiltering pins the scopes contract: naming one scope
// returns only that section; the empty list means all of them.
func TestQuery_ScopeFiltering(t *testing.T) {
	e, store := newSetup(t)

	alice := strings.Repeat("aa", 32)
	seedNode(t, store, alice, "Alice")
	seedPost(t, store, "p1", alice, "Alice wrote this", "alice-tag")
	seedRevision(t, store, "r1", "alice-doc", "Alice Writes", alice, 100)

	onlyPeople := query(t, e, search.QueryRequest{Query: "alice", Scopes: []string{"people"}})
	if len(onlyPeople.People) != 1 {
		t.Fatalf("people = %+v, want the one hit", onlyPeople.People)
	}
	if len(onlyPeople.Tags) != 0 || len(onlyPeople.Articles) != 0 || len(onlyPeople.Posts) != 0 {
		t.Fatal("a scoped query must not fill the unrequested sections")
	}

	all := query(t, e, search.QueryRequest{Query: "alice"})
	if len(all.Tags) == 0 || len(all.Posts) != 1 {
		t.Fatal("an unscoped query fills every section, including full-text posts")
	}
}

// AskNetwork is the explicit exception to the local-only default: it emits
// one kind-aware public want per requested content scope, never for people,
// tags, or an ordinary local query. Peer results arrive asynchronously and are
// observed by re-querying the store, not fabricated in this response.
func TestQuery_AskNetworkEmitsOnlyRequestedContentWants(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	var published []network.Note
	backfill := network.NewBackfill(
		nil, nil, nil,
		social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")},
		network.NewDeliveryQueueFunc(func(note network.Note) error {
			published = append(published, note)
			return nil
		}),
	)
	host := &searchNetworkHost{backfill: backfill}
	e, err := engine.New(map[string]module.ModuleInfo{
		"search":     (&search.Search{}).HyfaeModule(),
		relay.HostID: host.HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	query(t, e, search.QueryRequest{
		Query: "  lichen network  ", Scopes: []string{"posts", "articles"},
		Limit: 5, AskNetwork: true,
	})
	if len(published) != 2 {
		t.Fatalf("published wants = %d, want post and article only", len(published))
	}
	for i, kind := range []int{network.KindTextNote, network.KindWikiRevision} {
		want, ok := network.ParseWantList(published[i])
		if !ok {
			t.Fatalf("published note %d is not a want-list", i)
		}
		if want.Query != "lichen network" || want.Limit != 5 || len(want.Kinds) != 1 || want.Kinds[0] != kind {
			t.Fatalf("want %d = %+v, want trimmed query for kind %d", i, want, kind)
		}
	}

	query(t, e, search.QueryRequest{Query: "lichen", Scopes: []string{"posts", "articles"}})
	query(t, e, search.QueryRequest{Query: "lichen", Scopes: []string{"people", "tags"}, AskNetwork: true})
	if len(published) != 2 {
		t.Fatalf("ordinary or non-content queries published %d extra wants", len(published)-2)
	}
}

// TestQuery_EmptyQueryIsTheNullShape pins the degenerate input: no
// query, no rows, no error.
func TestQuery_EmptyQueryIsTheNullShape(t *testing.T) {
	e, _ := newSetup(t)

	resp := query(t, e, search.QueryRequest{Query: "   "})
	if len(resp.People) != 0 || len(resp.Tags) != 0 || len(resp.Articles) != 0 || len(resp.Posts) != 0 {
		t.Fatalf("empty query must answer empty sections, got %+v", resp)
	}
}

// TestQuery_LimitCapsEachSection pins the limit contract.
func TestQuery_LimitCapsEachSection(t *testing.T) {
	e, store := newSetup(t)

	for i := 0; i < 5; i++ {
		seedNode(t, store, strings.Repeat(string(rune('a'+i)), 64), "Alice "+string(rune('A'+i)))
	}

	resp := query(t, e, search.QueryRequest{Query: "alice", Scopes: []string{"people"}, Limit: 3})
	if len(resp.People) != 3 {
		t.Fatalf("people = %d rows, want the limit of 3", len(resp.People))
	}
}

// TestQuery_PeopleTrustContext pins the people scope's enrichment
// (friend-suggest trust ticket): a hit carries the co-follow count, the
// vouch-chain count, and the viewer's overall-axis standing — while an
// engine without the follow-graph host serves un-enriched hits and the
// omitempty wire shape keeps the flat render.
func TestQuery_PeopleTrustContext(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	self := id.Signer.Pubkey()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	graph := social.NewFollowGraph()
	// alice is co-followed by one of the viewer's follows; bob is not.
	graph.Follow(self, "friend-key")
	graph.Follow("friend-key", "alice-key")
	// The viewer vouches one voucher who vouches alice.
	if err := store.Vouches().UpsertVouchList(context.Background(), self, []string{"voucher-key"}, 1); err != nil {
		t.Fatalf("upsert self vouch list: %v", err)
	}
	if err := store.Vouches().UpsertVouchList(context.Background(), "voucher-key", []string{"alice-key"}, 1); err != nil {
		t.Fatalf("upsert voucher vouch list: %v", err)
	}
	if err := store.WoT().SaveSelfRating(context.Background(), "", "alice-key", wot.FromLean(3.5, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save self rating: %v", err)
	}
	seedNode(t, store, "alice-key", "Alice")
	seedNode(t, store, "bob-key", "Bob")

	e, err := engine.New(map[string]module.ModuleInfo{
		"search":    (&search.Search{}).HyfaeModule(),
		"relayhost": (&followsHost{graph: graph}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	byName := map[string]search.PersonHit{}
	for _, q := range []string{"Alice", "Bob"} {
		for _, hit := range query(t, e, search.QueryRequest{Query: q, Scopes: []string{"people"}, Limit: 100}).People {
			byName[hit.Name] = hit
		}
	}
	alice, ok := byName["Alice"]
	if !ok {
		t.Fatalf("alice missing from people hits: %+v", byName)
	}
	if alice.Mutuals != 1 {
		t.Fatalf("alice.Mutuals = %d, want 1", alice.Mutuals)
	}
	if alice.Vouches != 1 {
		t.Fatalf("alice.Vouches = %d, want 1", alice.Vouches)
	}
	if alice.Trust == nil || *alice.Trust <= 0 {
		t.Fatalf("alice.Trust = %+v, want the evidenced standing", alice.Trust)
	}
	bob, ok := byName["Bob"]
	if !ok {
		t.Fatalf("bob missing from people hits: %+v", byName)
	}
	if bob.Mutuals != 0 || bob.Vouches != 0 || bob.Trust != nil {
		t.Fatalf("bob = %+v, want un-enriched zeroes/nil", bob)
	}
}

// followsHost is the test's relayhost widening: it carries the live
// follow graph, nothing else — the narrow interface the search module
// type-asserts at Provision.
type followsHost struct {
	graph *social.FollowGraph
}

func (h *followsHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: relay.HostID, New: func() module.Module { return h }}
}

func (h *followsHost) Follows() *social.FollowGraph { return h.graph }

// TestStandingQueries_GathersNewNotes is the search-visibility ticket's
// read half: for a live standing search want, the gathered candidates are
// the notes whose row arrived AFTER the want was published — notes held
// before the ask are not an answer to it, whatever their text says.
// Run against the default-build store (SQLite FTS), like the other
// posts-scope tests.
func TestStandingQueries_GathersNewNotes(t *testing.T) {
	if testing.Short() {
		t.Skip("requires SQLite FTS5 (the default build)")
	}
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	var published []network.Note
	backfill := network.NewBackfill(
		nil, nil, nil,
		social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")},
		network.NewDeliveryQueueFunc(func(note network.Note) error {
			published = append(published, note)
			return nil
		}),
	)
	// A compressed clock is unnecessary: seedPost stamps its rows in
	// 1970, so the pre-seeded post's Timestamp sits before any real
	// want's PublishedAt and the since-bound is observable without
	// injecting a clock.

	host := &searchNetworkHost{backfill: backfill}
	e, err := engine.New(map[string]module.ModuleInfo{
		"search":     (&search.Search{}).HyfaeModule(),
		relay.HostID: host.HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	// Pre-seed a matching post that PREDATES the want: held before the
	// ask, so it is not part of what the ask gathered.
	seedPost(t, store, "p-old", "author-1", "lichen network old growth")

	// The want goes out at the real now.
	query(t, e, search.QueryRequest{Query: "lichen network", Scopes: []string{"posts"}, AskNetwork: true})
	if len(published) != 1 {
		t.Fatalf("published wants = %d, want 1", len(published))
	}
	want, ok := network.ParseWantList(published[0])
	if !ok {
		t.Fatal("published note is not a want-list")
	}

	// Nothing gathered yet.
	before := standingQueries(t, e)
	if len(before.Queries) != 1 || before.Queries[0].GatheredCount != 0 {
		t.Fatalf("before ingest = %+v, want one row with zero gathered", before)
	}
	if before.Queries[0].Handle != want.Handle {
		t.Fatalf("row handle = %s, want %s", before.Queries[0].Handle, want.Handle)
	}

	// A peer answers and the fetched note lands (ordinary ingest), its
	// row stamped after PublishedAt.
	seedPostAt(t, store, "p-new", "peer-a", "lichen network fresh growth", time.Now().Add(time.Minute))

	after := standingQueries(t, e)
	if len(after.Queries) != 1 {
		t.Fatalf("after ingest rows = %d, want 1", len(after.Queries))
	}
	row := after.Queries[0]
	if row.GatheredCount != 1 {
		t.Fatalf("gatheredCount = %d, want 1 (only the post held after PublishedAt)", row.GatheredCount)
	}
	if len(row.Samples) != 1 || row.Samples[0].ID != "p-new" {
		t.Fatalf("samples = %+v, want exactly p-new", row.Samples)
	}
	if row.Query != "lichen network" {
		t.Fatalf("row query = %q", row.Query)
	}
}

// seedPostAt is seedPost with an explicit event timestamp — the since-bound
// tests need a row stamped AFTER the want's publication.
func seedPostAt(t *testing.T, store *sqlstore.SQLStore, id, author, content string, at time.Time) {
	t.Helper()
	if err := store.Notes().Save(context.Background(), network.Note{
		ID: id, Kind: 1, Content: content,
		Author:    social.Contact{Node: social.NewNode(author, "")},
		Timestamp: at,
	}); err != nil {
		t.Fatalf("seed post %s: %v", id, err)
	}
}

// standingQueries is the test's op helper, query's standing sibling.
func standingQueries(t *testing.T, e *engine.Engine) search.StandingQueriesResponse {
	t.Helper()
	out, err := e.Handle(context.Background(), "search", "standingQueries", []byte("{}"))
	if err != nil {
		t.Fatalf("search.standingQueries: %v", err)
	}
	var resp search.StandingQueriesResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return resp
}

// TestStandingQueries_GathersOldTimestampedNewArrival pins the arrival-vs-
// claim distinction the standing gather runs on: a post whose WIRE
// timestamp predates the want but which the network fetched after it is
// exactly what the gather exists to count. The wire-timestamp bound this
// test replaces would have excluded it (owner report: "include what
// arrived recently that matches"), and the same confusion is what made
// the discovery-ring trim evict just-rendered cards.
func TestStandingQueries_GathersOldTimestampedNewArrival(t *testing.T) {
	if testing.Short() {
		t.Skip("requires SQLite FTS5 (the default build)")
	}
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	var published []network.Note
	backfill := network.NewBackfill(
		nil, nil, nil,
		social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")},
		network.NewDeliveryQueueFunc(func(note network.Note) error {
			published = append(published, note)
			return nil
		}),
	)
	e, err := engine.New(map[string]module.ModuleInfo{
		"search":     (&search.Search{}).HyfaeModule(),
		relay.HostID: (&searchNetworkHost{backfill: backfill}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	query(t, e, search.QueryRequest{Query: "lichen network", Scopes: []string{"posts"}, AskNetwork: true})
	if len(published) != 1 {
		t.Fatalf("published wants = %d, want 1", len(published))
	}
	want, ok := network.ParseWantList(published[0])
	if !ok {
		t.Fatal("published note is not a want-list")
	}
	// The want is on the wire at the real now; the fetched post CLAIMS
	// to be two years old (a backfill of old content) but ARRIVED today.
	old := time.Now().Add(-2 * 365 * 24 * time.Hour)
	if err := store.Notes().Save(context.Background(), network.Note{
		ID: "p-backfilled", Kind: 1,
		Content: "lichen network ancient growth",
		Author:  social.Contact{Node: social.NewNode("peer-a", "")},
		// The wire claim: two years old.
		Timestamp: old,
		// The arrival: now (what the store would stamp; set explicitly
		// so the test does not depend on clock skew between the want's
		// publish and this save).
		ArrivedAt: func() *time.Time { t := time.Now(); return &t }(),
	}); err != nil {
		t.Fatalf("seed backfilled post: %v", err)
	}
	if old.After(time.Now()) || !old.Before(time.Now().Add(-365*24*time.Hour)) {
		t.Fatalf("fixture drifted: the claimed timestamp must sit two years back")
	}

	row := standingQueries(t, e)
	if len(row.Queries) != 1 {
		t.Fatalf("rows = %d, want 1", len(row.Queries))
	}
	if row.Queries[0].Handle != want.Handle {
		t.Fatalf("handle = %s, want %s", row.Queries[0].Handle, want.Handle)
	}
	if row.Queries[0].GatheredCount != 1 {
		t.Fatalf("gatheredCount = %d, want 1: a post the want fetched today counts, whatever it claims", row.Queries[0].GatheredCount)
	}
	if len(row.Queries[0].Samples) != 1 || row.Queries[0].Samples[0].ID != "p-backfilled" {
		t.Fatalf("samples = %+v, want the backfilled post", row.Queries[0].Samples)
	}
}
