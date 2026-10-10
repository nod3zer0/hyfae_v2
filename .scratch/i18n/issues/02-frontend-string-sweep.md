# 02: Full frontend string sweep (EN+CS)

Type: task
Status: open
Blocked by: 01

## Question

Move every user-facing literal in the frontend behind
`AppLocalizations`, in one pass, so no screen ships half-localized.
Spec decision 2 chose the full sweep over incremental-with-a-lint-rule
precisely because a half-localized app is the failure mode worth paying
for.

## Scale, measured — not as a survey reported it

A survey pass gave me "563 literals across 81 files" and named several
files as containing them; `find` says none of those filenames exist
anywhere in `frontend/lib` (community_header, pinned_section,
trust_explorer_tile). Measured directly instead:

- **230 `Text('...')` literals across 43 files.**
- **48 files** contain sentence-looking string literals at all.
- **~22 distinct `${x} <noun>` plural-candidate interpolations**,
  including `'Currently cached: ${cfg.storedPosts} posts'`
  (`lib/modules/settings/storage_settings_screen.dart:105`),
  `${axis.peers} peers`, `${member.attesters} attesters`,
  `${pendingVersions.length} contributors`,
  `${coverage.totalFollows} follows`, `${difference.inHours} hr`.

Re-count at the start of the ticket and record the real number, then
extract against a checklist so "done" is a checked-off set of files
rather than a feeling. The sweep's risk is silent omissions, and the
only defence is a count that goes to zero.

## Scope

1. **Extract every user-facing string.** Text widgets, hint text,
   labels, tooltips, snackbars, dialog bodies and actions,
   `Semantics`/a11y labels, `AppBar.title`, empty-state copy, error
   copy. Grep-driven, file by file.
2. **Convert the plural sites to ICU.** The reason this is not a find
   and replace: CLDR gives Czech `one`/`few`/`many`/`other`
   (`one`: i=1 and v=0; `few`: i=2..4 and v=0; `many`: v!=0) where
   English has `one`/`other`. Each of the ~22 sites becomes a
   `{count, plural, ...}` message with a typed `count` placeholder.
   A `n == 1 ? ... : ...` shortcut passes in English and is wrong in
   every Czech count of 2-4 or of a decimal.
3. **Placeholders get types**, not stringly args —
   `{"placeholders": {"count": {"type": "int"}}}` — so formatting is
   locale-aware and the generated method signature catches a missing
   argument at compile time.
4. **Czech translation pass.** The user is a native speaker; the ticket
   stops at "every key has a cs value", leaving the actual wording to
   them. Do not machine-translate and commit: it puts plausible wrong
   text into a deliverable. What this ticket owes is a key inventory
   with the EN source and a description per key, so translation is a
   review-able table rather than spelunking.
5. **Date/number formatting under the locale** where the widget already
   formats something itself (`DateFormat` via `intl`, or ARB
   placeholder `format` metadata). `timeago` was handled in ticket 01.
6. **The leftover-literal guard.** A test or CI grep that fails on a new
   raw `Text('...')` in `lib/`, with an explicit allowlist only for
   genuinely non-translatable things (logos, protocol identifiers like
   `nostr:`/`naddr`, pubkey fragments, unit glyphs). Without this, the
   sweep silently rots — and the guard is also what proves the sweep
   finished.

## Deliberately not translated

- User content: post bodies, community names, wiki titles, tag names,
  profile display names. These are data and stay byte-identical.
- Protocol identifiers and codes shown to the user (`kind:1`, `#t`,
  relay URLs, hex ids).
- Strings that are only ever log output, not UI.

Splitting the two wrong way is the classic i18n mistake: translating a
tag name breaks the tag.

## Seams (pre-agreed, TDD order)

1. **Completeness check.** The grep/allowlist from scope item 6,
   written *first* and watched fail. This is the acceptance seam for
   the whole ticket; everything else is detail.
2. **Plural correctness, pinned in code.** For the converted sites, a
   test asserting the cs output for counts 1, 2, 5 and 1.5 — i.e. one
   value per CLDR category — and the en output for the same list. This
   is the one place where a mistranslation is a correctness bug rather
   than a style issue, so it gets a test rather than a review.
3. **Spot-render tests** on three representative screens (a feed card,
   the composer, a settings pane) under `cs`, asserting on `find.text`
   for two or three strings each. Not full-screen coverage — a tripwire
   for "delegates are wired but this subtree lost the locale".

## Acceptance

- Scope item 6's guard passes with an empty un-extracted list; the
  recorded starting count and the final count both appear in this file.
- No `${...} posts`-style plural concatenation left in `lib/` (grep
  returns nothing outside the allowlist).
- Plural seam 3 passes with all four Czech categories exercised.
- Every ARB key has both `en` and `cs`; `flutter gen-l10n` clean; no
  key present in one file and missing from the other.
- Full frontend suite green; `flutter analyze` clean.

## Notes

- **Land this as its own jj change and do not interleave it.** It
  touches ~48 files; the memory note about parallel jj sessions
  rewriting the stack exists because that has already bitten here. A
  single self-contained change is also the only version that can be
  reverted if the extraction turns out wrong.
- Keys are named after meaning, not after the widget that shows them
  (`feedEmptyState`, not `text3`).
- When a sentence is assembled from fragments (`"Showing " + n +
  " of " + m`), collapse it into one message. Fragment-level keys are
  untranslatable into Czech, where case and word order change with the
  numbers involved.
