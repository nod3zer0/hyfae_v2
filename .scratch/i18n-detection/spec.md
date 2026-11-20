# Automatic language detection for untagged posts

Status: settled - the work landed under feed-integrity ticket 07 (fast_language_detector, effectivePostLanguage, the 0.45 floor, the filter integration); this slug was the same ask under a second name. Sweeped 2026-11-20.
Filed: 2026-11-14.

Owner note, verbatim:

> Also add automatic language detection for posts that don't have our
> language tag.

## Problem

The i18n layer (ticket 03) renders a declared-language chip from the
author's NIP-32 `l` tag, and the feed's understood-languages filter
(i18n ticket 07) passes posts with no tag by default ("unspecified
language passes — no language claimed"). So a post without a tag is
invisible to the language filter: it always shows, whatever the
reader's preference, and the chip renders nothing.

## Direction

- **Detection at read time, viewer-local, never a wire claim**: the
  engine runs a small local language detector over the post's content
  when the `l` tag is absent, filling the same slot the declared tag
  fills. The result is presentation (the chip, the filter's pass
  verdict) — it is NEVER written back into the note, never re-signed,
  never fed to the wire (a detection is not an author claim; the same
  honesty rule `Lang` normalization follows).
- **Candidate detector**: the `langdetect` family (Naive-Bayesian
  n-gram, pure Go/stdlib-able, ~100 KB of profiles). The embedding
  artifact precedent (tag-suggestion's model delivery) covers how a
  small model ships on both tiers — the profiles can ride the same
  artifact mechanism rather than a new dependency if that's cleaner.
- **Confidence gate**: a detection below the detector's confidence
  floor reads as unspecified — same honest empty as the no-tag case
  today, never a wrong chip with false authority.
- **Caching**: the detection result is derived per (post, content
  hash) and memoized in the read layer — re-detecting on every feed
  pass is the waste the LRU conventions exist to avoid.

## Surfaces

1. The chip renders the detected language with a distinct visual
   state ("detected" vs "declared" — e.g. the chip's tooltip) so the
   reader can tell an author's claim from a machine's guess.
2. The understood-languages filter consults detected languages the
   same way it consults declared ones (i18n ticket 07's pass rule).
3. `getDeclaredLang` and every `lang` reader stay the author-truth
   surface; detection fills only the absence.

## Grill topics (before building)

- Which detector package vs shipping profiles through the embedding
  artifact path — size, license, js-tier compatibility.
- Should detection run at ingest (persisted per note in a derived
  column, one pass) or at read (always fresh, memoized)? The corpus
  is local-truth and notes are immutable — ingest-time persistence
  reads cheaper; read-time keeps derived data out of the store.
- The confidence floor's value and where it's named (the
  `budgets.go`-style single-constant home).
