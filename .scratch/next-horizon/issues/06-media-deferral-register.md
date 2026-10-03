# 06: Media deferral register — when, if ever, do the ticket-21 deferrals come off the backlog?

Type: grilling
Status: absorbed

Ticket 21 deliberately deferred four items; the fact review added a fifth
observation (`p2p_ledger` has zero writers — "who am I serving to" stats
are plumbed to nothing). None blocks the trust/refinement stack; each
becomes needful on a *user-visible* trigger. This ticket's round names
the triggers so "deferred" stays a decision rather than decaying into
forgotten.

## Round 1 (claimable now)

❓ **Q1** - **DAG chunking for >256KiB attachments: what triggers it**:
today `media.put` reads the whole file, derives the raw-leaf CID; a peer
fetching a chunked large file resolves fine (the source walk sha256-
verifies the whole reconstruction; the swarm store indexes multi-block
roots by file sha256) — but a v3-put large file never gets chunked. The
gap bites only for video/voice-note sized attachments. Triggers: (a) when
the composer starts accepting video/audio; (b) on the first observed
cross-node fetch failure in a demo; (c) now, because the wire-up is small
(stream through `PutFileChunked` above the chunk threshold).

➡️ Recommendation: **(a) — triggered by attachments-UI expansion**. One
foresight to take *at the next media.op touch*, not as its own ticket: a
chunked put's imeta `cid` is the dag-pb root, not the raw-leaf CID, so
the put response contract needs the wording settled before any medium-
sized put ships.

❓ **Q2** - **seed-on-fetch re-serve + the eviction collision**: "share
what you have" is literal only if a fetched blob enters my serving set.
The honest shape: an `OnFetch` hook mirroring `SetOnPut`, seeding every
successful network fetch into `host.BS`. The collision the ticket-21
note flagged: the v3 store may evict the blob under the cache cap while
`host.BS` still holds blocks and keeps serving them; and today eviction
never deletes from the swarm store at all (`DeleteBlock` has no callers —
fact review). Either "I evicted it but still serve it" is fine (donated
bandwidth's storage leg is exempt from the cache cap) or it violates the
cap's promise (my storage envelope should bound everything).

➡️ Recommendation: **build `OnFetch` mirroring `SetOnPut`, and align
eviction to delete from `host.BS`** — one storage envelope governs both;
"share what you have" means share precisely what I still have. The
alternative (donated-blocks-exempt-from-cap) is a special pleading the
settings UI would have to explain.

❓ **Q3** - **device-class policy surface: first-class settings vs engine-
construction choice**: today "policy" is "did you start the app with the
swarm on," buried in engine construction. Every P2P success (BitTorrent
ratio UI, Syncthing folder caps) converged on visible levers because
users distrust invisible resource spending. Options: (a) visible settings
levers (seed on/off, storage cap presets); (b) per-build defaults (mobile
APK = reduced policy, desktop build = full); (c) both — build defaults
with an override.

➡️ Recommendation: **(c) with two levers only** — "seed media I post:
on/off" and "storage cap: three presets" — everything else (wifi-only,
charging-only) belongs to the OS-level scheduler the app plugs into
later, not to a policy object the app invents.

❓ **Q4** - **Blossom upload client: build, port, or don't**: the fetch
tier (`HTTPSource`) already speaks Blossom-read; the upload leg needs a
NIP-auth + PUT client. Options: port the dead v1 `pkg/media` client
(unknown quality); write the small v3 client; or don't — swarm seeding
covers the friends-feed availability story already.

➡️ Recommendation: **don't build until a demo needs Cloud-mirror
insurance for stranger-visibility** (a non-friend finding my attachment
from the bare web) — that trigger is the public-profile/topic-routing
line, not the friends-feed line, and when it comes, write the small v3
client rather than porting v1.

❓ **Q5** - **`p2p_ledger` zero-writers: wire `bitswap.WithTracer` or
delete the table**: the "who am I serving to" stats surface (ticket 21's
debugging-and-trust-signal aspiration) is plumbed to a table nothing
writes; boxo's per-peer served-bytes hook (`bitswap.WithTracer`) exists
unused. Wiring it is honest telemetry; deleting is honest scoping. The
trust-signal framing ("I'm serving this to N peers") is also the only
demonstration of share-what-you-have a user can *see*.

➡️ Recommendation: **wire the tracer** when Q2's seed-on-fetch lands
(same swarm-touching ticket-set), because once seed-on-fetch exists the
serving side needs *some* visibility to be debuggable; the `media.stats`
op already knows how to render counters, it just needs real ones.

## Open questions (recorded)

- Whether `host.BS` churn of deleted blocks breaks in-flight Bitswap
  sessions for currently-serving wants (a boxo question; check when Q2/Q5
  lands).
- Encryption-at-rest stays deferred per ticket 21's recorded boundary;
  re-litigate only if device-loss becomes load-bearing.

## Answer

**Rides as input to main-functions-readiness** (2026-09-29): the
register itself stays valid as a deferral list; it feeds the media
verdict on the readiness map (`media` row of the verdict table in
`.scratch/main-functions-readiness/map.md`). Media was ruled
ready-by-evidence by the user ("skip this for now, just check it's
working"); the register's triggers remain trigger-based and off the
feature critical path.
