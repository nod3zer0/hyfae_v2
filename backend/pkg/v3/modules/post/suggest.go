package post

import (
	"context"
	"fmt"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Tag suggestion (tag-suggestion ticket 01): local static embeddings
// rank a draft's likely tags from the notes this node already holds.
// The model is optional-by-design — resolved from a "suggesthost"
// sibling (the relayhost pattern), so an engine without one (every
// module-test setup, the browser tier before its download) runs the
// op as a permanent empty answer rather than a provisioning failure.

// suggestHostID is the sibling-module ID the post module resolves at
// Provision to find its embedding model — documented for the
// composition root (cmd/hyfae_ffi), which registers a host under this
// literal when the model artifact is present. Nothing is registered
// under it in module-test setups: the feature is simply off.
const suggestHostID = "suggesthost"

// suggestModel is the embedding surface the suggest feature needs,
// declared here rather than imported (the labelDetacher/aliasQuerier
// pattern): post never imports the embedding package, and the
// concrete *embedding.Model satisfies it structurally.
type suggestModel interface {
	// Embed turns text into a vector. ok is false when no known
	// piece matched (empty or entirely out-of-vocabulary text): the
	// caller treats that as "no suggestion", never as a zero vector
	// that would cosine-match everything.
	Embed(text string) (v []float32, ok bool)
}

// suggestK is how many nearest notes vote (the K of KNN). Small on
// purpose: the corpus is one node's held posts, thousands of rows at
// most, and the vote is similarity-weighted so a far neighbor barely
// counts anyway.
const suggestK = 8

// suggestCorpusLimit caps how many stored embeddings the op reads
// per call — the KNN candidate pool. It is a scan bound over the
// newest embedded notes (the repository read's own newest-first
// order), deliberately K-independent: with a small K the answer must
// come from the K nearest of the whole read, never from "whatever
// rows the read happened to return", so the pool must comfortably
// exceed K.
const suggestCorpusLimit = 200

// suggestSimilarityFloor is the cosine below which a neighbor does
// not vote at all. It is now measured, and the measurement says the
// floor is effectively inert for this model family: on the golden
// artifact (the real checkpoint through hyfmx), pairwise cosine over
// 190 EN+CS sentence pairs — deliberately including unrelated ones —
// spans 0.722..0.939 (p10 0.784). e5-family mean-pooled vectors
// simply never land near 0; there is no "unrelated mass below the
// floor" for a low floor to hold back. Discrimination therefore
// comes from K (nearest-8) plus the similarity weighting, and the
// floor's remaining job is to exclude degenerate cases (near-zero
// drafts) rather than to shape quality. Raising it toward the
// measured band (say 0.75) would be an arbitrary cut inside the
// living part of the distribution and needs real-corpus evidence to
// justify — recorded on the ticket as a follow-up if suggestion
// quality disappoints.
const suggestSimilarityFloor = 0.1

// defaultSuggestLimit is the op's response size when the request
// does not name one: enough to fill a suggestion chip row, few
// enough that every chip carries real signal.
const defaultSuggestLimit = 5

// maxSuggestLimit caps a hostile or careless request: everything
// above it is clipped, the same discipline feed limits carry.
const maxSuggestLimit = 20

// SuggestTagsRequest asks for tag suggestions for a draft.
type SuggestTagsRequest struct {
	Content string `json:"content"`
	// Tags the draft already carries: they are excluded from the
	// suggestions (the user picked them already) and normalize like
	// create's.
	Tags []string `json:"tags"`
	// Limit caps the response; 0 or negative means the default (5),
	// above 20 clipped. Suggestions are scored, highest first.
	Limit int `json:"limit"`
}

// SuggestTagsResponse is the ranked suggestion list. Scores are the
// summed cosine similarity of the K nearest above-floor notes that
// carry each tag — a raw evidence total, not a probability: it grows
// with how many neighbors carry the tag, sits in [0, K] by
// construction (each neighbor contributes at most 1.0), and is
// meaningful only as an ordering within one response, never across
// drafts or corpora.
type SuggestTagsResponse struct {
	Suggestions []TagSuggestion `json:"suggestions"`
}

// TagSuggestion is one suggested tag with its score.
type TagSuggestion struct {
	Tag   string  `json:"tag"`
	Score float64 `json:"score"`
}

// handleSuggestTags embeds the draft, finds the nearest K notes by
// cosine, and ranks their tags by similarity-weighted frequency.
// Every failure mode of the pipeline is "no suggestions", not an
// error: no model (feature off), unembeddable draft (OOV), empty
// corpus (nothing held yet) — all legitimate empty answers the UI
// renders as nothing, never as a broken suggestion box.
func (p *Post) handleSuggestTags(ctx context.Context, req SuggestTagsRequest) (SuggestTagsResponse, error) {
	resp := SuggestTagsResponse{Suggestions: []TagSuggestion{}}
	if p.suggester == nil {
		return resp, nil
	}
	vec, ok := p.suggester.Embed(req.Content)
	if !ok || len(vec) == 0 {
		return resp, nil
	}

	pool, err := p.notes.EmbeddingsForSuggest(ctx, Kind, suggestCorpusLimit)
	if err != nil {
		return resp, fmt.Errorf("post: suggest: corpus read: %w", err)
	}
	own := normalizeTags(req.Tags)
	excluded := make(map[string]bool, len(own))
	for _, t := range own {
		excluded[t] = true
	}

	// KNN: score every candidate in the pool against the draft and
	// keep the K nearest above the floor. Only those vote — the pool
	// exists precisely so "nearest" means nearest of everything read,
	// not "whatever rows came back first".
	type scoredNote struct {
		sim  float64
		tags []string
	}
	var top []scoredNote
	for _, n := range pool {
		sim := cosineSimilarity(vec, n.Vector)
		if sim <= suggestSimilarityFloor {
			continue
		}
		top = append(top, scoredNote{sim: sim, tags: n.Tags})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].sim > top[j].sim })
	if len(top) > suggestK {
		top = top[:suggestK]
	}

	// Similarity-weighted frequency: each neighbor votes for its own
	// tags with its cosine to the draft. Weighted by cosine rather
	// than counting, so the K nearest do not drown the nearest-of-all
	// — a note 0.9-close carrying "go" says more about "go" than four
	// notes at 0.2 combined.
	weighted := make(map[string]float64)
	for _, n := range top {
		for _, tag := range n.tags {
			if excluded[tag] {
				continue
			}
			weighted[tag] += n.sim
		}
	}

	limit := req.Limit
	if limit <= 0 {
		limit = defaultSuggestLimit
	}
	if limit > maxSuggestLimit {
		limit = maxSuggestLimit
	}
	out := make([]TagSuggestion, 0, len(weighted))
	for tag, score := range weighted {
		out = append(out, TagSuggestion{Tag: tag, Score: score})
	}
	// Highest score first; ties break alphabetically so the response
	// is deterministic (a map iteration order must never reach a
	// caller that renders it).
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Tag < out[j].Tag
	})
	if len(out) > limit {
		out = out[:limit]
	}
	resp.Suggestions = out
	return resp, nil
}

