# 01: Edit-as-new-edition entry point

Status: resolved

## What to build

The "edit a post" UX: the options sheet gains an "Edit" row on the
author's own posts, opening the composer prefilled with the displayed
edition's text/tags/media **in the same language**, publishing an
ordinary edition (`post.create` + `translateOf`) — and the group's
display rule learns that the author's newest same-language edition is
the correction the reader should see.

Spec: `.scratch/post-lifecycle/spec.md` (D1).

## Scope

1. **Composer prefill (edit mode)**: `TwitterComposeScreen` gains an
   `editOf` parameter (sibling of `translateOf`): prefills content,
   tags, media, and the source's OWN language (the one rule that
   differs from translate-prefill, which flips language via
   `nextComposerLanguage`). Submit is unchanged — the existing
   `post.create` path with `translateOf: editOf.id` and the prefilled
   lang. The multi-tab "add translation" flow stays available inside
   the edit session (an edit that also adds a language is fine).
2. **Card entry point**: `_showPostOptionsSheet`
   (twitter_post_card.dart:1044) gains "Edit" beside "Translate this"
   in the `isOwn` branch — icon `Icons.edit_outlined`, prefills from
   `_displayPost` (the edition the viewer is reading is what gets
   corrected).
3. **Correction rule (the honesty-critical half)**:
   `pickDisplayEdition` (edition_display.dart) picks, per locale rung,
   the **newest** member instead of the earliest. Exact-tag rung:
   newest member whose lang equals the viewer's tag; primary-subtag
   rung: newest member matching the primary; no-rung fallback (viewer
   reads a language the group lacks / monolingual groups): newest
   member overall (the author's latest correction of the original
   language). The switcher keeps manual override above the ladder, so
   a reader who deliberately picked the original keeps it.
   NOTE: "newest overall" changes the no-locale fallback for
   monolingual groups with multiple same-language members (which could
   not exist before this ticket — same-language siblings were noise).
4. **Feed order untouched**: an edit is a new note; it re-appears at
   the top of chronological surfaces (correct — it IS a new
   publication; the group card shows it with merged counters).
5. Strings EN+CS (edit row label), both arbs, gen-l10n clean.

## Acceptance

- Tapping Edit on own post opens the composer with the post's text,
  tags, and language prefilled (NOT the flipped language).
- Publishing produces a second note in the same edition group (wire:
  `translateOf` set, same `l`-lang) and the feed regroups into one
  card.
- After an edit, a cold feed render shows the edited text (newest
  member wins the locale rung) with the group's merged counters.
- A reader who picked a specific edition via the switcher keeps their
  pick across rebuilds (manual override still wins).
- "Translate this" still flips the language (regression guard on the
  pre-existing behavior).

## Tests

- `pickDisplayEdition`: newest-wins per rung (same-lang correction
  beats older member; locale rung still preferred over no-rung
  fallback; unspecified-lang members still never match locale rungs).
- Composer: editOf prefill keeps language (contrast test with
  translateOf flip), submit sends `translateOf` + lang.
- Widget test: options sheet shows Edit only on own posts; tapping it
  opens the composer prefilled.

## Comments

Resolved. The composer gained `editOf` (sibling of `translateOf`):
same prefill path (text, tags, `translateOf` pinned to the source id)
except the tab language keeps the source's OWN language — the one
sanctioned same-language edition — and no session-language rewrite
(an edit session must not change the author's stored default either).
The submit loop seeds `previousId` from `editOf` so the correction
chains into the source's edition group via the existing
`post.create` + `resolveEdition` path — no backend change.
`pickDisplayEdition` (edition_display.dart) now prefers the NEWEST
member within each rung (exact locale, primary-subtag, and the
no-rung fallback): a same-language edition is a correction and the
reader should see it. Two existing tests asserted the old
earliest-wins fallback and were updated to the new rule (the change
is the ticket's point, not drift); five new tests pin the rungs
(correction beats older member, locale rung still wins over newer
no-rung member, subtag rung, no-rung newest, ingestion-order
independence). The options sheet (twitter_post_card.dart) offers
"Edit" (Icons.edit_outlined, l10n postOptionsEdit EN+CS) on own posts
only, above "Translate this post".
Test-harness note: the options-sheet own-post test warms
identityProvider via container.listen before opening the sheet — the
provider builds lazily and this bare test tree has no shell watching
it (in the app, the app shell does), so without warming it the sheet
reads a still-loading value and isOwn is false. No existing test had
asserted row-presence on own posts, so this timing was never pinned
before.
Suites: 364 frontend tests green (+7), analyze at the 8-info
baseline, gen-l10n clean, both arbs JSON-validated.
