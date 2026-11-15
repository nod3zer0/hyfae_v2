# 02: Flag vocabulary cleanup — the "weird" author options

Type: task
Status: done (2026-11-15).

## What shipped

Removed the rating-axis entries from the moderation (report) sheet's
starter vocabulary (`_starterVocabulary` in
`lib/modules/twitter/widgets/moderation_sheet.dart`):

- `missing-source`, `outdated` (Notes group).
- The whole Positive/appreciation group: `well-sourced`, `good-faith`.

The remaining starter list is the actual report taxonomy: spam,
harassment, misinformation, illegal (warnings) + off-topic/<tag>, nsfw,
the CW set (notes). Wire values are untouched — the vocabulary is open
and the removed values stay valid on the wire, reachable through the
wiki/check surfaces where they carry real semantics; this is a UI
grouping fix, not a vocabulary ban.

## Verification

- No frontend test referenced the removed options
  (`grep missing-source|well-sourced|good-faith test/` → no hits).
- `dart analyze` clean on the sheet.
- The removed l10n strings remain defined (still valid on the wire and
  used by the wiki surfaces); nothing renders them from the report
  sheet anymore.