// embedNote writes note's embedding into the KNN corpus — the
// on-ingest half of persistence (create and the subscription handler
// both land here). Best-effort by design: an embed or store failure
// costs one note's vote in future suggestions, never the note itself,
// so it is logged-and-dropped rather than propagated (the honesty
// rule's silent-degradation exception: the loss is bounded, local,
// and self-healing through the upsert on the next embed).
// embedNote is the subscription loop's entry: the burst guard applies
// (perf-hardening ticket 07) — past ten inline embeds in one window, a
// catch-up flood defers to the backfill worker, so the ingest loop
// keeps its latency budget. The create path embeds through
// embedNoteLive, unconditionally (its embed is latency-bearing).
func (p *Post) embedNote(ctx context.Context, note network.Note) {
	if p.suggester == nil {
		return
	}
	if !p.embedAllow() {
		return
	}
	p.embedNoteLive(ctx, note)
}

// embedNoteLive embeds without the burst guard — the create path and
// the backfill worker's own writes.
func (p *Post) embedNoteLive(ctx context.Context, note network.Note) {
	if p.suggester == nil {
		return
	}
	// The input cap (ticket 07): content beyond 8 KB is truncated for
	// embedding — the weighted mean's quality contribution past the
	// first pages of text is marginal next to the unbounded tokenize
	// cost on a hostile-size note.
	content := note.Content
	if len(content) > embedInputCap {
		content = content[:embedInputCap]
	}
	vec, ok := p.suggester.Embed(content)
	if !ok {
		return
	}
	if err := p.notes.SaveEmbedding(ctx, note.ID, vec); err != nil {
		if p.log != nil {
			p.log.Error("post: suggest: save embedding", "noteID", note.ID, "err", err)
		}
	}
}

// embedBurstState is the inline-embed window: how many notes the
// subscription loop embedded since the window opened. Exported and
// var-typed (the EmbedBackfillCadence convention) so tests can shrink
// the window.
var embedBurstWindow = time.Minute

// embedBurstThreshold is how many inline embeds one window allows
// before the burst guard defers further ingest embeds to the backfill
// worker (perf-hardening ticket 07).
const embedBurstThreshold = 10

// embedInputCap bounds the tokenized content per note (ticket 07):
// 8 KB covers any honest post; hostile-size notes cost the cap, not
// their length.
const embedInputCap = 8 << 10

// embedAllow advances and judges the burst window. Live creates bypass
// this (their embed is latency-bearing); only the subscription loop
// asks.
func (p *Post) embedAllow() bool {
	now := time.Now()
	if p.embedBurstOpen.IsZero() || now.Sub(p.embedBurstOpen) >= embedBurstWindow {
		p.embedBurstOpen = now
		p.embedBurstCount = 0
	}
	p.embedBurstCount++
	return p.embedBurstCount <= embedBurstThreshold
}

