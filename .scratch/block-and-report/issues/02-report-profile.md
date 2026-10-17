# 02: Report-profile (NIP-32 person labels)

Status: resolved

## Comments (implementation log)

## What to build

`moderation.flagPerson {pubkey, namespace, value, reason}`: the
social verdict on a person — a kind:1985 label whose target is a `p`
tag (profile label, NIP-32's own form), surfaced through the same
trust-weighted machinery as post labels.

Spec: `.scratch/block-and-report/spec.md` (B1 flag tier, B3 surface).

## Scope

### Backend

1. **labels package**: `BuildForProfile(pubkey, subjectPubkey,
   namespace, value, reason, createdAt)` — the p-tag variant of
   Build. `Parse` gains a `TargetPubkey` field (p branch); a label
   carrying both e and p is the poster's ambiguity, resolved as
   post-target-wins (recorded in the field doc).
2. **Storage**: `person_labels` table (NOT a post_id column reuse —
   post_labels has post_id NOT NULL): `(subject_pubkey, labeler,
   namespace, value, reason, created_at)`, PK (subject_pubkey,
   labeler, namespace, value), mirroring post_labels' shape and
   its no-FK backfill reasoning. Repository: labeler-indexed read
   for the trusted-surfacing query.
3. **Op** `moderation.flagPerson`: validates namespace (closed
   set), signs, publishes, saves. And the read side
   `moderation.personFlags {pubkey}`: trusted/untrusted split the
   friendFlags shape (a trusted labeler's person-flags about the
   subject surface; the viewer's own flags included).
4. **Ingest**: the existing kind:1985 subscription's Parse already
   sees person labels once Parse grows the p branch — route
   p-targeted labels into person_labels (e-targeted unchanged).
5. **Manifest regen.**

### Frontend

6. `BackendEndpoints` constants + moduleOps + manifest.
7. Profile screen: "Report" entry (the person variant of the
   ModerationSheet — the sheet's constructor takes a subject
   pubkey; the value list is the same three-namespace open set).
   The person's flags surface on the profile (trust-weighted,
   the postLabels display pattern).
8. l10n EN+CS.

## Acceptance

- `flagPerson` publishes a kind:1985 with `["p", subject]` + L/l
  tags, stores a person_labels row.
- Ingest of someone else's p-targeted 1985 stores the row (same
  trust surfacing as post labels — everything ingested, the VIEW
  applies trust).
- `personFlags` returns the trusted/untrusted split for a subject.
- Post labels entirely unchanged (an e-targeted 1985 never lands in
  person_labels and vice versa).

## Tests

- Go: build/parse p-shape round trip, both-targets ambiguity rule,
  op contract, ingest routing (p vs e), personFlags read,
  namespace validation.
- Dart: profile report entry opens the person sheet, submit sends
  flagPerson, the person's flag surface renders.


- Implementation notes / deviations from the ticket text:

  - labels.Parse resolves a both-targets (e + p) label as
    post-target-wins by clearing the p target when an e tag is seen
    (last-wins loop order), so exactly one branch of the ingest
    routing ever fires per event. Recorded in the Parse doc comment
    as the ticket asked.
  - person_labels lives beside post_labels in schema.sql and its
    queries in queries/person_labels.sql (a new file, following the
    one-file-per-concern convention the mutes ticket started); the
    repository methods (SavePersonLabel/ListPersonLabels) sit on
    NoteRepository beside SaveLabel — the same store owns all label
    storage, no new repo type.
  - personFlags carries NO tally tiers (unlike postLabels): the
    tally's acting effects (blur/hide/detach) are post render
    concerns; a person label surfaces as a badge for the reader to
    weigh. Recorded in PersonFlagsResponse's doc.
  - No self-label rule in flagPerson (unlike flag): the poster
    self-label exemption is about own-content values (nsfw/spoiler)
    and off-topic-for-the-author; neither applies to a person
    target. Flagging yourself is a public self-description, harmless
    and weighted like any other label — documented in the handler.
  - The person sheet (ModerationSheet with subjectPubkey) filters
    the vocabulary to person-meaningful values: no off-topic (a
    post's feed placement), no nsfw/cw-* (content warnings describe
    content, not a person). The tag-block section is post-only.
  - The profile's flag surface renders the TRUSTED side only (the
    post card badge row's rule): a stranger's report about a person
    never surfaces.

- KNOWN DEVIATION (spec sentence, review round both axes): the
  spec's "What this is not" says a muted person's labels about you
  "never see them rendered - muted-labeler filtering rides the same
  table" — no label read implements this (handlePostLabels,
  handlePersonFlags do not consult the mute set). Neither ticket
  scoped it, and the practical window is narrow (a muted stranger
  is untrusted anyway; the gap needs a muted person the viewer also
  trusts). Recorded here rather than half-built: it needs a
  decision (filter at the read ops, or one shared helper both
  reads run) and belongs to a follow-up ticket if the user wants
  the spec sentence honored.

- Review round (spec axis APPROVE, standards axis FIX-FIRST,
  mechanical): dart format applied to the four touched frontend
  files; the two p-shape tests moved from moderation's
  person_label_test.go to pkg/v3/labels/labels_test.go where their
  Build/Parse siblings live (renamed TestProfileBuildParseRoundTrip
  / TestBothTargetsResolveAsPost to match the package's unprefixed
  convention); person_label.go's file-header comment moved off the
  package clause (godoc concatenated it into moderation's package
  doc) onto the first declaration; the ingest now parses each
  kind:1985 once and routes on the parsed label (was: two parses
  per event, one per adapter); ingestedPersonLabel builds on
  personLabelFromEvent so one field mapping exists (was: a
  re-implementation).

- Tests: 2 Go in pkg/v3/labels (profile round trip, both-targets
  rule - moved there by the standards review), 4 Go in moderation
  (op contract, wire shape p-tag-no-e, ingest routing p-vs-e with
  both tables read back, foreign ingest + no-target no-op), 3 Dart
  (report row opens the person sheet and submits flagPerson with
  the subject pubkey, own profile has no report row, trusted
  labels render and untrusted never do).

**Review round 3 (post-feature)**: one fix. handleFlagPerson now
normalizes its pubkey through normalizeMuteKey (npub tolerance,
mute's accept-both idiom) — before, a pasted npub silently became a
p tag that would never match a hex-keyed profile (the review's
symmetry finding: the sibling person-keyed op in the same module
normalizes, this one didn't). The report sheet's intro also stopped
addressing the subject by their 63-char npub: the button resolves
the profile's display name through the same ProfileService.get the
identity header renders from, falling back to the short pubkey the
header falls back to.
