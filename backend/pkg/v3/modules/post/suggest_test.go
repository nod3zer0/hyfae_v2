package post_test

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// The suggestTags op (tag-suggestion ticket 01): embed the draft,
// KNN over the stored per-note embeddings, rank tags by
// similarity-weighted frequency. The model is injected through a
// suggest-host pseudo-module (the relayhost pattern), so the tests
// run on a hand-built model whose geometry is legible by inspection
// rather than a real checkpoint.

// suggestModel is a hand-built static-embedding model shaped exactly
// like the served artifact loads, but tiny: whole words map to
// axis-aligned unit vectors. The post module only ever sees Embed's
// behavior through the seam, never this struct.
type suggestModel struct {
	// pieces maps a word to its axis; a word not here is OOV.
	pieces map[string]int
	axes   [][]float32
}

func (m *suggestModel) Embed(text string) ([]float32, bool) {
	// Mean of per-word vectors, L2-normalized — the real model's
	// shape (mean of token rows), so multi-word contents embed like
	// they will in production.
	var acc []float32
	n := 0
	for _, word := range strings.Fields(text) {
		axis, ok := m.pieces[word]
		if !ok {
			continue
		}
		if acc == nil {
			acc = make([]float32, len(m.axes[axis]))
		}
		for i, x := range m.axes[axis] {
			acc[i] += x
		}
		n++
	}
	if n == 0 {
		return nil, false
	}
	var norm float64
	for i := range acc {
		acc[i] /= float32(n)
		norm += float64(acc[i]) * float64(acc[i])
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return nil, false
	}
	for i := range acc {
		acc[i] /= float32(norm)
	}
	return acc, true
}

// twoTopicModel: a "go" axis and an "art" axis — the two clusters
// every test below seeds and ranks between.
func twoTopicModel() *suggestModel {
	return &suggestModel{
		pieces: map[string]int{
			"golang": 0, "compiler": 0, "rust": 0,
			"painting": 1, "gallery": 1, "museum": 1,
		},
		axes: [][]float32{{1, 0}, {0, 1}},
	}
}

// suggestHost is the relayhost-style pseudo-module carrying the
// suggester seam: registered under suggest.HostID, resolved by the
// post module at Provision. Same shape as post's feedHost fixture
// (absent host = feature off, never a provisioning failure).
type suggestHost struct {
	model interface {
		Embed(string) ([]float32, bool)
	}
}

func (h *suggestHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "suggesthost", New: func() module.Module { return h }}
}

// Embed delegates to the carried model — the host IS the module the
// post module resolves, so it must itself satisfy suggest.Model.
func (h *suggestHost) Embed(text string) ([]float32, bool) {
	return h.model.Embed(text)
}

