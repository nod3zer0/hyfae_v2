# 01: No name, no feed slot

Type: task

Status: landed

Blocked by: none

## Problem

First app open shows many feed rows rendering as bare `npub12ee…`:
authors whose kind-0 profile the node has not fetched (or who never
published one). The npub string is identifier noise, not content — a
feed that opens on it reads broken.

## Owner's rule

A name is mandatory to be shown in feeds:

- an author whose kind-0 is not yet held does not take a feed slot
  until the profile backfill lands (the row is deferred, not deleted —
  it appears once the name arrives);
- an author who HAS a kind-0 with no name shows the profile's display
  name fallback (about/description first words), and only if that is
  empty too does the row defer as well;
- profiles screens keep showing the npub (deliberately-opened
  unknowns stay inspectable there — the rule is about the feed, not
  discovery).

## Notes

- The boot-time kind-0 backfill for followed authors already exists
  (cold-tag ticket 03); this ticket extends the deferral to feed
  assembly: a placeholder-holding queue rather than a gap.
- Honest cold state: if the whole graph is unnamed (fresh install),
  the feed says so rather than showing a wall of npubs.

Status: landed - the amended render contract (grilling 2026-11-20): rows render, a failed identity fetch keeps the npub with the network-issue label, the live patch rides the profile cache.
