// In-package test for perf-hardening ticket 07: embedNote's burst guard
// and input cap need the unexported suggester/store wiring, which the
// external suggest_test.go fixtures reach through the engine (where the
// guard would need eleven live subscriptions to trip). The two external
// embed entry points (create's embedNoteLive, ingest's embedNote) are
// both driven here directly.
package post

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// countingSuggester records the content lengths it was asked to embed -
// the input cap's proof.
type countingSuggester struct {
	lengths []int
}

func (s *countingSuggester) Embed(content string) ([]float32, bool) {
	s.lengths = append(s.lengths, len(content))
	return []float32{1, 0}, true
}

// embeddingsSaved reads the store's embeddings via the KNN corpus read
// (the one embedding read the repository exposes).
func embeddingsSaved(t *testing.T, store *sqlstore.SQLStore, kind int) map[string][]float32 {
	t.Helper()
	rows, err := store.Notes().EmbeddingsForSuggest(context.Background(), kind, 1000)
	if err != nil {
		t.Fatalf("EmbeddingsForSuggest: %v", err)
	}
	out := map[string][]float32{}
	for _, row := range rows {
		out[row.NoteID] = row.Vector
	}
	return out
}

func TestEmbedNote_BurstGuardDefersToBackfill(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	suggester := &countingSuggester{}
	p := &Post{suggester: suggester, notes: store.Notes()}
	save := func(id string) {
		t.Helper()
		note := network.Note{
			ID: id, Kind: 1, Content: "held " + id,
			Author: social.Contact{Node: social.NewNode("author", "")},
		}
		if err := store.Notes().Save(context.Background(), note); err != nil {
			t.Fatalf("save %s: %v", id, err)
		}
	}
	for _, id := range []string{"huge", "burst-0", "burst-1", "burst-2", "burst-3", "burst-4", "burst-5", "burst-6", "burst-7", "burst-8", "burst-9", "burst-10", "live"} {
		save(id)
	}

	// The input cap: a hostile-size note costs the 8 KB cap, not its
	// length - the embed saw 8192 bytes, not 65536.
	huge := network.Note{
		ID: "huge", Kind: 1, Content: strings.Repeat("x", 64<<10),
		Author: social.Contact{Node: social.NewNode("author", "")},
	}
	p.embedNote(context.Background(), huge)
	if len(suggester.lengths) != 1 || suggester.lengths[0] != 8<<10 {
		t.Fatalf("input cap: embed saw %v, want [8192]", suggester.lengths)
	}

	// The burst guard: eleven ingest embeds in one window - the
	// eleventh defers (no embedding saved for it), the tenth is stored.
	for i := 0; i < 11; i++ {
		ingest := network.Note{
			ID: fmt.Sprintf("burst-%d", i), Kind: 1, Content: "burst note",
			Author: social.Contact{Node: social.NewNode("author", "")},
		}
		p.embedNote(context.Background(), ingest)
	}
	saved := embeddingsSaved(t, store, 1)
	if _, ok := saved["burst-10"]; ok {
		t.Fatal("burst-10 embeded — the burst guard never deferred")
	}
	if _, ok := saved["burst-9"]; ok {
		t.Fatal("burst-9 embedded — the eleventh call should have deferred")
	}
	if _, ok := saved["burst-8"]; !ok {
		t.Fatal("the tenth inline embed vanished")
	}

	// The create path embeds unconditionally, past the threshold
	// (embedNoteLive - the latency-bearing entry).
	live := network.Note{
		ID: "live", Kind: 1, Content: "live create",
		Author: social.Contact{Node: social.NewNode("author", "")},
	}
	p.embedNoteLive(context.Background(), live)
	saved = embeddingsSaved(t, store, 1)
	if _, ok := saved["live"]; !ok {
		t.Fatal("the live create's embed was deferred")
	}
}

type neverEmbeddableSuggester struct{ calls int }

func (s *neverEmbeddableSuggester) Embed(string) ([]float32, bool) {
	s.calls++
	return nil, false
}

func TestBackfillEmbeddings_StopsWhenBatchMakesNoProgress(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	suggester := &neverEmbeddableSuggester{}
	p := &Post{suggester: suggester, notes: store.Notes()}
	for i := range embedBackfillBatch {
		note := network.Note{
			ID:        fmt.Sprintf("oov-%02d", i),
			Kind:      1,
			Content:   "entirely out of vocabulary",
			Timestamp: time.Unix(int64(i), 0).UTC(),
			Author:    social.Contact{Node: social.NewNode("author", "")},
		}
		if err := store.Notes().Save(context.Background(), note); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	done := make(chan struct{})
	go func() {
		p.backfillEmbeddings(ctx, embedBackfillBatch)
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("a full unembeddable batch kept the worker in its read loop")
	}
	if suggester.calls != embedBackfillBatch {
		t.Fatalf("Embed calls = %d, want exactly one attempt per row (%d)",
			suggester.calls, embedBackfillBatch)
	}
}
