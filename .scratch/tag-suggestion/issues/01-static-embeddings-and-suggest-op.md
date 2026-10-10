# 01: Static embeddings and the tag-suggest op

Type: task
Status: implemented

## Question

Build the local Model2Vec inference path and the tag suggestion
surface:

1. **Embedding core** (`pkg/v3/embedding` or similar): load a
   static-embedding checkpoint (int8 quantized table + tokenizer),
   embed text via token lookup → weighted mean → L2 normalize.
   Pure Go, no cgo, must compile for GOOS=js.
2. **Tokenization**: the checkpoint's tokenizer is multilingual-e5's
   (WordPiece-style). Either port the tokenizer or pre-tokenize at
   conversion time — the served artifact shape is this ticket's to
   decide, but EN+CZ must work.
3. **Embedding persistence**: store per-note embeddings (blob
   column or sidecar table next to `note_tags`), computed on ingest
   (worker/subscription path) and on demand.
4. **`post.tags.suggest` op** (or a dedicated module — check the
   module boundaries): embed the draft, KNN over stored embeddings,
   rank tags by similarity-weighted frequency, return top-N with
   scores. K and the similarity floor are tuning constants.
5. **Repository seam**: whatever ListForKNN the op needs
   (id + embedding + tags per note).

Test-first at each seam; the embedding math (weighted mean, L2,
cosine) is unit-testable without the real model; the checkpoint
loading gets a tiny fixture built by hand (a mini vocab + table),
with the real artifact handled by a separate delivery ticket.

Out of scope: the browser download prompt, model conversion
tooling, the 18MB delivery path (ticket 02); remote embedder.

## Seams (pre-agreed, TDD order)

