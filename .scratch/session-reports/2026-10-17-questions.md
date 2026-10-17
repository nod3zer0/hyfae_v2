# Questions for the user — 2026-10-17 review round

Decisions I need from you. Everything here is recorded in the
relevant ticket files too; nothing was half-built while waiting.

## 1. The DM conversation list and mute — FIXED, then a residual question

The spec's sentence "The post card's author row and the DM
conversation list both check the mute table" was only half-built:
ticket 01 scoped the DM side to the Save gate (a muted peer's new
messages are not stored) but never filtered the conversation LIST —
so a pre-mute DM thread kept sitting in the list, fully openable,
after the mute. **Fixed in this session's review-bugfix change:**
`Conversations` now drops rows whose other party is muted (rows stay
stored, so unmute brings the thread straight back — the same
held-not-deleted, read-filtered shape every feed uses). `History`
(the deliberately-opened thread) stays unfiltered on purpose — the
same principle as `ListByAuthor`: a surface you deliberately open
must render, and the unmute lives there.

**Question:** the same spec sentence's OTHER half — "the post card's
author row checks the mute table" — was never scoped into ticket 01
either. Feeds already exclude muted authors at the repo layer, so a
muted author's card only appears in deliberately-opened surfaces
(their profile, a comment thread). What should the author row DO
there? Options: (a) a small muted-indicator badge on the row,
(b) nothing (the verdict is already enforced everywhere it bites),
(c) something else. Your call — recorded in ticket 01.

## 2. Muted-labeler filtering (carried from ticket 02, unchanged)

The spec's "What this is not" claims a muted person's labels never
render. No label read implements this. The window is narrow (needs
a muted person the viewer also trusts — a muted stranger is
untrusted anyway). Decision needed: filter at the read ops
(handlePostLabels, handlePersonFlags), or one shared helper both
call? Recorded in ticket 02.

## 3. Mute dialog copy — softened, flag if you want different words

The EN confirm-dialog body claimed "Their posts, comments and
messages stop appearing on this device" — stronger than reality:
comments posted BEFORE the mute still render in threads you
deliberately open (ListByRoot unfiltered by design). I added the
parenthetical "(older comments can still show in threads you open)"
in EN+CS. If you'd rather have the reads filtered instead (comment
threads skipping muted commenters), that's a real option — but note
it collides with the ListByRoot-is-deliberately-open principle
(muting would then also punch holes inside opened threads).

## 4. Report-person sheet addresses the subject by npub — FIXED, note the fallback

The sheet's intro read "Flag npub1…(63 chars)… as a person." The
button now resolves the display name through the same
`ProfileService.get` read the profile header already does (falling
back to the short pubkey when nothing was ever ingested, same
fallback as the header). Nothing to decide — noted so you know the
63-char npub was deliberate noise only until now.

## 5. Standing items (unchanged, listed so this report is complete)

- main-functions-readiness grilling tickets 07 (escalation-tail
  leftovers), 08 (aliasing), 09 (load-more buttons) — design
  questions awaiting your decisions.
- The nos2x live acceptance pass — deferred by you earlier.
- network-map-v2 ticket 05 — untouched per your standing
  instruction.
