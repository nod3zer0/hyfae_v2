# 02: Media-flag automation — trusted flags act by namespace

Type: task
Status: resolved 2026-11-07
Blocked by: 01 (the flag store, ops, and ingest must exist first)

Implements `.scratch/media-flags/spec.md` ticket 2: the automation
layer — the part that makes media flags "powerful," riding on
ticket 01's flag store. The namespace decides the acting effect;
only TRUSTED flags act (untrusted flags render as badges, never
gate — the standing rule from block-and-report).

## Feed exclusion (spam / off-topic)

- Posts carrying an attachment whose hash carries a trusted
  spam or off-topic flag are excluded from TAG FEEDS only
  (ListByTag / ListByAuthorAndTag): the meme-spam-floods-a-tag
  case. The author's profile (ListByAuthor) and deliberately-
  opened threads (ListByRoot) still render — the same
  deliberately-open principle every other verdict follows
  (mute's own recorded deviations are the precedent map).
- Read-layer filtering in the repository, notes' excludeMuted
  shape: rows stay stored, reads skip them; the join/batch shape
  avoids the per-note N+1 the review round flagged on excludeMuted
  (batch the hash lookups for the feed's attachments — one query
  per read, not per note).
- Which tags the exclusion applies to: a trusted off-topic/<tag>
  value excludes the post from THAT tag's feed only (off-topic
  names the feed it doesn't belong in); spam excludes from all
  tag feeds.

## Suggested tags (community tag repair)

- A trusted label whose value names a tag (the value form ticket
  01's spec left to this pass: the convention is `suggest/<tag>`
  inside the annotation namespace — a repair suggestion, not a
  content warning) surfaces the suggested tag on posts carrying
  the hash, the tag-repair sheet's existing flow: the reader sees
  "community suggests #go" and applies it with one tap (the
  tag-repair machinery owns the apply; this ticket only feeds it
  candidates).
- Render-only, trusted-side-only; never auto-applies a tag to
  someone's post (the author's tags are the author's — the
  community proposes, the holder of the feed decides).

## Explicitly not in this ticket

- Auto-mute of sharers: punishing people from object verdicts is
  the trust-laundering problem in reverse (spec's recorded
  decision).
- Save-time gates: no hash is refused storage.
- Tally tiers: no blur/hide/detach tier machinery (the spec's
  no-tiers decision, standing).

## Acceptance

- A trusted spam flag on a hash: posts carrying it vanish from
  tag feeds, stay on the author's profile and in opened threads;
  unmuting-style reversal = unflagging (the label store's own
  latest-wins).
- A trusted off-topic/golang flag excludes only from the #golang
  feed; the same post stays in #go.
- A trusted suggest/go annotation on a hash: the tag-repair
  surface offers #go on posts carrying the hash; nothing is
  applied without the reader's tap.

## Tests

- Go: tag-feed exclusion (held-not-deleted, per-tag scoping for
  off-topic, ListByAuthor/ListByRoot unfiltered), trust split
  gates the automation (untrusted flag never excludes), batched
  hash lookup (no N+1 — assert one query shape or count via the
  test store), suggest-tag read op.
- Dart: feed exclusion visible end-to-end through post.feed;
  the tag-repair suggestion row appears for trusted suggest tags
  only.

## Status note (2026-10-19)

ADR 0030 landed the engine's per-viewer effect seam (post resolves
moderation.FeedEffects; hide/blur/detach honored per viewer's trust,
pre-cap, All branch included). This ticket narrows to what that did
not cover: the media-hash dimension (flags on hash: posts), the
suggest-tag read surface, and the Dart rows. One divergence to settle
here, not silently: ADR 0030's hide set (spam, nsfw) is viewer-global
— hidden from *every* feed, not only tag feeds — because reach decay
needs to bite the home timeline too; per-tag exclusion is
deliberately off-topic's lever alone. If the hash automation wants
tag-scoped spam exclusion, that is a new effect value, not a change
to hide.

## Cross-reference (2026-10-25, subjective-logic ticket 05)

"Trusted flag" is no longer a 0.1-P trust floor per flagger (the old
`flagThreshold`): the tally is fused evidence per (post, value) —
each flag discounted by the reader's trust opinion of the flagger and
count-fused across flaggers — and the automation fires when the fused
opinion's P passes the apply cut (0.6), the prompt at 0.55. See
`.scratch/subjective-logic/issues/05-flag-fusion-and-tier-retune.md`.
Reader-facing rule this ticket relies on is unchanged: untrusted
flags never exclude. The trust-aware "one strong trust carries a lone
flag" anchor is the 0.9 override (exactly the apply cut) now.

## Resolution (2026-11-07)

- The exclusion seam is post feed assembly rather than repository
  exclusion: ordinary rows remain held and deliberately opened notes are
  unchanged. Tag feeds and tagged author shelves apply fused media spam and
  off-topic effects; untagged All feeds and shelves do not. Any/all tag-set
  matching counts detached memberships without changing its existing rules.
- One `ListMediaLabelsForHashes` batch covers every distinct attachment hash
  in a feed pass. Media tallies reuse the current fused-evidence contribution
  and apply threshold; there is no post-author exemption for hash targets.
- `moderation.mediaTagSuggestions` returns only applied
  `annotation:suggest/<tag>` candidates. Accepting a candidate publishes the
  reader's own ordinary e-targeted `annotation:suggest/<tag>` label through
  `moderation.flag`; it does not edit the author's stored tags. Manually
  entered repair claims retain `rating.dispute` unchanged.
- Verified with `go test -tags sqlite_fts5 ./pkg/v3/...` and `flutter test`
  (all 757 tests). Focused analyzer checks reported no issues. API documents,
  the operation manifest, localizations, and sqlc bindings were regenerated;
  the raw `json_each` batch required no generated binding.
- Browser/render gates were unavailable. Rendered appearance, visual
  contrast, accessibility presentation, responsive/overflow behavior, and
  target-size geometry remain unmeasured; widget and token checks are not a
  substitute for that review.
