# 01: CW picker shaped like tag blocking

Type: task
Status: done (2026-11-15).

## Shipped

A dedicated `ContentWarningPicker` replaces generic CW entries in the
moderation sheet. Seeing a CW label is the local fact it should be:
`moderation.cwCategories` counts annotation `cw-*` values actually held
on this node, most frequent first and bounded for the picker. The SQL
read is an optional narrow capability (`ListLabelValueCounts`), not a
widening of every NoteRepository double.

The UI pins violence, gore and sexual categories (the honest cold
state), supplements them with up to eight deduplicated names, and opens
an actual **Add custom warning** field. Category creation and the prose
reason are separate controls. `normalizeCwCategory` trims, lowercases,
spaces→dashes, and avoids a duplicated `cw-` prefix. Trying to add an
existing category silently selects it; the same category can never
render twice.

## Wire and semantics

`post.create` is not involved. A CW choice submits the ordinary
`moderation.flag` annotation with value `cw-<normalized category>`;
`reason` stays independent. The report button accepts a CW category as
the complete selection (the previous `_selected`-only enablement was
another part of the reported bug). CW-only submission does not trip the
off-topic check. Choosing a generic reason clears CW state, choosing CW
clears the generic reason, and a CW cannot target the author.

Seen-category `value`/`count` stays local data, not a global registry or
a truth tally. The existing per-viewer blur gate uses the same
category spelling unchanged. No migration or new event kind was added.

## Verification

- Backend `TestModeration_CwCategoriesReadsHeldCustomWarnings`: two
  different flaggers of one category feed the local count and ordering;
  unrelated values do not crowd into the CW list.
- Backend `modules/moderation` suite under `-race`: passes.
- `cw_picker_test.dart`: a cold-node custom "Alien Sightings" produces
  exactly `annotation:cw-alien-sightings`; its prose reason stays
  separate. An existing category is selected without duplication.
- Existing media-flag, post-moderation and person-report suites pass.
- `apic_docgen` and ops-manifest tests pass after adding the read.
