# 02: Community tags — public, trust-evaluated, distinct

Type: task
Status: resolved 2026-11-07
Blocked by: (none)

Implements `.scratch/transparency-and-confidence/spec.md`
ticket 2: tags added by the community, evaluated by every reader's
trust like every other verdict, visually distinct from the
author's own.

## Backend

- **The label form**: a community tag is a kind:1985 label on the
  POST target (e-tag) whose namespace is `annotation` and whose
  value is the tag itself (`tag/<name>` value form — the value
  convention recorded in the spec; exactly the media-flags
  suggest/<tag> grammar's post-target sibling). labels.Build
  already builds e-targeted labels; the convention is the value
  string, no new Build variant needed unless the implementation
  finds one cleaner (record the choice).
- **The write op**: `moderation.tagPost` (handleFlag's shape —
  same validation order, same publish-failure → Published:false)
  with the self-tag rule QUESTION recorded below.
- **The read op**: `post.communityTags(postId)` — or the community
  tags fold into the existing tag attach path: attachTags merges
  the author's stored set; community tags join through the label
  read (postLabels' trusted-side machinery: own trusted outright,
  per-labeler engine.GetScore, flagThreshold) and are returned
  SEPARATELY from the author's tags (never merged into one list —
  the distinct rendering is the requirement; the wire shape keeps
  `tags` (author's) and adds `communityTags` (each with its
  strongest trusted contributor's pubkey for provenance).
- Read-time merge in the feed/list paths rides attachTagsToAll —
  one batched label read for the page (the N+1 lesson from the
  review round applies here too).

## Frontend

- Distinct rendering: community tag chips in a different color
  (the existing TagChip gains a variant — the author's tags
  unchanged); provenance on tap ("added by X" — the labeler the
  reader trusts most among that tag's adders; display name via
  the ProfileService.get read, short-pubkey fallback).
- Below-threshold: never rendered (the standing
  untrusted-never-renders rule).
- The add flow: a "suggest a tag" entry on the post's ... menu
  (the report sheet's neighborhood) — one tag input, submits
  tagPost.
- Tag feeds: a community tag is NOT a feed-placement tag for the
  reader (querying #x matches the author's tags only — placement
  is the author's claim, per the tag-dispute machinery's stance);
  this boundary is the recorded decision, revisit only if the
  user asks.

## Open question recorded for the user

- Self-tagging: may the post's AUTHOR use tagPost on their own
  post (it would be redundant with authoring) and may anyone tag
  their OWN claim (no self-label rule exists for flagPerson —
  recorded rationale there was own-content exemptions)? My
  recommendation: no special rule either way — the author's own
  tagPost is noise (they can just edit the post's tags), and a
  stranger's self-interested tagging is handled by trust like any
  other label. Record the call in the ticket when implementing.

## Acceptance

- tagPost by a trusted friend: the post renders the community tag
  in the distinct color with the friend as provenance; the same
  post through a stranger's engine (untrusted labeler) renders
  nothing.
- The author's own tags never change and always render
  identically to today.
- Feed reads stay one batched label query per page (no per-note
  label reads).

## Tests

- Go: tagPost op contract + wire shape (kind:1985, e-target,
  annotation namespace, tag/<name> value); the communityTags read
  with the trust split (own/trusted/untrusted labelers); the
  feed-path merge rides attachTagsToAll; author's tags
  uncontaminated.
- Dart: distinct-colored chip with provenance on tap; untrusted
  never renders; the ... menu add flow submits and the chip
  appears after refresh.

## Out of scope

- Tag-repair/tag-alias interplay beyond rendering (the existing
  machinery stands); the confidence pack (ticket 03).

## Resolution

- `moderation.tagPost` normalizes its input and delegates to the
  ordinary flag path, preserving kind:1985 e-targeted labels,
  `annotation:tag/<name>`, validation, signing, and publish-failure
  semantics. No new labels.Build variant was needed.
- Community tags ride the existing feed and `post.get` engagement
  rows as `communityTags: [{tag, addedBy}]` instead of a new read op.
  One `ListLabelsForPosts` call reads the whole engagement page; there
  are no per-note label reads. A repository batch test and a two-post
  integration counter cover the read shape and batching.
- Application uses the current fused-evidence `labelContribution` and
  `appliesTally` machinery, not the ticket's older raw-trust threshold
  wording. The strongest contributing labeler supplies provenance.
  Labels that do not apply are absent. Author-owned `Note.Tags` and
  feed-placement matching are unchanged.
- Self-tagging has no special rule: an author's proposal is redundant
  but harmless, and every other proposal is evaluated by viewer trust.
- Flutter keeps community and author tags as separate model fields.
  `TagChip(community: true)` selects the community variant; tapping a
  chip resolves the contributor with `ProfileService.get` and falls
  back to a short pubkey. The overflow-menu dialog submits one
  normalized tag and invokes the host's normal post/feed refresh.
- SQLC bindings, localization output, API documentation, and the
  frontend operation manifest were regenerated.

## Verification

- Focused Flutter analyzer: no issues.
- Focused community Flutter suite plus backend contract conformance:
  5 tests passed.
- Focused Go repository, moderation, and post suites with
  `-tags sqlite_fts5`: passed.
- Complete `go test -tags sqlite_fts5 ./pkg/v3/...`: passed,
  including generated-documentation freshness.
- Complete Flutter suite: +760, all tests passed, including contract
  and design guards.
- Logs: `$CLAUDE_JOB_DIR/tmp/community-tags-backend-full.log` and
  `$CLAUDE_JOB_DIR/tmp/community-tags-flutter-full.log`.
- Browser/rendered visual review was not run. Rendered appearance,
  visual contrast, accessibility presentation, responsive/overflow
  behavior, canvas behavior, and target-size geometry remain
  unmeasured. Widget and token tests are not visual review.
