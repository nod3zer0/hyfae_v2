# Current limitations and claim boundaries

Hyfae is a research prototype. This page records boundaries that a reviewer,
tester, or thesis reader must not have to discover by accident. It describes
current source where noted and preserves point-in-time verification evidence
without turning it into a guarantee.

## Product and protocol scope

### Retired designs are not current features

The wiki/fact-check escalation system, market/bazaar surfaces, Friendship
protocol, and native Yggdrasil/libp2p/Bitswap transport are retired. Local
UnixFS/CID chunking remains, and `pkg/rtc` uses “swarm” terminology for
multi-source WebRTC transfers; neither implies a native libp2p swarm still
exists. Historical ADRs and documents under [archive/](archive/) explain the
old designs.

### Nostr interoperability is partial

- Hyfae comments are NIP-22 kind-1111 events. Ordinary NIP-10 kind-1 replies
  from other clients are not reconstructed into Hyfae's `ReplyTo` thread
  model, so the same conversation can look different across clients.
- DMs use NIP-44/59 sealing around a Hyfae-specific kind-8821 rumor, not full
  NIP-17 semantics. There are no NIP-17 room tags or kind-10050 DM-relay
  discovery records, and no separate gift wrap to the sender.
- Sent-message history therefore depends on the sender's local database;
  restoring a key on another device does not reconstruct that history from
  relays. Cross-device content synchronization and NIP-46 signing delegation
  are not implemented.

Reuse of Nostr cryptography and relays must not be presented as full client
compatibility.

### DM correctness and delivery state are unfinished

The current DM implementation has three concrete limitations visible in
`backend/pkg/v3/modules/dm/dm.go` and the DM schema:

1. The rumor has no random nonce or recipient tag. Its ID is derived from
   author, kind, body, and second-resolution timestamp, so identical sends
   within one second can collide; identical bodies sent to different
   recipients in that second can also collide in the global primary key.
2. Notification identity is content-derived and does not include the DM event
   ID, so repeated bodies from one sender can suppress later alerts.
3. There is no persisted pending/published/failed delivery state. A send
   failure after the local save can leave a row that looks like an ordinary
   sent message even though publication failed; ordinary DMs do not use a
   durable publication retry queue.

These are known engineering limitations, not a claimed completed messaging
protocol.

## Privacy and security boundaries

### The passphrase protects keys, not the content database

Identity keys are sealed, but SQLite records such as `dm_messages.content`
and notification payloads are not application-layer encrypted. Device
sandboxing, browser-profile protection, and full-disk encryption are separate
controls. Anyone who obtains an unprotected database or backup may read
cached private messages without the account passphrase.

### The network is not anonymous

Posts, follows, trust shares, ratings, and many moderation signals are public
signed events. Public trust evidence can reveal social judgments as well as
social connections. WebRTC peers, TURN servers, HTTP/Blossom servers, and
relays observe different subsets of IP addresses, timing, identifiers, and
requested content. No Tor, I2P, or general privacy proxy is implemented.

### Remote media retrieval has privacy and hardening limits

Incoming attachments can schedule background retrieval before a user opens
them. Hash verification protects adopted bytes, not the reader's IP address,
request timing, or aggregate bandwidth. Per-fetch and cache bounds do not
constitute a total network-bandwidth budget.

A [point-in-time external comparison review](../.scratch/codebase-review/2026-12-13-nostr-retroshare-review.md)
also identified redirect and DNS-rebinding gaps in remote media/preview
retrieval. The current fetch structure still performs a preliminary address
check separately from the HTTP client's actual dial. Do not deploy this
prototype as an SSRF-hardened remote-content proxy without closing that gap.

### Telemetry is behavioral data, not “content-free by construction”

If no `TELEMETRY_URL` is compiled in, the client sends no telemetry. When an
endpoint is configured, sharing defaults on for the closed test and can be
disabled in Diagnostics.

The schema is allowlisted, but diagnostic `message` and `detail` fields can
contain dynamic engine errors, URLs, identifiers, paths, or user-influenced
text. Screen/operation names, timestamps, latency, byte counts, and a random
install ID are behavioral metadata. The original ADR 0047 title is therefore
not a sufficient privacy guarantee; see its amendment.

The collector binds loopback by default. If exposed through a proxy, it needs
deployment controls not implemented in the collector itself: enrollment
authentication, rate limits, retention caps, and origin restrictions.

## Validation boundaries

- **Strongest recorded runtime evidence:** Linux desktop rendering and real
  Chromium against deterministic local infrastructure.
- **Android:** emulator and phone engine/media paths were exercised. The final
  submission sweep did not re-verify the complete app runtime or produce a
  signed, updateable local APK. Cross-compilation alone is not equivalent to
  that runtime evidence.
- **iOS/macOS:** runner files exist, but no equivalent runtime evidence is
  documented. Do not list them as verified targets.
- **Windows:** the tag workflow has a build path; this is not recorded Windows
  runtime validation.
- **Browser coverage:** Chromium is the tested browser shape, not a cross-
  browser compatibility matrix.
- **Network coverage:** hermetic and loopback relays do not prove any external
  relay is reachable or well behaved today.
- **Social claims:** simulator agents and formula-based beliefs are not human
  participants. Single runs and one second-seed baseline do not provide
  statistical generalization.
- **Performance:** isolated profiles and scale gates are observations, not
  production load tests or service-level guarantees.

The [evaluation guide](evaluation.md) gives exact evidence and negative
results. The [submission sweep](../.scratch/final-submission-sweep/map.md) is
a dated record, not a continuously updated verification badge.

## Test and release boundaries

- `frontend/integration_test/relay_media_test.dart` is an Android diagnostic
  harness that logs `MEDIA OUTCOME`; it does not assert a successful media
  transfer. Do not count a green invocation alone as a passing media test.
- The class-diagram tests verify source anchors and module census, not whether
  every sentence in the prose remains semantically correct.
- The tag-release workflow builds and browser-tests artifacts but does not run
  the complete local `make ci` suite as a release prerequisite. Run that gate
  separately before tagging.
- CI-generated Android APKs use an ephemeral per-run key. APKs from different
  CI runs are not a stable upgrade path. Use a stable local release key for
  tester installations that must update in place.
- Engine binaries, `dist/`, local databases, and the full screenshot output
  are ignored. A fresh clone must rebuild them or use separately supplied
  release artifacts; the small review screenshot set under `docs/images/` is
  tracked.

## Claims to avoid in the thesis and review

Use “implemented,” “observed in this run,” or “designed for” as appropriate.
Do not claim that Hyfae:

- solves misinformation, echo chambers, moderation, or free riding;
- provides NIP-10/NIP-17-complete interoperability;
- provides anonymity or encrypted private history at rest;
- sends strictly content-free telemetry;
- is production-hardened against hostile remote retrieval;
- has proven mobile, cross-browser, public-relay, or production-scale behavior;
- has demonstrated effects on real human beliefs.

These boundaries do not negate the implemented mechanisms or the mixed and
negative experimental findings; they define what those findings mean.
