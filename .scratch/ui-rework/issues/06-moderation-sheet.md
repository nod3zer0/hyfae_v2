# 06: Moderation sheet

Type: grilling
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
