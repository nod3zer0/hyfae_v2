# 03: Feed content open questions from the error report

Status: resolved
Type: task

## Body

Two ambiguous statements in the user's report that needed
disambiguation before acting:

1. "articles are shown in twitter feed"
2. (implicitly) whether the wiki teaser rail should exist at all

## Answer

Measured, not guessed: all 14 `wiki_revisions` rows in the live DB are
FFI test fixtures (`ffi-group-a-article`, `merge-inbox-basics`,
`self-merge-loop`, `test`) authored by test identities — not firehose
spam, not a regression. The wiki teaser rail (ui-rework ticket 03,
`wiki.trending` -> `_wikiTeasersSliver`) is by-design and rendering
exactly what the DB holds: test junk. Two mutually consistent
explanations, both fixed by data hygiene rather than code:

- The DB is full of test fixtures from earlier FFI runs; the same purge
  pass as ticket 01 (which removes kind:1 spam) leaves wiki test
  revisions in place. **Recommendation: clear the test wiki data too**
  (manual, one-off: `DELETE FROM wiki_revisions WHERE ...` on the test
  d_tags, or reset the DB).
- If the user means "I don't want articles in my feed at all", that
  is a product decision on ui-rework ticket 03's design, not a bug —
  needs the user's word before the teaser rail is removed.

**Open question for the user (recorded, not blocking):** do you want
(a) test data purged and the teaser rail kept as designed, or (b) the
teaser rail removed from the All feed?

Also closed here: the 8821 kind "collision" (dm rumor kind vs wiki
merge-response kind) is explicitly allowed by ADR 0023's registry rule
— sealed kinds need uniqueness only among sealed kinds; dm's 8821 is
only ever inside gift wraps (kind 1059 on the wire), wiki's 8821 is
public. No code change.

## Comments

- The wiki purge was NOT auto-run: the 14 test revisions are plausibly
  data the user still wants visible in the wiki app for development.
  Deleting content is irreversible; the recommendation is recorded
  instead.
