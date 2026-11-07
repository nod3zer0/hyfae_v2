# 01: Media flags vertical — x-target labels, storage, ops, render, report sheet

Type: task
Status: resolved 2026-11-07
Blocked by: (none — spec confirmed by the user)

Implements `.scratch/media-flags/spec.md` ticket 1: the whole
flags vertical without the automation layer (ticket 02).

## Backend

### Labels (pkg/v3/labels)

- `BuildForMedia(labeler, sha256, namespace, value, reason,
  createdAt)`: the x-tag variant — same L/l pair, same closed
  namespaces, same open vocabulary; the target tag is
  `{"x", sha256}` (imeta's own hash field name, NIP-92).
- `Parse`: the x branch. The both-targets rule becomes three-way
  last-wins: a later `e` clears `p` and `x`; a later `p` clears `x`;
  a later `x` clears `p` — exactly one ingest branch ever fires per
  event, one event is one label about one target. Extend
  `Label` with `TargetSHA256 string` (empty for event/person
  labels). Both tag orders (and the three-way orders) pinned in
  tests, the person-label tests' own pattern.

### Storage (repository/sql)

- `media_labels` table beside `post_labels`/`person_labels`:
  `sha256` (the target hash), `labeler_pubkey`, `namespace`,
  `value`, `reason`, `created_at`; PK
  `(sha256, labeler_pubkey, namespace, value)`; labeler index. Same
  latest-per-key upsert with the created_at stale-replay guard, same
  no-FK backfill reasoning as both siblings (the hash is not a
  notes row; it is a different thing being labelled).
- `SaveMediaLabel` / `ListMediaLabels(sha256)` on NoteRepository
  beside SaveLabel/SavePersonLabel — one store owns all label
  storage.

### Ops (moderation)

- `moderation.flagMedia`: handleFlag's media-targeted sibling —
  same validation order, sha256 required and hex-shaped (64 hex
  chars), npub-style tolerance N/A (a hash is not a key), same
  publish-failure → `Published:false` contract. No self-label rule
  (the same reasoning as flagPerson: own-content exemptions are
  about the poster's own posts, not about an object anyone may
  share).
- `moderation.mediaFlags`: the trusted/untrusted split,
  handlePersonFlags' shape: own labels trusted outright, per-labeler
  engine.GetScore, split at flagThreshold. NO tally tiers — the
  block-and-report round-2 decision (a media verdict is a badge /
  render signal the reader weighs, not a tier).

### Ingest

- The existing kind:1985 subscription routes on the parsed label:
  x-targeted → media_labels, p-targeted → person_labels, e-targeted
  → post_labels, all through the same single-parse routing
  (moderation.go's current shape, one more branch).

## Frontend

- The report sheet's three-checkbox flow: `...` → report shows
  **[ ] author [ ] post [ ] media**; one submit files any
  combination, one kind:1985 event per checked target (three ops
  or one op per target — the wire form is one event per target
  either way). Deliberately different from the ratings round's
  one-tap-one-verdict rule: a moderation act may object to person,
  post, and image at once.
- Multi-attachment picking: when "media" is checked and the post
  carries >1 imeta attachment, the sheet expands to per-attachment
  thumbnail checkboxes (the targets are picked, not assumed).
  Single-attachment posts flag that attachment directly.
- Media vocabulary: cw-\*, nsfw, spam — no off-topic (feed
  placement), no appreciation (ratings backlog's slider).
- Per-attachment render: the post card consults `mediaFlags` per
  hash; a trusted cw/nsfw flag blurs just that attachment with the
  cw chip, even inside an otherwise fine post. Trusted-side-only
  rendering, the person-badge rule (a stranger's flag never
  surfaces).

## Acceptance

- flagMedia on a hash: kind:1985 on the wire with an x tag and no
  e/p tags (RecordingNet); media_labels row; mediaFlags reads back
  the own label as trusted.
- Foreign ingest of an x-targeted label lands untrusted; both-
  targets resolution fires exactly one branch in every tag order.
- Report sheet with all three boxes checked sends three separate
  label events (or three ops), each independently ingested.
- A trusted cw flag blurs only the flagged attachment; an
  untrusted one renders nothing.

## Tests

- Go: BuildForMedia/Parse round trip + three-way tag orders;
  flagMedia op contract (loud rejections: empty hash, non-hex
  hash, bad namespace, empty value) + wire shape; ingest routing
  x-vs-p-vs-e with all three tables read back; mediaFlags trust
  split.
- Dart: the three-checkbox sheet (each combination, per-
  attachment picking on a two-attachment post, single-attachment
  direct), per-attachment blur on a trusted flag, untrusted never
  renders.

## Out of scope (ticket 02)

Automation: trusted-flag tag-feed exclusion (spam/off-topic),
suggested-tag surfacing. The storage shape already carries what
ticket 02 needs (the value holds the tag; the namespace decides
the effect).

## Resolution (2026-11-07)

Implemented the complete flags vertical:

- NIP-32 `x` targets, `BuildForMedia`, and three-way last-target-wins
  parsing across every `e`/`p`/`x` ordering.
- Orphan-tolerant `media_labels` SQL storage with the latest-per-key
  stale-replay guard, ingest routing, `moderation.flagMedia`, and the
  trusted/untrusted `moderation.mediaFlags` read.
- One report operation per checked author/post/media target, explicit
  per-attachment picking for multi-media posts, direct targeting of a
  single attachment, and a shared-reason vocabulary restricted to the
  intersection valid for every selected target.
- Per-hash trusted `nsfw`/`cw-*` warning rendering with reveal state
  isolated from prose and sibling attachments. Untrusted rows have no
  acting effect.
- English and Czech copy, regenerated API contracts, and an updated ERD.

Verification:

- `go -C backend test -tags sqlite_fts5 ./pkg/v3/...` passed, including
  generated API/ERD freshness checks.
- `flutter test test/media_flags_test.dart` passed all 10 tests: all
  seven nonempty target combinations, multi-attachment selection, and
  the trusted/untrusted per-attachment cases.
- Focused `flutter analyze` over every edited Dart source and the new
  tests reported no issues.
- The complete `flutter test` suite passed all 755 tests.

Rendered appearance, responsive layout, accessibility presentation, and
tap-target geometry were not measured. Widget tests and the browser-free
theme/design guards are not visual review.
