# Alias-pair creation in the catalogue

Status: done (2026-11-15).

Owner report: "we are still missing option to create alias tags".

## Cause and fix

`TagAliasSheet` already held a public-declaration form, but hid it
whenever `seedTag` was empty. The catalogue entry therefore never
provided a way to supply the base name. Creation only worked when the
sheet had been opened on one specific tag.

The existing declaration form is now available in catalogue mode too.
An added base-tag field appears only when no seed tag was supplied.
Both fields reuse `rating.declareAlias`; no second protocol, acceptance
mechanism or backend shape was added. Inputs are trimmed, optional `#`
removed and lowercased. An empty name or two identical spellings is
rejected before a write. A completed catalogue creation clears both
inputs; tag-scoped creation keeps its original behavior.

## Verification

`tag_alias_catalogue_create_test.dart` exercises the real lazy sliver:
it scrolls the existing keyed overview to the declaration control,
enters two spellings with different case and asserts the resulting
`{tagA: 'mycology', tagB: 'fungi'}` write. A self-alias rejects with the
existing validation message and no declaration.

Existing `tag_alias_sheet_test.dart`, `tag_subscriptions_test.dart` and
`shared_tag_alias_provider_test.dart` all pass. Targeted static analysis
of the production sheet and test is clean.
