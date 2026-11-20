# Identity presentation in feeds (names, avatars, upload)

Status: open
Filed: 2026-11-14 from owner live-testing notes.

Owner notes, verbatim:

> people without username should not show in feeds. And we should wait
> for fetching profile picture before rendering it in feed. Currently
> when I first open app I see lot of users with just npub12ee... When
> I open profiles it load profile picture and name. Name should be
> mandatory to be shown in feeds and profile pictures only after
> failing to fetch should be shown without them. Also when its loaded
> it should be realtime refreshed in feed without needed closing and
> opening the feed. Another issue is you cannot currently upload your
> profile picture.

## Tickets

- [01-no-name-no-feed-slot.md](issues/01-no-name-no-feed-slot.md) —
  npub-only authors degrade the feed; a name is the entry ticket.
- [02-avatar-aware-feed-render.md](issues/02-avatar-aware-feed-render.md) —
  wait-or-then-refresh rendering of avatars and names, no reload to
  see them.
- [03-profile-picture-upload.md](issues/03-profile-picture-upload.md) —
  the composer of the profile: upload an avatar (Blossom fan-out, the
  06/07 machinery).

## Settled (grilling 2026-11-14, rounds 1–2)

- **01**: skip-and-fill while name-known rows exist; a **loading state**
  replaces the feed while first profiles arrive on a cold open (empty
  npub rows are a bad first impression — the wait is visible, not
  blank). Unnamed rows render only as the rare fallthrough when no
  name can be fetched at all; content still beats emptiness. Plus the
  owner's new rule: **names are mandatory for hyfae users** — account
  creation requires a display name before posting (a kind-0 carrying
  `name` is part of signup; plain Nostr clients' unnamed authors still
  render per the rules above, but our own users never ship nameless).
- **02**: 700 ms hard-capped wait for profile fetches (strangers
  included, not just follows), then render with what landed. The live
  patch is a **shared author-profile cache provider** — one Riverpod
  source keyed by pubkey, updated by the engine's profile-event
  stream; feed rows, people-in-tag rows, DMs, and profiles all read
  it. Deferred posts (01) surface through it too: the next feed query
  re-includes an author's rows once the cache knows their name.
- **03**: both tiers now — `media.put` already takes `dataBase64` for
  the browser picker; no split.

## Settled (grilling 2026-11-20)

- **One batch**: tickets 01+02 land together - the bounded wait (02)
  is what makes the deferral (01) invisible.
- **The frontend defers**: the backend keeps returning all rows; the
  deferral is a render contract in the feed provider, which holds
  deferred rows and patches them in when names land.
- **The bounded wait: 600ms** - covers a local hit plus a typical
  relay answer; the remainder render name-only and patch in live.
- **The failed-fetch row keeps the npub with a "network issue"
  label** (owner amendment): only the PENDING case defers. A failed
  fetch must not make the feed lose its rows.
- **The cold state has two copies**: the waiting copy while fetches
  are in flight, the "Follow people to begin" copy once they have
  settled empty. Conflating them is how the eternally-empty-Home bug
  read to users.

### Status (2026-11-20)

- Ticket 03: DONE (the 2026-11-14 second pass - the avatar identity
  ladder).
- Tickets 01+02: in implementation (one batch).

### Status (2026-11-20, end of the batch)

- Ticket 03: DONE.
- Tickets 01+02: LANDED - the 600ms bounded wait, the failed-fetch
  stamp (npub + network-issue label, cleared on any landing), the
  label riding _notify so the watchers rebuild. The gate tests carry
  the new failure-label coverage; the full affected feed families
  green.
