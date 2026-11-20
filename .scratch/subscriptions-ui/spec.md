# Subscriptions UI rework — tags are the centerpoint

Status: open — research + grilling BEFORE design (owner's explicit
sequence: "get inspiration from some other UIs (Boo dating, reddit,
twitter...) and then grill with me").

Owner note, verbatim:

> Subscriptions UI weird as when you subscribe tag it really hidden.
> But tags are centerpoint of our network so you should be able to
> easily see what you subscribed, activity in those, etc.

## Problem

Subscribing a tag pins it (the tag rail + aggregates exist), but the
moment of subscribing gives no visible home: no surface says "these
are your subscriptions, here is their activity, here is what is new
since you looked". The tag-first network's centerpoint is its least
visible surface.

## Research pass (before any design)

Survey the interaction patterns, then grill:

- **Reddit**: front page of subscribed communities; per-community
  join states in every surface that names a community; unread
  counts per community.
- **Twitter/X**: lists (aggregates) with pinned access; "topics"
  follow flow with a dedicated timeline per topic and inline
  follow-states everywhere the topic appears.
- **Boo (dating)**: profile-chip-first browsing — the owner named it
  for its card/stack presentation of "who is in this space" —
  relevant because hyfae's tag surface now has a people row
  (people-discovery ticket 01) and the subscription surface can
  compose posts + people per tag.
- **Existing assets to compose**: the Home slice (follows ∪
  subscribed tags), the aggregate tabs (one feed tab per multi-tag
  subscription), the people-in-tag row, tag activity counts
  (trending tags census), unread state (ADR 0031 read-state +
  traction ADR 0032).

## Grill topics

- Is the Home slice the subscription home, or a dedicated
  "subscriptions" screen?
- Per-subscription activity surfaces: post count since last read?
  People row? Both?
- How much of the aggregate-tab machinery carries over vs is replaced?

## Settled (2026-11-14)

Research scope: **Boo, Reddit, Twitter/X, Bluesky, Instagram**. The
deliverable is a written comparison doc (one page per pattern: what it
does, what we compose from existing assets, what it costs), filed as
the ticket's research answer — THEN the grill. The
Home-slice-vs-dedicated-screen question is the grill's first question,
not the research's.

## Settled (grilling 2026-11-20 — all ten design questions agreed)

1. The Tags screen = the single durable subscription home (state +
   activity summaries); Home stays the aggregate reading view.
2. "Subscribe" = three separately-labeled effects: subscription
   inventory, Home contribution, relay/fetch plan. Pin-the-rail and
   subscribe stop being one opaque action.
3. Per-tag unread derives from ADR 0031 read state (rendered posts);
   qualitative state until the impression seam lands; no numeric
   badges before it.
4. Multi-tag subscriptions = durable aggregate objects; single tags =
   atomic subscriptions with inventory state. One semantic, two
   arities.
5. One consistent compact subscribe state on every canonical tag
   surface (header/slice, census, people-in-tag row, tag-attributed
   posts) — no sprinkled join buttons.
6. Rail = shortcuts/pinned access; Tags screen = the subscription
   home. The rail's demotion proceeds in this batch.
7. The people-in-tag row stays "who is in this space" (observation +
   WoT distance); no Boo Match card stack.
8. Every activity number carries a provenance label (local observed
   window / ADR 0031 unread / ADR 0032 new comments); never a naked
   trending score.
9. "New since last visit" = the locally-known pool + a data-window
   note; never global completeness (Mastodon's wording is the
   precedent).
10. Saved stays private object custody; never silently converted into
    topic subscriptions.
