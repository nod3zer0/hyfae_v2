# Exposure model: public / shared / metadata — and the Tor/I2P runway

Status: design capture (analysis session 2026-12-20). Nothing here is approval to
implement; the open questions at the bottom are the grilling agenda.

## Problem

Hyfae cannot answer three questions a user asks before acting:

1. **What is public?** Facts exist but are scattered: ADR 0048/0049/0050/0051,
   `docs/limitations.md` §"The network is not anonymous", code comments. No
   surface states per artifact who can read it.
2. **What is shared with whom?** The audience seam exists in code
   (`module.Context.Seal` vs `Publish`, `pkg/v3/module/context.go` — the doc
   comment itself says picking the wrong field is not caught by the compiler),
   but the UI has no vocabulary for it. The composer pins a circle audience or
   defaults to public; everything else is implicit.
3. **What metadata is used?** Every public event class carries metadata beyond
   its content (topics, location, interest graph, activity, infrastructure).
   No screen or doc enumerates it, and several emissions have no opt-out at
   all (see inventory below).

For the Tor/I2P integration this must be decided first: a transport proxy
hides the IP, but every unmanaged metadata channel above still identifies
behavior, and a per-plane transport policy (ADR 0054's pattern) needs a
per-plane exposure statement to hang its settings on.

## Current-state inventory (verified in code, 2026-12-20)

### The publish seam

Modules reach the network through exactly two fields: `ctx.Publish` (plain
signed event, world-readable) and `ctx.Seal` (gift-wrapped). Consumers of
`ctx.Publish`: post, comment, profile, calendar, rating, moderation, follow,
topic, sync, circle (public parts), dm (the gift-wrap wrapper event).
Everything that crosses `Publish` is **public to any relay reader and any
standard Nostr client** — this is ADR 0049/0050's stated posture and the
retire-friendships spec's "gift-wrap only for 1:1 messages" rule.

### Event-class exposure map

| Class | Kind(s) | Audience | Metadata it exposes beyond content |
|---|---|---|---|
| Post / comment | 1, 1111 | public | tags (topics), `g` geohash (location, explicit, area-precision default), `a`/`e` refs, person mentions (outbound graph), language, timestamps |
| Media reference | imeta inside posts | public | blob SHA-256, MIME, dimensions, **upload host URL** (Blossom mirror), fallback URLs |
| Profile | 0 | public | name, display_name, picture (host), about; NIP-05 not implemented today |
| Follow list | 3 | public | entire follow graph, replaces whole-list semantics |
| Rating / vote / flag | 8801, 8825, 8826/8827/30012/30013 | public | my judgment of a person/post; who I dispute; my curation activity |
| Trust share | 8803 | public | per-person quality evidence cells — who I rate and how strongly, per tag |
| Relay list (NIP-65) | 10002 | public | which relays are mine (self-declared tracking anchor; ADR 0048 says public by construction, no opt-in gate) |
| Presence | 11006 | public | which relays I hold standing connections to **right now** (activity beacon; 5-min republish cadence, up to 16 relays) |
| Watermark | 30006 | public | liveness timestamp beacon |
| Want-lists | 30008 | public | what I want to read: tags, authors, time ranges, event IDs, name-search terms — my interest graph, live |
| Have / fetch / reject / marker | 21003, 21004, 21005, 21001 | public | which event IDs I hold, what I request, whom I serve (trust-gated by ServePolicy, but locations are granted to unknown peers inside the welcome allowance) |
| Media signaling | 21006 | public | which CID I am fetching (correlates to the post referencing it) + **WebRTC candidates: my LAN and public IPs** |
| Capabilities | 11004 | public | that I run hyfae, which planes |
| Relay observations | 30002, 10166, 21002, 21008 | public | my relay adoption/verdict/congestion claims |
| DM | NIP-59 gift wrap | one recipient | recipient pubkey (p-tag), relays used, timing; content sealed |
| Circle post | gift wrap, one-to-many | members | founder/member pubkeys visible; content sealed; feeds expose aggregates only |
| Family sync | 21012 self-addressed | own devices | device count and sync timing |
| Outbound HTTP | preview fetch, media HTTP fallback, Blossom upload, avatar | third-party servers | my IP + interest (URL fetched), NIP-98 signing identifies the account to Blossom |
| Telemetry | collector | owner endpoint | behavioral metadata (ADR 0047 amendment); off when no `TELEMETRY_URL` |

### Emissions with NO user-facing opt-out today

- kind 10002 relay-list publication (`rendezvous/relaylist_publish.go`) — the
  only lever is unpinning everything, which breaks the network. There is no
  `rendezvous.relayList.publish` setting.
- kind 11006 presence and kind 30006 watermark — same shape, no setting.
- kind 30008 want-lists — backfill depends on them; no granularity or pause.
- kind 11004 capabilities — no setting.
- Media signaling / Have answers — no setting.
- Trust gating (`engineConfigSpec.TrustGating`) is **boot-config only**, not a
  runtime setting, despite governing what a stranger can learn from me.

### Settings that DO exist (for completeness)

Relay pin/type/disable/serve-capacity; media transport (Blossom mirror, TURN);
data saver; storage scopes; moderation effect prefs; trust thresholds;
languages; telemetry off-switch (Diagnostics). Geohash precision is per-event
in the location picker (area default), not a stored preference. There is no
"exposure/visibility" section; the closest existing precedent is the relay
module's Posture/Budget concept and the anonymous session's operation
allowlist (`cmd/hyfae_ffi/anonymous.go`).

### Transport facts relevant to Tor/I2P

- `network.Transport` already defines `TransportI2P = 3`, `TransportTor = 4`;
  `NetworkView` carries a per-transport usability map with
  `SetTransportUsable` ("tor daemon up"); only a `WSSDialer` is ever
  registered (`RegisterDialer`, one per transport at boot).
- NIP-66 parsing already understands `n` tags (clearnet/tor/i2p/loki).
- `canonicalRelayURL` accepts only ws/wss schemes — fine for
  `wss://…onion`, wrong for I2P address forms.
- WebRTC: production uses real candidates + public STUN by default; the
  default TURN is the metered.ca open relay; default Blossom mirror is
  `cdn.hzrd149.com`. All three leak identity/IP and are configured, not
  policy-gated.
- No proxy/SOCKS code exists anywhere; no EXIF/metadata stripping was found
  in the media put path (verify before ticketing).

## The model (proposed)

### A. One vocabulary, four audience classes

Every artifact the node emits is exactly one of:

1. **Public** — signed under the social key, world-readable, relay-custodied,
   not retractable in practice (NIP-09 is a request, not a deletion).
2. **Circle** — gift-wrapped to a SharedCircle; ciphertext on relays; content
   private, membership visible.
3. **Direct** — gift-wrapped to one recipient (DM).
4. **Local** — my devices and my database only (drafts, sync revisions,
   settings, proximity rules, hidden-content log).

Plus the **coordination tier**: emissions that are public in the wire sense
but are not content — presence, relay list, wants, Haves, capabilities,
watermarks. The current weakness is precisely that users read "public" as
"my posts" and never learn that the coordination tier publishes an interest
and activity profile. Naming it (in UI copy: "coordination signals") and
giving it its own settings group is the core fix.

### B. The three questions, answered per artifact

Every compose/edit surface gets one consistent **exposure statement** (the
sibling of the transparency-and-confidence work, and the same pattern as the
hidden-content log but for outbound side):

- **Who can read it?** audience class (1–4 above).
- **What does it say beyond its content?** the metadata list for that class,
  as data (see D).
- **Where does it live and for how long?** relay/server custody; deletions
  are best-effort requests.

Backed by a **Published log**: everything my node signed and sent, grouped by
class, with the redelivery/relay provenance already tracked by the
redeliverer and upload outbox. "What left my node" is the mirror of "what
left my view" (hidden-content log).

### C. Settings: one section, three groups

New settings section "Exposure" (name TBD in i18n), three groups:

**1. Coordination signals** — per-emission toggles with honest cost lines
(toggling off states the degradation, never a silent kill):

| Setting | Default off-cost |
|---|---|
| `rendezvous.relayList.publish` (kind 10002) | peers can't discover where to fetch my content; backfill for my posts degrades to wherever I posted |
| `rendezvous.presence.publish` (11006) | I stop being discoverable as active; forwarder claims lose liveness |
| `rendezvous.watermark.publish` (30006) | staleness detection of my sync/coverage weakens |
| `rendezvous.wants.publish` (30008) | peers stop finding content for me; backfill and search degrade |
| `media.haveSignals` (21003/21006) | my attachments stop being swarm-discoverable |
| `identity.capabilities.publish` (11004) | other nodes stop preferring me for plane-aware delivery |

Plus a **posture preset** that bundles them — "full participant" / "quiet"
(no presence/relay-list/watermark; wants only for standing subscriptions) /
"observer" (no coordination emissions at all; read-mostly, degraded
discovery, stated honestly) — mirroring the relay module's existing
Posture/Budget shape rather than inventing a second convention.

**2. Content metadata** (composer defaults, per-event override preserved):

- geohash default precision (area / country / off) — promote the picker's
  default into a stored setting;
- publish language tags: on/off;
- link previews: whether my client fetches URLs I paste (this is an
  outbound-IP/interest leak via `pkg/v3/modules/preview` that no setting
  addresses today);
- media: EXIF/byte-metadata stripping at put (gap — verify, then ticket);
- mentions/quotes: informational, they are public graph edges by design.

**3. Serving (inbound exposure)** — surface `TrustGating` from boot-config
into settings: serve strangers (welcome allowance on/off + size), and state
its privacy meaning: what I hold is my interest profile; the serve gate is
also the control for how much of it I reveal per requester.

Non-negotiables, stated as such in the UI (per ADR 0049/0050): follows,
ratings, trust shares, votes, flags are public evidence; no selective
privacy inside those classes — recreating a scoped variant is the friendship
problem again. The settings section should say this once, plainly.

### D. Metadata manifest as data, not docs

Per the "one author"/apidoc pattern: the engine already publishes its
operation surface (`ops.json` → `BACKEND_API.md`). Add the emission surface
the same way: a static per-module manifest of emission classes
(kind, audience class, metadata fields, toggle key). The exposure statement
UI and the Published log render from it; docs stay generated, and a new
event class cannot skip the declaration the way relay-list publication once
shipped without an ADR. (This is the enforcement mechanism that keeps the
model true as kinds are added.)

### E. Tor/I2P design (the runway)

**Transport plane policy (ADR 0054 pattern), three planes:**

| Plane | Carries | Controls |
|---|---|---|
| Events | all Nostr events (ADR 0051 boundary unchanged) | per-plane transport set: clearnet wss / tor / i2p; SOCKS5 endpoint (tor: 9050; i2p: 4444/6668 or SAM) |
| Media | blob bytes: local → relay-signaled WebRTC → HTTP/Blossom | WebRTC on/off in private mode (candidates leak real IPs — hard requirement), TURN/Blossom endpoints, proxied HTTP |
| Lookups | preview fetch, NIP-11/NIP-66 probes, avatar fetch | off or proxied; never clearnet fallback by default |

**Seams already in place:** `RegisterDialer` per transport;
`NetworkView.SetTransportUsable` for daemon-up/down; NIP-66 `n` tags for
classifying relay addresses; `Transport.Address` already carries per-address
transport. New: `TorDialer` (SOCKS5 → tor daemon, `.onion` wss addresses)
and `I2PDialer`; `canonicalRelayURL` grows the I2P address form; relay
addresses gain their transport-qualified form from NIP-66 facts.

**What private mode must decide (the exposure settings do the deciding):**

- Coordination emissions over tor-only relays partition reachability — the
  posture preset answers this (observer/quiet postures pair naturally with
  private transports).
- Publishing `.onion`/`.i2p` endpoints in kind 10002 tells the world "I run
  Tor" — own toggle, default: publish only onion endpoints when the events
  plane is tor-only.
- WebRTC off in private mode is not optional (candidates are IPs); media
  falls back to proxied HTTP/Blossom, and the NIP-98 signing key still
  identifies the account to the Blossom server — say so in the exposure
  statement.
- No clearnet fallback in private mode by default; a relay that fails stays
  failed (honest unavailability beats silent leak). Fallback may exist as an
  explicit, warned override.
- Timing/behavioral metadata (publish cadence, presence absence) is NOT
  hidden by tor — `docs/limitations.md` stays the source of truth; the
  exposure panel links it.

**What Tor/I2P do not buy (stated everywhere the toggle appears):** no
unlinkability of the social key, no query privacy from relays, no protection
against behavior correlation. The design goal is IP-address control, not
anonymity — matching the privacy-groups spec's boundary ("pseudonymous
identity desirable; unlinkability from real-world person/IP/device, not
identity-free operation").

## Open questions (grilling agenda)

1. Posture presets as the primary control with per-emission detail under
   "advanced" — or flat per-emission toggles only?
2. Is "observer" (all coordination emissions off) a supported first-class
   state, or a debug posture? Honest cost: others cannot discover or
   backfill your content.
3. Want-list privacy: accept the public interest graph for now (ADR 0048
   already parked circles-scoping for this), or is it in scope here?
4. Is "private mode" (tor-only planes) a first-class onboarding-visible
   posture or an expert setting? (Anonymous session precedent suggests
   expert.)
5. Trust-share / follow / rating publicness is settled doctrine — confirm no
   selective-privacy exception, so the settings UI states it rather than
   offering a lever that would recreate friendship-scoping.
6. Link-preview fetching: default on (usability) or off (metadata leak)?
   Tor-mode default is unambiguous (off/proxied).
7. EXIF stripping at media put: confirm as in-scope gap (nothing found in
   the put path; must verify against the chunking pipeline before
   ticketing).
8. Which settings should family-sync across devices (so devices agree on
   exposure posture)? CONTEXT.md lists settings under family sync; the kv
   store is host-side today — verify what actually syncs before ticketing.

## Consequences if adopted

- The publish seam gains a policy seam next to it (an emission-policy
  capability consulted at the handful of emit sites, the same way budget
  constants centralize rates) — one author for "may this module publish this
  class now".
- The exposure manifest becomes the reviewable surface for every future
  kind: an undeclared emission is a review finding, not a docs gap.
- Settings grow a fourth dimension (emission policy) beside the existing
  resource/retention/moderation settings; the posture preset keeps it from
  becoming a wall of switches.
- Tor/I2P work reduces to: two dialers, I2P address forms in the relay URL
  validator, per-plane policy plumbing, and the settings UI — everything
  else is already in place (Transport enum, NIP-66, SetTransportUsable,
  ServePolicy).

## Proposed tickets (not approval)

- 01 — exposure manifest (engine data + op) and audit of current emissions against it
- 02 — coordination-signal settings + emission policy seam (posture presets included)
- 03 — Published log + per-artifact exposure statement UI (with transparency-and-confidence conventions)
- 04 — content metadata defaults (geohash precision, language, link-preview fetch, EXIF verify/strip)
- 05 — serving-gate settings surface (TrustGating out of boot-config)
- 06 — TorDialer + events-plane SOCKS policy + relay URL forms
- 07 — I2PDialer + address forms
- 08 — private-mode media policy (WebRTC off, proxied HTTP, TURN/Blossom posture)
- 09 — docs/limitations.md + CONTEXT.md vocabulary update (coordination tier, audience classes)
