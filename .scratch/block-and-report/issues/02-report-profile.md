# 02: Report-profile (NIP-32 person labels)

Status: open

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
