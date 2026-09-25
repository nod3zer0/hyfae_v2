# 06: Moderation sheet

Type: grilling
Status: resolved
Blocked by: 01, 02, 03

The sketched moderation sheet carries report-a-post with a reason picker
(namespace/value/reason per the backend contract). Backend support exists
and is unwired: `moderation.flag` (postId/namespace/value/reason),
`moderation.friendFlags`, `moderation.postLabels` — this is frontend
wiring, not a new capability. The critical scope question first:

❓ **Q1** - **does the sheet include block/mute, or stay report-only**:
no block/mute op exists anywhere (backend included). Options: (a)
report-only now, block/mute as a separate backend+frontend ticket if the
user wants it; (b) add block/mute as part of this effort (spans backend op
+ storage + UI); (c) block/mute is out of scope entirely.

➡️ Recommendation: **(a)** — the sketch's sheet reads as report+reason
only; block is a different mechanism (feed exclusion by author) that
deserves its own decision, and ADR 0022 (baseline moderation) is the
natural home for that discussion if it comes.

## Scope (assuming report-only)

- Moderation sheet per sketch: report a post with namespace/value/reason
  picker, submitted via `moderation.flag`.
- `moderation.friendFlags` / `moderation.postLabels`: render friend flags
  on content (e.g. a small badge when friends have flagged something) —
  the report-picking UX from the sketch's label sheet. Whether both ops
  get UI in this ticket or labels render passively is an in-ticket choice.

## Done when

Reporting a post from the moderation sheet persists via `moderation.flag`,
reason selection works, sheet styled per tokens, `friendFlags`/`postLabels`
either wired or explicitly parked with a note in the map.

## Answer

**Q1 resolved as (a) — report-only.** Proceeded on the ticket's own
recorded recommendation (the sketch board reads "report -> (ataches
label)" / "block -> user -> tag" — report is the label mechanism,
block is a different thing entirely), and block/mute stays where the
recommendation put it: no op exists, so it would span backend+storage+UI
and belongs to its own future decision under ADR 0022 if the user ever
wants it. Recorded as out-of-scope fog on the map, not a ticket.

**Landed (frontend wiring only, per the map's backend-ahead note):**

- `backend_endpoints.dart`: the moderation module's three ops registered
  (flag / postLabels / friendFlags) with the moduleOps pairing — the
  contract conformance test now covers them against the registry
  manifest.
- `ModerationSheet` (`modules/twitter/widgets/moderation_sheet.dart`):
  report a post with a reason picker — namespace grouped (Warnings /
  Notes / Positive, matching ADR 0022's three namespaces), starter
  values from the tracker-reconciliation ticket-14 disposition (spam,
  harassment, misinformation, illegal; missing-source, outdated,
  cw-violence, cw-gore, cw-sexual; well-sourced, good-faith), plus a
  custom-value field because the vocabulary is open (ADR 0010), plus
  optional prose reason. Submit = `moderation.flag`, then invalidate the
  post's labels read so the badge picks up the viewer's own label
  (self-labels are trusted outright server-side).
- `postLabelsProvider` + `PostLabelView`
  (`shared/providers/post_labels_provider.dart`): per-post trusted-labels
  read via `moderation.postLabels`. FutureProvider, not a Notifier —
  nothing to write here; the sheet's flag submission is the
  invalidation trigger.
- Post card (`twitter_post_card.dart`): a passive badge row of trusted
  labels (amber warning / outline neutral / green positive, colored by
  namespace severity), rendered below the post text. Never hides or
  collapses anything — ADR 0022's the-module-never-hides rule carried
  into the UI; the badge informs, the WoT filters. "Report" added to
  the card's options sheet (⋯ menu), above "View raw event".

**friendFlags parked deliberately** (the ticket's done-when allowed
either): its purpose is prompting a trust decision — "your friend was
flagged by someone you trust, consider lowering trust" — which is
rating-UI territory the map keeps out of scope (the untouched-compass
decision). Noted in the map's fog so it's findable, not forgotten.

Verified: analyzer clean (10 pre-existing infos), contract conformance
+ contracts tests pass, debug APK builds.
