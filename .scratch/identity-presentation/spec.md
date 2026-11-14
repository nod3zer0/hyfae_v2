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
