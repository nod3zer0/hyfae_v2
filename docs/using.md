# Using Hyfae

The user-facing manual. Hyfae is a decentralized social network on Nostr
where **every tag is a topic-community** moderated by a distributed Web of
Trust rather than moderators, and where durable conclusions can be carried
out of ephemeral debate (the wiki module is currently discontinued — see
the end).

Terms in **bold** are the app's own vocabulary (`CONTEXT.md`).

## Starting out

**First launch**: the account gate creates your identity. Hyfae generates a
**recovery phrase** (a NIP-06 mnemonic) — this is your account; write it
down, it is the only way back into the account. Your key is sealed with a
**passphrase**, which the app asks for when it boots.

**Accounts**: the app supports multiple account slots; switch or add
accounts from the account screen. **Stay signed in** keeps the passphrase
wrapped in a browser-only key so the engine can boot without retyping it
(weaker than retyping every boot — your call, per device).

**Delete account** (Account screen, or the delete icon on an account-picker
row) removes that account's sealed key, local database, cached media and
saved sign-in after a confirmation. Other accounts stay intact. Published
events and a key held by a browser extension are not deleted; a recovery
phrase or backup is required to restore a deleted local account elsewhere.

**The engine boots** before the UI does — the boot screen is the Go engine
opening its local database and connecting to relays. If it fails, the error
screen shows why (usually a data-directory or relay problem).

**First-run tour**: a short walkthrough of the core concepts; replayable
from Settings → About.

## The feed

The main tab. Posts are ranked by **traction** — how much real engagement a
post earned within your Web of Trust — and read posts are resurfaced, not
buried forever.

- **Tags are communities.** Every post carries at least one tag; there is
  no global untagged stream. Open the **Tags** screen (drawer) to browse
  your subscribed and trending tags; a tag's feed is that community.
- **Compose**: write a post, pick at least one tag (the composer stops you
  before the engine has to reject it), and optionally attach media. Tag
  suggestions come from the local embedding model as you type.
- **Languages**: a post carries a language chip; a *translation* of someone
  else's post is a new post linked to the original, deliberately defaulting
  to a different language.
- **Saved**: save posts to read later — the drawer's Saved list.

## Discussing

Open a post to read its **comment thread**. Comments work the same on
posts and on other comments. A comment carries two judgments you may
attach: **agreement** (do you agree with the claim) and **quality** (is it
well-made). You can **quote** a post or comment to add your own commentary
around it; quotes and context notes appear beneath the thing quoted.

**Mentions** notify people; the mention panel shows who was mentioned and
what answered them.

## Trust: rating people and content

Trust in Hyfae is **per-tag**: you rate someone's *science takes* separately
from their *cooking takes*. Ratings are public — that publicity is the
honesty mechanism; nobody performs trust anonymously.

- **Compass ratings**: when you rate, you place your judgment on a
  two-axis compass (agreement and quality), optionally with a note. Your
  rating is yours — it is never averaged into an "official" score.
- **The feed is filtered by trust, never gated**: content from people your
  trust graph scores low is ranked down or hidden *for you* — nobody's
  rating deletes anything for anyone else.
- **Trusted contacts** (Settings → Web of Trust) are the people whose
  ratings you weigh most.
- **WoT history** shows how your own trust graph has changed over time.

## Moderation: flags, not deletion

There are no moderators. When content is bad, you **flag** it — a flag is a
public proposal carrying your trust with it. What each flag does to *your*
view is decided by *your* trust thresholds (Settings → Web of Trust →
thresholds): content enough people you trust flagged gets hidden from your
feed, and you can always look behind the hiding.

The **post options sheet** separates two verdict tiers:

- **Block / delete** — the heavy tier, for the worst content;
- **Mute / hide** — the light tier, for noise.

Hidden content is logged, not disappeared: Settings → Hidden content log
shows everything your own verdicts removed from your view, and the
**flagger roster** shows who flagged what, so you can weigh the flaggers
themselves.

## People

- **Follow** people to see their posts in your circles feed; follows are
  public graph edges, and the **network map** (profile) draws your graph.
- Profiles carry **expertise areas** you claim; the network expertise
  matrix shows who is trusted on what.
- There are no "friendships" in the symmetric, gated sense — trust shares
  replaced them.
- **Search** finds posts, people, and tags; FTS5 full-text search runs
  locally over everything you have cached.

## Chat

The second tab. Direct messages are **gift-wrapped**: only you and the
recipient can read them — not relays. Chat is per-contact threads with
notifications in the notification center.

## Media

Attachments (images, video, voice) never travel through relays:

- **WebRTC**: peers serve media bytes peer-to-peer, signaled through the
  relay;
- **Blossom mirrors**: HTTP fallback servers;
- **Caching**: viewed media is cached locally (Settings → Media → cached
  media shows and clears the cache; media transport configures STUN/TURN).

## Relays and the network

Relays carry events — and double as the discovery layer for peers.

- Settings → Network → **Relays & peers**: your relay list, connection
  state, per-relay participation.
- **Relay map** and **network diagnostics** show what the engine is
  actually doing on the wire; **node status** shows the engine's own state
  (ingest, backfill, budget).
- **Backfill**: when you follow a new topic or person, Hyfae asks the
  network for history you missed; **standing requests** shows what is being
  fetched in the background. Content arrives when a peer who has it serves
  it — patience is part of the model.

## Storage and keys

- Settings → Media → **Storage**: what is on disk and how much;
  **storage scope** controls how far back local history reaches.
- Settings → Identity → **Keys & security**: reveal your recovery phrase
  (passphrase required), re-seal, rotate. The key lives sealed in the
  platform vault; the passphrase is asked at boot, not stored in the cloud.

## What is not here

- **Wiki and fact-checks are discontinued** (owner decision, 2026-11): the
  modules are absent from the engine, their surfaces hidden. Older
  screenshots and docs may show them.
- No payments, no zaps, no marketplace: Hyfae's resource economy is
  **voluntary sharing scored by trust** — peers who serve content to others
  accrue trust, and trust decides who gets served.

## Reading "which build is this?"

Settings → About shows the **build stamp** under the version line — a
change-id + commit-id pair naming exactly which tree the binary was built
from. When reporting anything, include it; `dev` means an unstamped
developer build.
