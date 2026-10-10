# 03: Declare a post's language (NIP-32 `lang` label)

Type: task
Status: done
Blocked by: 01

## Question

Let an author say what language a post is in, on the wire, so a reader's
client can act on it. This ticket is the label alone — no editions, no
switching, no grouping. It ships value on its own (a reader can see and
trust the declared language) and it is the wire fact everything in
tickets 04-06 is built on.

## Wire shape

On a `kind:1` note, NIP-32 self-reporting:

```
["L", "lang"],
["l", "cs", "lang"]
```

Values are BCP-47 (`cs`, `en`, and in principle `en-US`, `sk`, `de`).
An absent pair means **unspecified** — deliberately not "English"
(PR#2451: *"An absent `lang` label means the language is unspecified"*).
A note may carry several `l` tags when its content really is in several
languages; the author chooses, we do not second-guess.

Single-letter `l` is not incidental: NIP-01 line 84 says single-letter
tags are expected to be relay-indexed, and the filter grammar is
`#<single-letter>`, so `{"#l": ["cs"]}` works on an unmodified relay. A
`["lang","cs"]` tag would be unfilterable by design. Language in slot 1
because *"Only the first value in any given tag is indexed."*

## Scope

1. **Backend: authoring.** `post.CreateRequest` (`pkg/v3/modules/post/post.go:302`)
   gains a `Lang string`. `handleCreate` emits the `L`+`l` pair when it
   is non-empty, alongside the existing `t` and `imeta` tags
   (`post.go:569-575` is the emission site). Validate the value: accept
   a syntactically plausible BCP-47 primary subtag, reject junk, and
   normalize case the way a language tag needs (`CS` → `cs`). Do not
   build a full BCP-47 parser.
2. **Backend: ingest, reading both namespaces (spec decision 4).**
   Normalize on read so exactly one representation reaches callers:
   accept `["l","cs","lang"]` and the legacy
   `["l","cs","ISO-639-1"]` (the merged NIP-32 still shows the latter,
   and PR#2451 has not landed). Unknown marks are ignored, and an
   unknown *value* is carried verbatim — an author who writes `la` gets
   `la`, we do not rewrite someone's assertion.
3. **Where the value lives.** Note the truth first: `network.Note`
   (`pkg/v3/network/note.go:10-63`) has **no** generic tag bag —
   `Tags` is t-tags only, and `Raw []byte` is the signed wire JSON
   (persisted as `notes.raw_event`, `schema.sql:32`), from which
   `Anchor` and `Media` are already re-derived on repository reads. Two
   options, and this ticket picks deliberately:
   - **v1 (this ticket):** add a `Lang string` field to `network.Note`,
     populated in `NoteFromEvent` from either mark, re-derived from
     `raw_event` on repository reads exactly like `Anchor`. No schema
     change, survives round-trip, zero migration risk.
   - **Deferred:** a first-class `lang` column via `ensureColumns`
     (`store.go:223`, already used on `notes` at `store.go:124`) if
     query-time filtering on it is ever needed locally. Not needed for
     the label alone; do not add a column to satisfy a hypothetical.
4. **Composer: the language chip (spec decision 3).** A visible control
   in the composer footer defaulting to the current UI language,
   overridable, with an explicit "unspecified" state that emits no tag.
   Persisted per author in `SharedPreferences` (same precedent as ticket
   01's locale store), so the last choice is the next default.
   **No detection.** Automatic language guessing was considered and
   rejected: the honesty rule forbids inventing a signal we are not sure
   of, and the tempting embedding-based detector depends on
   tag-suggestion ticket 02's artifact, which nothing can produce yet.
5. **Reader display.** A compact language affordance on the post card
   (an `EN`/`CS` chip or similar) shown when a language is declared,
   and a "not specified" reading available somewhere unobtrusive. Its
   labels are ARB keys from ticket 01's set, not new literals.
6. **Docs.** `post.create`'s request shape changes, so regenerate
   `pkg/v3/API.md`, `frontend/BACKEND_API.md` and
   `frontend/BACKEND_API.json` (`go run ./cmd/apidocgen ...`), and let
   the freshness tests prove it.

## Acceptance

- A post created with `Lang: "cs"` carries both tags on the wire and
  nothing else changes about its event.
- A post created without a language carries neither tag — verified at
  the event level, not inferred from absence of a log line.
- Ingesting an event with either mark yields the same normalized value;
  ingesting one with `["l","xx","nonsense"]` leaves `Lang` empty and
  the note otherwise intact (no rejection: PR#2451 says relays *"MUST
  NOT reject events that lack a `lang` label or that contain
  unrecognized codes"*).
- The value survives save → read-back from `raw_event` for a note
  fetched from a peer, which is the case a naive implementation loses.
- Round-trip through the relay path preserves the tag byte-for-byte —
  carry-don't-transcode (ADR 0006) means the signed event is never
  re-derived, so this is mostly a regression guard, and it is the guard
  worth having.
- Chip defaults to UI language, override persists, "unspecified" emits
  no tag.
- Full backend suite green; `GOOS=js GOARCH=wasm` build still clean
  (no new deps, and if this ticket adds one, that is a signal to stop
  and reconsider).

## Notes

- `normalizeTags` does *not* apply here — it lowercases and trims topic
  hashtags. A language tag has its own casing rules and must not go
  through topic normalization.
- This ticket must not read or write `e` tags. Editions are ticket 04.
  Bundling them tempts a single test that conflates "declares a
  language" with "is a translation of".

## Completion record

Landed with every acceptance clause pinned by a test:

- **Wire pair** (`lang_test.go`, post module): create with `Lang:
  "cs"` emits both `["L","lang"]` and `["l","cs","lang"]` on the
  signed event (asserted by unmarshalling `Raw`, per the
  event-level clause); create without a language emits neither;
  `CS` normalizes to `cs`; junk ("not a language!") is dropped as
  unspecified and the create still succeeds — the label is
  metadata, not a gate.
- **Ingest** (`network/lang_test.go` + module seam): both
  namespaces read (`lang` and legacy `ISO-639-1`) with one
  normalized representation out; `["l","xx","nonsense"]` leaves
  `Lang` empty with the note otherwise intact (no rejection); `und`
  maps to empty; unknown values carry verbatim.
- **Round-trip from raw_event**: `LangFromNoteRaw` re-derivation at
  the same two repository sites that re-derive `Anchor`
  (`noteFromRow` + community notes), and the relay-path test proves
  the exact serialized tag set survives Alice → Bob through the
  fake network byte-for-byte (carry-don't-transcode guard).
- **Composer chip**: `post_language_provider.dart` (UI-language
  default via the locale resolver, override persisted per author in
  SharedPreferences with the locale preference's own race guard, junk
  rejected by the same regex as the Go `NormalizeLang`); the chip in
  the composer footer cycles cs → en → unspecified → cs; null emits
  no tag. 6 provider tests + 3 widget tests.
- **Reader display**: uppercase chip next to the timestamp on the
  post card when declared (2 widget tests), and the muted
  "no language specified" line on the thread view for the
  unspecified reading.
- **Docs**: `post.create` regenerated in API.md/BACKEND_API.md/json
  (freshness tests green); wasm cross-compile clean (no new deps).
- Suites: backend `./pkg/v3/... ./cmd/hyfae_ffi/...` green; 236
  frontend tests green (225 + 11); analyze at the 10-info baseline.

One incidental fix outside the ticket's scope, recorded here:
`model_artifact_test`'s fresh-clone case started failing once the
derived `static-embedding.hyfm` actually landed in `assets/models/`
(the real asset served where the test assumed absence); it now
serves an explicit null reply to simulate the fresh-clone state
instead of relying on the file being absent.

Deviation from the ticket's scope sketch: the chip cycles the two
shipped languages rather than offering a free-text BCP-47 picker —
the set the app can itself render is the honest set to offer
one-tap, and the provider accepts any valid tag when a wider palette
becomes wanted. ARB keys: composerLanguageLabel,
composerLanguageUnspecified, postLanguageSemantics,
postLanguageNotSpecified (EN+CS; cs flagged for the native-speaker
pass like the ticket-02 list).