1. `embedding.Model.Embed(text string) (Vec, bool)` — one text to one
   vector. Pure Go; unit tests on the math (mean, L2, empty/OOV) and
   on a hand-built mini model; a real-checkpoint golden test runs
   only when the artifact is present (skipped otherwise — the 64MB
   download is ticket 02's delivery concern).
2. `repository.NoteRepository` extension: `SaveEmbedding`,
   `EmbeddingsForSuggest` — persisted per-note vectors + tags, the
   KNN corpus. Tested at the sqlstore seam (`:memory:`).
3. `post.suggestTags` op — the KNN ranker over the corpus. Tested at
   the engine Handle seam (the post_test.go newUser harness).

## Implementation notes (2026-07-29)

Built TDD-first at the three seams above. All green; full backend
suite green; `make wasm` cross-compiles the FFI package unchanged.

**What was built**

1. **`pkg/v3/embedding`** — the inference core, pure Go, no cgo:
   - `charsmap.go`: the precompiled SentencePiece charsmap (the
     tokenizer's first normalizer) — darts-clone double-array trie
     reader (unit bit layout pinned from darts.h / spm_precompiled) +
     the HF Precompiled normalize loop (grapheme-level via
     `rivo/uniseg`, already a transitive dep).
   - `embedding.go`: `Embed` (mean of piece rows → L2), `Tokenize`
     (charsmap → space-squash → Metaspace → per-pre-token Unigram
     Viterbi), `Cosine`. SIF/Zipf weighting is baked into the table
     at distillation (model2vec distillation.py), so runtime is an
     unweighted mean — re-doing it would double-apply.
   - `load.go`: the artifact format ("HYFE", version 1): header,
     int8-quantized rows with a single f32 dequant scale (model2vec
     quantization.py semantics), charsmap blob, piece table with
     Unigram scores. The v1 vocab cap is a sanity bound (16.7M), not
     a format limit — subset *or full* checkpoint both load (the
     subset decision is now ticket 02's; see below).
   - `testdata/static-embedding.hyfm` golden test exists and skips
     until the converter produces the artifact.

2. **Persistence** — `note_embeddings` sidecar table (FK CASCADE,
   same shape as `note_tags`), one row per note, vector as JSON.
   `NoteRepository.SaveEmbedding` + `EmbeddingsForSuggest(kind,
   limit)` (sqlc-generated `queries/embeddings.sql`; corpus rules
   match every other read: kind-filtered, discovery-excluded).

3. **`post.suggestTags` op** (`pkg/v3/modules/post/suggest.go`) —
   embed draft → read a 200-row newest-first KNN pool → score all,
   keep K=8 nearest above cosine floor 0.1 → similarity-weighted tag
   frequency, top-N (default 5, cap 20), draft's own tags excluded.
   Every model-side absence (no host, OOV draft, empty corpus) is an
   empty answer, never an error.

**Key decisions taken during the build**

- **Tokenizer**: the ticket left "port vs pre-tokenize" open. Chose
  port (Viterbi over the artifact's piece table) — it keeps the
  served artifact a pure table + scores and the ~17MB tokenizer.json
  out of the download, and matches the reference pipeline exactly.
- **The chosen checkpoint is 64-dim, not 256** (`config.json`
  `apply_pca: 64`, safetensors header `[250002, 64]` F32 — the HF
  listing's 256 is wrong). The golden test asserts 64.
- **Model host**: `pkg/v3/modules/suggest` is not a module — it is
  the HostID + Model seam (relayhost pattern). Post resolves
  `suggest.Model` from a `suggesthost` sibling; FFI root registers a
  DataDir-lazy-loading host when `DataDir/static-embedding.hyfm`
  exists. Browser tier: nominal DataDir → no host → op answers
  empty, until ticket 02's bytes-through-an-op delivery.
- **Embedding is best-effort at ingest**: create + the posts
  subscription compute and store the vector; a failure costs one
  note's vote, never the note (logged, not propagated).
- **On-demand = the backfill Worker** (code-review fix): post gained
  `Run` (module.Worker) — boot pass + slow trickle
  (`EmbedBackfillCadence`, exported var per the RedeliveryCooldown
  convention) over `NotesNeedingEmbedding` (LEFT-JOIN-IS-NULL read,
  content carried so no per-row re-read). A corpus stored before the
  artifact arrived joins incrementally instead of never — ticket §3
  asked for "on demand" and the review caught it missing.
- **The seam lives inside post** (code-review fix): started as a
  `pkg/v3/modules/suggest` package, folded back into post.go as the
  unexported `suggestModel` interface + `suggestHostID` const — the
  labelDetacher/aliasQuerier/followsHost convention (sibling-resolved
  seams are declared by the resolver, and relay.Host exists only
  because the *module* needs its own View()/Conn()). FFI registers
  the host under the "suggesthost" literal.
- **KNN reads a pool (200), not K** — pinned by regression test
  `TestSuggest_NearestBeatNewestInACrowdedCorpus` (a "newest 8 rows
  vote" implementation fails it by construction).

**Open questions / ticket 02 hand-off**

- ~~Converter tool~~ **DONE (2026-10-10, follow-up change):**
  `cmd/hyfmx` converts model.safetensors + tokenizer.json → .hyfm
  (charsmap blob carried verbatim from the HF base64 field — the
  loader reads the exact blob shape; Unigram scores; model2vec
  quantization.py int8 scale; `-full` flag for the whole table).
  Golden artifact produced from the real checkpoint:
  `pkg/v3/embedding/testdata/static-embedding.hyfm`, **9.12 MB**,
  113,320/250,002 pieces kept by a script-based Latin subset
  (keep a piece iff every char is ASCII/▁/Latin-letter/Latin
  punctuation; specials dropped). The golden test now runs instead
  of skipping. Subset sanity measured on the real artifact:
  cross-lingual EN~CS pairs score 0.86-0.93 while cross-topic pairs
  score 0.72-0.80, so the translation-signal ordering survives the
  subset — the "quality disappoints → ship fuller" fallback (the
  `-full` path, 16 MB) exists but was not needed.
- ~~`suggestSimilarityFloor = 0.1` not yet measured~~ **MEASURED
  (2026-10-10):** pairwise cosine over 190 EN+CS sentence pairs on
  the golden artifact spans **0.722..0.939 (p10 0.784)** — e5-family
  mean-pooled vectors never land near zero, so a low floor is inert
  by construction and discrimination rests on K + weighting. The
  constant stays at 0.1 (raising it into the living band would be an
  arbitrary cut without real-corpus evidence); the doc comment and
  the ticket now say this rather than promising a future
  re-measurement.
- Browser download prompt + bytes-through-an-op delivery of the
  artifact: still ticket 02. The artifact's real size is 9.12 MB
  (better than the spec's ~18 MB budget; the spec's decision-4
  numbers can be corrected when that ticket ships).

**Pre-existing flakes seen during the final full-suite runs** (same
kind ticket 06 documents; neither reproduces in isolation — the
follow test ×5, the watermark test ×5):

- `TestFollow_AddReturnsBeforeSlowListener` (follow_test.go:424):
  the `select` there has two cases — `started` (listener began) and
  `done` (add returned) — and under full-suite load both are ready,
  so Go's random case selection can take `started` and `t.Fatal`
  even though the add *did* return without waiting (the behavior
  under test). Needs a check that `done` is also ready before
  failing; a fix belongs to the follow package, not this ticket.
- `TestWatermarkPublish_SecondPublishReplaces` (watermark_test.go:156):
  the comment at watermark_test.go:110 already acknowledges the
  worker's boot publish races the test's own op — but only its
  sibling was fixed to assert on the op's own output. Under load the
  worker's boot pass can read the store between the test's two
  `saveNote` calls (counting just n1) and have its note *recorded*
  after the op's second publish, so `latest()` — and the
  `count() > before` check feeding it — see the worker's count-1
  note instead of the op's count-2 one. Same fix as the sibling:
  assert on the op's own output, not `latest()`.

- `TestFollowDoesNotFreezeRequestChannel` (`cmd/hyfae_ffi`): hit the
  package's 10-minute timeout in the same loaded run, with the
  goroutine dump showing everything — including the runtime's own GC
  scavengers — parked in `GC scavenge wait`, i.e. the process was
  starved of CPU by the parallel suites, not deadlocked in project
  code. It stands up real libp2p/yggdrasil transports, so it is the
  suite's most machine-pressure-sensitive test. Passes in 0.04s
  alone.

All three are causally independent of this change — `go list -deps`
shows neither `modules/follow` nor `modules/rendezvous` depends on
`modules/post` or `embedding`, so no goroutine added here runs in
their test processes; the FFI test builds the engine but resolves no
`suggesthost` (no artifact in the test DataDir), so the suggestion
path is inert there. The isolate-green + zero-dependency pairing is
the documented signature of the ticket-06 flakes. A full run at the
end of the previous session was green end to end; in both of
today's runs every other package passed.
