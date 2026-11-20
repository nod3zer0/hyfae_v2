# 17: Shared base flag vocabulary — "AI" added

Type: task
Status: landed - the ai-generated base flag is in the shared vocabulary (ticket 17, 2026-11-19); the frontend chip + vocabulary sweep rode the moderation batch.
Design: owner direction 2026-11-18 ("shared base flags so hyfae users have
common vocabulary, although still can create custom flags; one of the labels
that comes to mind is AI").

## Decision

The shared vocabulary mechanism already exists and stays: the moderation
sheet's starter list (`_starterVocabulary` in
`lib/modules/twitter/widgets/moderation_sheet.dart`) is the base set shipped
identically to every Hyfae user — common vocabulary by distribution, not by
registry. Custom values remain open (`_customValueController`, ADR 0010
accept-and-normalise); seen-value lists (cw picker) stay local facts.

- **New base value**: `annotation:ai-generated`, human label
  "AI-generated" (cs "Generováno AI") — marks AI-generated content.
- **Effect**: badge-only by default — `effectFor`'s default branch, no
  backend change; with the per-value effect preferences (ticket 14) a
  viewer may later tune it.
- **Targets**: post + media attachments allowed (AI imagery is the common
  case); person targets disallowed (the label is about content, not a
  person) — `_reasonAllowed` updated both ways.

## Verification

- Widget test `base_flag_vocabulary_test.dart`: the AI chip renders in the
  Notes group; selecting + submitting sends `moderation.flag` with
  namespace `annotation`, value `ai-generated`; the custom-value field is
  still present (custom flags remain).
- `dart analyze` clean; existing moderation sheet suites pass.
- Backend untouched: open vocabulary already accepts the value; media
  automation acts only on spam/off-topic.