// newSuggestUser is newUser with the suggester host registered: the
// fixture every suggestTags test stands on.
func newSuggestUser(t *testing.T, net *enginetest.FakeNetwork, model interface {
	Embed(string) ([]float32, bool)
}) *user {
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
		"suggesthost": (&suggestHost{model: model}).HyfaeModule(),
		"post":        (&post.Post{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &user{id: id, store: store, engine: e}
}

func TestSuggest_RanksCorpusTagsBySimilarity(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newSuggestUser(t, net, twoTopicModel())

	// 3 posts in the go cluster, each carrying its topic tag plus a
	// shared one; 2 in the art cluster.
	for _, c := range []struct{ content, tag, extra string }{
		{"golang compiler", "go", "tech"},
		{"rust compiler", "go", "tech"},
		{"golang golang", "go", "tech"},
		{"painting gallery", "art", "culture"},
		{"museum gallery", "art", "culture"},
	} {
		alice.handle(t, "create", post.CreateRequest{
			Content: c.content,
			Tags:    []string{c.tag, c.extra},
		}, &post.CreateResponse{})
	}

	var resp post.SuggestTagsResponse
	alice.handle(t, "suggestTags", post.SuggestTagsRequest{Content: "golang compiler"}, &resp)
	if len(resp.Suggestions) == 0 {
		t.Fatal("no suggestions for a draft the corpus clearly matches")
	}
	byTag := map[string]float64{}
	for _, s := range resp.Suggestions {
		byTag[s.Tag] = s.Score
	}
	// The draft sits in the go cluster: its cluster's tags must
	// outrank the other cluster's, similarity-weighted.
	if byTag["go"] <= byTag["art"] {
		t.Fatalf("go score %v must beat art score %v", byTag["go"], byTag["art"])
	}
	if byTag["tech"] <= byTag["culture"] {
		t.Fatalf("tech score %v must beat culture score %v", byTag["tech"], byTag["culture"])
	}
}

func TestSuggest_ExcludesDraftsOwnTags(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newSuggestUser(t, net, twoTopicModel())

	alice.handle(t, "create", post.CreateRequest{Content: "golang compiler", Tags: []string{"go"}}, &post.CreateResponse{})

	var resp post.SuggestTagsResponse
	// The draft already carries "go": the op must not offer it back.
	alice.handle(t, "suggestTags", post.SuggestTagsRequest{Content: "golang compiler", Tags: []string{"go"}}, &resp)
	for _, s := range resp.Suggestions {
		if s.Tag == "go" {
			t.Fatal("suggested a tag the draft already carries")
		}
	}
}

func TestSuggest_NoMatchAndEmptyCorpusAreEmptyNotError(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newSuggestUser(t, net, twoTopicModel())

	// Empty corpus: "no idea" is a legitimate answer, not an error.
	var resp post.SuggestTagsResponse
	alice.handle(t, "suggestTags", post.SuggestTagsRequest{Content: "golang"}, &resp)
	if len(resp.Suggestions) != 0 {
		t.Fatalf("empty corpus returned %d suggestions, want 0", len(resp.Suggestions))
	}

	// A draft entirely out of the model's vocabulary embeds to nothing
	// (Embed ok=false): same empty-not-error answer.
	alice.handle(t, "create", post.CreateRequest{Content: "golang", Tags: []string{"go"}}, &post.CreateResponse{})
	alice.handle(t, "suggestTags", post.SuggestTagsRequest{Content: "zzz unembeddable"}, &resp)
	if len(resp.Suggestions) != 0 {
		t.Fatalf("unembeddable draft returned %d suggestions, want 0", len(resp.Suggestions))
	}
}

func TestSuggest_LimitBoundsAndScoresDescend(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newSuggestUser(t, net, twoTopicModel())

	for _, c := range []string{"golang", "rust", "compiler", "golang golang"} {
		alice.handle(t, "create", post.CreateRequest{Content: c, Tags: []string{"go", "tech"}}, &post.CreateResponse{})
	}

	var resp post.SuggestTagsResponse
	alice.handle(t, "suggestTags", post.SuggestTagsRequest{Content: "golang", Limit: 1}, &resp)
	if len(resp.Suggestions) != 1 {
		t.Fatalf("Limit=1 returned %d suggestions", len(resp.Suggestions))
	}
	alice.handle(t, "suggestTags", post.SuggestTagsRequest{Content: "golang"}, &resp)
	if len(resp.Suggestions) != 2 {
		t.Fatalf("default limit returned %d suggestions, want 2 (go, tech)", len(resp.Suggestions))
	}
	for i := 1; i < len(resp.Suggestions); i++ {
		if resp.Suggestions[i-1].Score < resp.Suggestions[i].Score {
			t.Fatalf("suggestions not sorted by score: %v", resp.Suggestions)
		}
	}
}

// TestSuggest_NearestBeatNewestInACrowdedCorpus pins the KNN pool
// against the newest-K bug: reading only K (8) rows newest-first and
// tagging them would make recency the ranking, not similarity. Ten
// newer art posts sit above one older go post in the read order — a
// "go" draft must still get "go" suggested, which only happens if
// every read row is scored and the K nearest kept.
func TestSuggest_NearestBeatNewestInACrowdedCorpus(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newSuggestUser(t, net, twoTopicModel())
	ctx := t.Context()

	// The go post, older.
	goNote := testNoteSuggest("old-go", 100, "go")
	goNote.Kind = post.Kind
	if err := alice.store.Notes().Save(ctx, goNote); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := alice.store.Notes().SaveEmbedding(ctx, "old-go", []float32{1, 0}); err != nil {
		t.Fatalf("SaveEmbedding: %v", err)
	}
	// Ten newer art posts (timestamps above the go post, so a
	// newest-first read of <=10 rows never even sees it).
	for i := 0; i < 10; i++ {
		id := string(rune('a'+i)) + "-art"
		artNote := testNoteSuggest(id, int64(200+i), "art")
		artNote.Kind = post.Kind
		if err := alice.store.Notes().Save(ctx, artNote); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if err := alice.store.Notes().SaveEmbedding(ctx, id, []float32{0, 1}); err != nil {
			t.Fatalf("SaveEmbedding: %v", err)
		}
	}

	var resp post.SuggestTagsResponse
	alice.handle(t, "suggestTags", post.SuggestTagsRequest{Content: "golang compiler"}, &resp)
	var goScore, artScore float64
	for _, s := range resp.Suggestions {
		switch s.Tag {
		case "go":
			goScore = s.Score
		case "art":
			artScore = s.Score
		}
	}
	if goScore <= 0 {
		t.Fatalf("the older go note was invisible to the ranker: %+v", resp.Suggestions)
	}
	if goScore <= artScore {
		t.Fatalf("go score %v must beat the newer art notes' %v", goScore, artScore)
	}
}

// testNoteSuggest is the sql-store shape of a note (the repository
// seam's testNote lives in another package's tests).
func testNoteSuggest(id string, ts int64, tags ...string) network.Note {
	return network.Note{
		ID:        id,
		Content:   "content of " + id,
		Timestamp: time.Unix(ts, 0).UTC(),
		Author:    social.Contact{Node: social.NewNode("author-"+id, "")},
		Kind:      1,
		Tags:      tags,
	}
}

// TestSuggest_BackfillWorkerEmbedsPreExistingNotes is the on-demand
// half of ticket §3: a corpus stored before the artifact arrived (or
// stored while no model was configured) joins the KNN corpus through
// the module's Worker, not never.
func TestSuggest_BackfillWorkerEmbedsPreExistingNotes(t *testing.T) {
	// The cadence var is captured when the engine starts the worker,
	// so it must be shrunk before newSuggestUser builds the engine
	// (the RedeliveryCooldown test convention).
	old := post.EmbedBackfillCadence
	post.EmbedBackfillCadence = 10 * time.Millisecond
	t.Cleanup(func() { post.EmbedBackfillCadence = old })

	net := &enginetest.FakeNetwork{}
	alice := newSuggestUser(t, net, twoTopicModel())

	// Stored after boot through the store directly (the pre-artifact
	// corpus shape: present in storage, absent from the embedding
	// table) — only a cadence tick can pick it up, so the test
	// genuinely exercises the worker loop.
	note := network.Note{
		ID: "pre1", Content: "golang compiler", Timestamp: time.Unix(100, 0).UTC(),
		Author: social.Contact{Node: social.NewNode("author-pre", "")},
		Kind:   1, Tags: []string{"go"},
	}
	if err := alice.store.Notes().Save(t.Context(), note); err != nil {
		t.Fatalf("Save: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var rows []repository.NoteEmbedding
	for time.Now().Before(deadline) {
		var err error
		rows, err = alice.store.Notes().EmbeddingsForSuggest(t.Context(), 1, 8)
		if err != nil {
			t.Fatalf("EmbeddingsForSuggest: %v", err)
		}
		if len(rows) == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(rows) != 1 || rows[0].NoteID != "pre1" {
		t.Fatalf("backfill never embedded the pre-existing note: %+v", rows)
	}
	if v := rows[0].Vector; len(v) != 2 || v[0] != 1 || v[1] != 0 {
		t.Fatalf("backfilled vector = %v, want the go axis [1 0]", v)
	}
}

func TestSuggest_NoModelNoFailure(t *testing.T) {
	// An engine without a suggest host (the pre-feature shape, and
	// the module-test setups): the op answers empty rather than
	// failing, the same optional-by-design degrade conn nil carries.
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var resp post.SuggestTagsResponse
	alice.handle(t, "suggestTags", post.SuggestTagsRequest{Content: "anything"}, &resp)
	if len(resp.Suggestions) != 0 {
		t.Fatalf("no-model engine returned %d suggestions, want 0", len(resp.Suggestions))
	}
}
