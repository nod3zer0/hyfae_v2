# 10: Compose-time translations

Status: in progress

## Problem

Ticket 06 shipped "Translate this" in the post options sheet: publish
the original first, then open its options, tap translate, get a
composer prefilled with the source text, publish again. The user's
verdict: "the translate is clunky. Like you should be able to add
translations right when creating the post." Two publishes, two round
trips, and a mode switch in between — the author knows at compose time
that the post is multilingual.

## Decision (product owner)

Add translations in the composer itself, in the same flow as the
original post.

## Approach

The composer already has the machinery: the language chip
(`selectForSession`, ticket 06's session-only setter) and the
`translateOf` field on `post.create` (ticket 04's backend —
`resolveEdition` links every member of the group). What is missing is
a way to author several language versions in one sitting and publish
them as one edition group.

- Scope 1: an "Add translation" affordance in the composer (visible
  when the main text is non-empty), which converts the composer into
  a multi-tab editor: each tab is one language version, each with its
  own text and language chip. The first tab is the original.
- Scope 2: publish posts each version as its own note in order — the
  first without `translateOf`, each subsequent one with
  `translateOf` pointing at the previous published note's id and its
  own `Lang`. The backend's `resolveEdition` links them into one
  group on ingest. A failure mid-sequence keeps the already-published
  versions (they are real posts); report which versions made it.
- Scope 3: the language chip on a translation tab defaults to the
  other shipped language (the `nextComposerLanguage` logic the
  translate-prefill already uses), never the original's language.
- Scope 4: strings for the add/remove translation affordance, EN+CS.
- Scope 5: tests — adding a tab, per-tab text isolation, publish
  order and `translateOf` chaining, language defaulting.

## Notes

- Tags: each version carries the same tags (tags are language-neutral
  metadata — the same thought, found under the same topics).
- No backend change: `post.create` already accepts `TranslateOf` +
  `Lang`; the composer just calls it N times.
