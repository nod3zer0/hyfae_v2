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
