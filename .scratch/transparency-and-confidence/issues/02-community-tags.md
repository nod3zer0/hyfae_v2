# 02: Community tags — public, trust-evaluated, distinct

Type: task
Status: open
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