// EmbedBackfillCadence is how often the post module's worker walks a
// batch of held posts that have no embedding yet and computes one —
// the on-demand half of ticket 01 §3: a corpus stored before the
// model artifact arrived joins the KNN corpus incrementally instead
// of never. Exported and var-typed (the RedeliveryCooldown
// convention) so tests can shrink it; production defaults to a slow
// trickle — backfilling the whole backlog fast would burn the device
// for a feature whose suggestions are already good on the newest
// embedded notes.
var EmbedBackfillCadence = 5 * time.Minute

// embedBackfillBatch bounds one worker pass. Bounded so a pass
// interleaves with the pass's own embed cost (real model inference
// per row) rather than blocking shutdown on an unbounded sweep.
const embedBackfillBatch = 32

// embedBootBackfillBatch bounds the boot pass only. The model
// artifact usually arrives long after the corpus it should serve
// (the measured case: 5661 held notes, 65 embeddings, and a boot
// pass of 32 draining the backlog at ~400 notes an hour) — so the
// catch-up at boot drains the whole backlog in one pass. Embedding
// is a table lookup + weighted mean (milliseconds for thousands of
// notes), and the loop still yields to ctx between batches, so
// shutdown latency stays bounded.
const embedBootBackfillBatch = 4096

// Run is the backfill worker: at boot, compute and store embeddings
// for every held post that lacks one (in embedBootBackfillBatch
// batches); after that, keep up with new arrivals in bounded
// embedBackfillBatch passes per tick. Every absence is a quiet
// no-op — no suggester means nothing can be embedded, and Run
// simply idles on the tick (the engine supervises Workers for every
// module, and post is always in the standard manifest, feature
// present or not; only the cheap tick and the batch query are paid,
// and only when a suggester exists).
func (p *Post) Run(ctx context.Context) error {
	t := time.NewTicker(EmbedBackfillCadence)
	defer t.Stop()
	// The boot drain: the artifact usually landed on a previous run,
	// and the first suggestions a user asks for should already see
	// the corpus — all of it, not the first 32 notes.
	p.backfillEmbeddings(ctx, embedBootBackfillBatch)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			p.backfillEmbeddings(ctx, embedBackfillBatch)
		}
	}
}

// backfillEmbeddings embeds up to [batch] notes per pass, looping
// while a full batch comes back (the boot drain calls it with
// embedBootBackfillBatch; the ticker with embedBackfillBatch — a
// full 32 keeps that pass looping too, which is the keep-up shape:
// arrivals faster than one batch per tick drain over consecutive
// ticks). Best-effort like embedNote: an embed failure (OOV
// content) leaves the note unembedded and it surfaces on the next
// pass; a store failure logs and moves on (the row will re-surface,
// no state lost).
func (p *Post) backfillEmbeddings(ctx context.Context, batch int) {
	if p.suggester == nil || p.notes == nil {
		return
	}
	// A full batch is not necessarily forward progress: OOV rows and failed
	// saves leave no embedding, so the newest-first query can return the same
	// rows on every pass. Attempt each ID once per invocation and stop when a
	// read contains no new ID rather than spinning the worker forever.
	attempted := make(map[string]struct{}, batch)
	for {
		// A pass racing shutdown is shutdown, not a failure: the boot
		// pass runs while engine.Shutdown may already be canceling
		// its context (the module tests tear down in t.Cleanup). Bail
		// quietly rather than logging "context canceled" as an error.
		if ctx.Err() != nil {
			return
		}
		rows, err := p.notes.NotesNeedingEmbedding(ctx, Kind, batch)
		if err != nil {
			// Same rule for the race window (cancel lands between the
			// guard above and the query): shutdown is not a failure.
			if p.log != nil && ctx.Err() == nil {
				p.log.Error("post: suggest: backfill read", "err", err)
			}
			return
		}
		fresh := false
		for _, row := range rows {
			if _, seen := attempted[row.NoteID]; seen {
				continue
			}
			attempted[row.NoteID] = struct{}{}
			fresh = true
			vec, ok := p.suggester.Embed(row.Content)
			if !ok {
				continue // nothing known in the text; not an error
			}
			// Embedding writes are background saves too: leave the same
			// foreground/event-loop window the widen worker uses instead of
			// immediately reacquiring the sole WASM connection for every row.
			yieldBackfill()
			time.Sleep(backfillSaveBreath)
			if err := p.notes.SaveEmbedding(ctx, row.NoteID, vec); err != nil {
				if p.log != nil {
					p.log.Error("post: suggest: backfill save", "noteID", row.NoteID, "err", err)
				}
			}
		}
		if !fresh {
			return
		}
		// A short batch is the queue draining: the pass is done. A
		// full one may mean more behind it, so loop rather than wait
		// for the next tick.
		if len(rows) < batch {
			return
		}
	}
}

// cosineSimilarity is the suggest path's own dot product: vectors
// from the corpus and the draft are both unit-length (Embed L2-
// normalizes, and the stored vectors were Embed's output), so
// cosine is the plain dot. Defined locally rather than importing the
// embedding package for one function — the suggest host seam keeps
// that whole package out of post's graph.
func cosineSimilarity(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0
	}
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return s
}
