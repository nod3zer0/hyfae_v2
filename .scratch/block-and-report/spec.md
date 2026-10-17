# Block tiers and profile reports

Status: **spec drafted from the 2026-11-28 greenlight (backlog item 3 of
the feature-gap discussion) — no open questions blocking implementation;
autonomous session proceeding.**

Backlog item 3 from the feature-gap discussion
(`.scratch/feature-gap-analysis/discussion.md`, notifications &
moderation table: "Block user / mute user — **[real], and worth
discussing** — in a WoT-mediated feed, 'set trust to minimum' is nearly
a mute, but there is no hard hide-this-person-everywhere switch, and no
way to stop *them* from seeing *you* (a decentralized block can only be
advisory anyway)"). "Block tiers" and "report-profile labels" were
named as the settled-for-later backlog pair in the
wiki-reading-experience and post-lifecycle specs.

## Problem

1. **No hard hide-this-person switch.** The WoT offers "reduce trust"
   (soft, feed-ranking only), and `blockTag` hides whole topics — but
   a specific person's posts, comments, DMs, and labels keep arriving
   and rendering. The gap analysis's own framing: trust-to-minimum is
   *nearly* a mute; nearly is not.
2. **Reports target posts only.** `moderation.flag` labels one event
   id (`labels.Build` hardcodes the `e` tag). A profile — a person's
   whole output — cannot be reported, though NIP-32's own shape allows
   `p`-tag targets and the moderation module's trust machinery is
   already pubkey-keyed.

## Design

### B1 — Person block, two tiers

Two verbs, deliberately distinct (the tag-block/tag-flag precedent:
a personal verdict and a social verdict are different acts):

- **`person.mute`** — local-only personal hide. Wire shape: NIP-51
  kind:10000 mute list (replaceable, one event carrying the complete
  set, `p` tags — the follow module's replaceable-list edition
  machinery is the proven pattern). Published for backup/portability
  the same way the follow list is, but the local table is
  authoritative: a publish failure is `published: false`, never a
  failed mute. Storage: `blocked_people (pubkey TEXT PRIMARY KEY,
  blocked_at)` mirroring `blocked_tags`. Gate: the same first-line
  position `notes.Save`'s blocked-tag gate holds — a note from a
  muted author is never stored (own posts excepted: the author cannot
  mute themselves, and self-mute is a client-side error). Ingest
  subscribes to own kind:10000 editions (relay re-seed, device
  restore) but honors no one else's mute list.
- **`moderation.flagPerson`** — the social verdict, a wire-visible
  report. A kind:1985 label whose target is a `p` tag (profile
  label, NIP-32's own form). Same three closed namespaces, same
  open vocabulary, same trust-weighted surfacing: a person flag
  feeds the existing label machinery, keyed on LabelerPubkey and the
  flagged pubkey rather than a post id.

The "stop them from seeing me" half is honest about what it can be:
**advisory only, and explicitly out of scope** (the gap analysis's
own caveat — a decentralized block cannot enforce silence; publishing
a blocklist that names them is the only wire-visible signal, and
doing so leaks the block).

### B2 — The mutes surface

- `person.mute(pubkey)` / `person.unmute(pubkey)` / `person.mutes()`
  — module ops on a new `person` module? No: **`moderation.mute`**,
  in the moderation module — the mute is a moderation act, the
  module already owns the person-keyed label machinery, and a new
  module buys nothing (ADR 0002's one-module-one-concern reads the
  concern as "moderating my feed", not "moderating posts").
- Frontend: profile screen gains a "Mute" action (confirm dialog —
  destructive-ish: reversible, but it changes what the user sees
  everywhere); a muted author's posts vanish from feeds on next
  refresh. The post card's author row and the DM conversation list
  both check the mute table (the DM gate: a muted peer's messages are
  not stored, matching the notes gate).
- Feed queries exclude muted authors at the repository layer (the
  same join `blocked_tags` uses), NOT by post-filtering in Dart —
  the blocked-tag purge/gate pair is the standing precedent for
  keeping the gate in the storage layer.

### B3 — Report-profile surface

- `moderation.flagPerson` op: request `{pubkey, namespace, value,
  reason}`, signs `labels.BuildForProfile` (new: `p`-tag variant of
  Build) and publishes; stores via the existing post_labels table
  with a nullable post id? No — a new `person_labels` table keyed
  (labeler, subject pubkey, namespace, value): the read side
  (`friendFlags`-shaped) is `moderation.personFlags` listing what
  trusted people say about a person.
- Ingest: the existing kind:1985 subscription already sees every
  label; `Parse` gains the `p` branch (TargetPubkey alongside
  TargetID — one is always empty; a label carrying both is the
  poster's ambiguity, resolved as post-label-wins, recorded).
- Frontend: the profile screen's report entry reuses the
  ModerationSheet pattern with the person target (the sheet's
  constructor takes a pubkey variant).

## What this is not

- Not enforcement: a mute is this device's reading choice; the
  blocked person is not told, cannot be stopped from seeing public
  posts, and their labels about you still arrive (you just never see
  them rendered — muted-labeler filtering rides the same table).
- Not a domain block / wildcard: pubkeys only.

## Tickets

- `issues/01-person-mute.md` — the kind:10000 wire shape, mute ops,
  storage, notes gate, DM gate, feed exclusion, profile UI, tests.
- `issues/02-report-profile.md` — `flagPerson` op, person_labels
  storage, Parse p-branch, ingest, `personFlags` read, profile UI
  entry, tests.

## Out of scope

- "Stop them seeing me" enforcement (advisory-only blocklists).
- Muting by domain/NIP-05.
- A public "blocked by" indicator.
- Retroactive purge of already-held notes from a muted author (the
  gate is forward-looking; the feed exclusion hides what is held —
  no mass delete; a later ticket could add purge-on-mute if the user
  asks for it).
