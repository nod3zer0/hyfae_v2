# Retired context-attach surface still registered and sim-reachable

Type: task
Status: open (lands after the 2026-11-29 overnight runs complete)
Owner direction: "context attach is a bit of an issue as that was also
retired. But 1 shouldn't change anything, but careful on what's available."

## Why the runs stand anyway (verified, claims-rep1)

- The three claim posts received exactly **1** `post.attachContext` (grains)
  and **0** `community.vote` check-votes. The suppression result is
  attributed to rating decay, not to the retired check surface.
- 75 `attachContext` acts + 125 `community.vote` (attachment-target) acts
  landed on OTHER posts — pure availability noise the action space offered.

## Measured scope of the retired-but-registered surface

- `pkg/v3/modules/post/post.go:1071` registers `attachContext` (plus
  `detachContext`, `getContext`; kind:30007 ingestion at
  `attachContextFromEvent:1627`).
- `pkg/v3/modules/community` registers **only** `vote`, and the sim's 125
  community votes all target `attachment` — the check-vote surface.
- Frontend still carries wiring: `post_wiki_context_provider.dart`,
  `attachment_vote_row.dart`, `improve_sheet.dart` reference the
  attachment-vote targets.
- The sim's action space is generated from every registered op
  (`pkg/hyfsim/actions.go`), so personas can — and do — use the retired
  surface; cards cannot suppress it.

## Change (after the runs)

1. Decide the surface's fate per the no-backward-compatibility doctrine:
   the owner says retired, so the engine registration, the kind:30007
   ingest path, the community attachment-vote tier, and the three frontend
   surfaces go in the same change.
2. If any part is genuinely live in the product (frontend still wires it),
   that part is NOT retired and stays — verify per surface before deleting.
3. Re-run the claims replicate pair on the cleaned engine if the deletion
   touches the moderation or feed path (it should not: the claims runs'
   measured quantities never consumed the surface).
