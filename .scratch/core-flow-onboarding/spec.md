# Core-flow onboarding — how the network works

Status: open — content direction below is the owner's; run the
grilling round before building.

Owner note, verbatim:

> We need to do some kind of onboarding explaining how network works,
> how posts work, what tags are — only the important features for the
> main flow.

## What exists (do not rebuild blind)

`user-testing-readiness/issues/06-first-run-onboarding` (implemented
2026-10-25): the current first-run flow. This ticket is its rework in
direction, not a new surface from zero.

## Content direction (owner's, to be grilled into shape)

The onboarding explains the network's actual mechanics — the things a
Nostr+WoT+tags network does differently from a centralized feed, which
is exactly the confusion a new user has:

1. **How the network works** — no company in the middle; relays carry
   the posts; your key is your identity. Two or three sentences, one
   screen.
2. **How posts work** — the compass (agree × quality), what a rating
   changes (your feed's order and your trust graph), NOT a like.
3. **What tags are** — flat, ownerless topics; subscribing is
   following a topic, not joining a group; your tags are your feeds.
4. **Only the main flow's features** — post, rate, follow, tag. NOT:
   wiki, fact checks, media swarming internals, person flags, key
   custody detail. The onboarding sells the loop the app is actually
   about (the owner's focus-mode direction).

## Grill topics

- Format: card stack (Boo-shaped, matching the subscriptions-ui
  research) vs. the existing first-run pages vs. inline
  first-encounter hints (explain the compass the first time it's
  shown)?
- Skippable always? Shown once ever or once per feature?
- Czech-first or bilingual?
- Does onboarding interact with the interest picker (the cold-start
  empty state's door) — sequence them how?

## Settled (2026 11-14)

- Format: the **existing first-run page flow rewritten to the three
  owner topics** (network → posts/compass → tags), one idea per page,
  skippable, shown once. The compass gets one inline hint the first
  time it is shown ("this is not a like"), not front-loaded.
- Sequence: onboarding pages → **interest picker last** (the action
  the pages just justified).
- **The name step is part of signup** (the mandatory-name decision,
  identity-presentation): the onboarding collects the display name
  before the first post.
- Czech-first, existing l10n carries English.
