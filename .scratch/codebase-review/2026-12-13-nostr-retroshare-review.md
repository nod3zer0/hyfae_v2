# Hyfae code review: Nostr clients and RetroShare — 2026-12-13

Scope: read-only static review of the current Hyfae implementation, with architectural comparisons to major Nostr clients and RetroShare. Source was reviewed on 2026-12-12 and the report saved on 2026-12-13; line numbers are point-in-time references. No files were changed during the review and no tests were run. Comparisons use the other projects' official documentation, not independent audits of their code.

## Overall verdict

Hyfae is a **strong experimental engine with several release-blocking correctness and interoperability problems**. It is not sloppy prototype code: key handling, authenticated ingest, media integrity, bounded resource use, cancellation, and contract testing are substantially better than average.

It is currently:

- **Not reliably interoperable with mainstream Nostr conversations.**
- **Not close to RetroShare's privacy model.**
- **More decentralized and ambitious about verified resource sharing than most Nostr clients.**
- **Not ready for broader testing without fixing DM data loss and automatic remote retrieval first.**

## What is genuinely good

- **Shared Go engine across native and WASM.** Business logic is not reimplemented per platform. The Flutter side is mostly presentation, with generated backend contracts and explicit lifecycle handling.
- **Sound cryptographic choices.** Account sealing uses Argon2id + AES-256-GCM with hostile-parameter ceilings; NIP-49 export uses scrypt + XChaCha20-Poly1305. The signer interface exposes capabilities rather than private keys.
- **Authenticated production ingest.** `Engine.DeliverWireEvent` checks the event ID and Schnorr signature before module dispatch, and the production pump uses that seam.
- **Useful resource bounds.** Event-size cap, media byte cap, bounded precache queue, media-cache budget, request cancellation, bounded diagnostic buffers, and foreground admission control are real implementations, not documentation-only claims.
- **Media integrity.** HTTP/WebRTC bytes are verified against their expected hash before adoption. Content verification is treated as a transport invariant.
- **Considerable test depth.** WASM-runtime tests, FFI tests, contract-freshness gates, simulator scenarios, theme-contrast checks, and failure-path tests cover much more than happy-path UI behavior.
- **Unusually candid design records.** Many ADRs explicitly state threat-model limits and rejected options. Some documentation has drifted, but the underlying engineering reasoning is valuable.

---

# Findings

## 1. High: DM identifiers collapse legitimate messages; notification IDs suppress later messages

### Message collision

`backend/pkg/v3/modules/dm/dm.go:164-172` constructs a rumor containing only:

- author,
- kind `8821`,
- content,
- second-resolution `created_at`.

It has no recipient tag and no nonce. Its ID is then derived from those fields.

Consequences:

- The same author sending the same text twice in one second produces the same rumor ID.
- Sending the same text to **different recipients** in the same second also produces the same rumor ID.
- `dm_messages.id` is the global primary key, and `SaveDM` is `INSERT OR IGNORE` (`backend/pkg/v3/repository/sql/queries/dm.sql:1-8`). The later row is silently discarded.

For different recipients, the sender's second local row can therefore disappear or remain associated only with the first conversation, even though sealing to the second recipient proceeds.

### Notification collision

Incoming notifications contain only sender and body (`dm.go:310-320`). The persistent notification ID is:

```text
sha256(module + type + payload)
```

from `backend/cmd/hyfae_ffi/engine.go:1575`.

Two distinct messages from the same person with the same text—seconds, days, or months apart—produce the same notification ID. The second is not stored or forwarded as a fresh alert.

### Delivery-state problem

The send path saves before publishing (`dm.go:181-191`), but `repository.DM` has no delivery state (`repository.go:1215-1231`). On failure:

1. The operation returns an error.
2. The plaintext row remains.
3. The UI does not refresh on the error path.
4. A later refresh displays the unpublished message like any other message.

Ordinary DM publication also bypasses the retry queue: `newNetworkPublisher` returns `network.EnginePublisher{Conn: conn}` at `engine.go:3023`; `DeliveryQueue` is used for coordination traffic, not normal DM delivery.

**Required direction:**

- Add a per-message random nonce tag; include recipient `p` tags as NIP-17 does.
- Include the rumor/event ID in notification identity.
- Add persisted outgoing states such as `pending`, `published`, `failed`.
- Route DMs through durable delivery retry, or explicitly expose that no retry exists.
- Test identical body/same second, identical body/different recipients, repeated body later, and replay of the same event without duplicate alerts.

---

## 2. High: Nostr threading and private messaging form separate, incompatible islands

### NIP-10 replies are not threaded

Every Hyfae comment is emitted as NIP-22 `kind:1111`, including comments on ordinary `kind:1` posts (`comment.go:64,301-351`).

However, ordinary Nostr replies to `kind:1` posts use [NIP-10](https://github.com/nostr-protocol/nips/blob/master/10.md): another `kind:1` event with root/reply markers.

Hyfae recognizes NIP-10 markers for mention suppression and notice routing, but `post.noteFromEvent` (`post.go:4847`) does not populate `ReplyTo` from them. Therefore:

- A Damus/Amethyst-style NIP-10 reply can appear as a top-level post rather than a reply in Hyfae.
- A Hyfae `kind:1111` response may be absent from a NIP-10-based thread view in another client.
- Both clients can show the same root post with materially different conversations.

ADR 0019 deliberately superseded the old NIP-10 path, so this is a design choice—not an accidental typo. It is still a serious interoperability cost and conflicts with the stated reuse-NIP-by-default policy.

**Recommended boundary:** use NIP-10 for `kind:1` discussions and NIP-22 for non-`kind:1` roots, then normalize both into the same internal thread model.

### DMs use NIP-44/59 primitives but not NIP-17 semantics

The cryptography is sensible, but the rumor kind is custom `8821`, not conventional `kind:14`. There are also no NIP-17 room `p` tags, no `kind:10050` DM-relay discovery, and no separate gift wrap to the sender.

The last point matters for recovery: [NIP-17](https://github.com/nostr-protocol/nips/blob/master/17.md) wraps to recipient **and sender**. Hyfae seals only to the recipient. Sent messages consequently exist only in the sender's local SQLite database and cannot be recovered from relays on a new device.

By contrast, Amethyst, Coracle, and Snort document NIP-17 support. Damus's own README still documents the older NIP-04 model, demonstrating that the ecosystem itself is not uniform.

**Decision needed:** either implement NIP-17 fully or explicitly label DMs as Hyfae-only. The current middle position gets ecosystem incompatibility without gaining a clear privacy advantage.

---

## 3. High: automatic media retrieval enables tracking, bandwidth abuse, and SSRF bypasses

### Retrieval happens before visibility or consent

`backend/pkg/v3/modules/media/media.go:200-236` processes `imeta` attachments on delivered `kind:1` and `kind:1111` events and queues background fetches. This does not require the post to enter the viewport or the user to open the attachment. Production installs the HTTP fallback at `backend/cmd/hyfae_ffi/engine.go:870`.

An author can therefore attach a unique URL and learn:

- the reader's IP address,
- when their client ingested the event,
- which relay/author/tag population the reader belongs to.

A stream of unique hashes and URLs can also keep the single precache worker downloading attacker-controlled bodies. The 128 MiB per-fetch cap and 2 GiB cache budget bound individual downloads and retained disk, but **not total bandwidth or request count**. Hash verification prevents corrupted content from being adopted; it does nothing for privacy or bandwidth.

This is more aggressive than Damus's documented behavior of not automatically loading images in the global feed, and it lacks Snort's imgproxy-style intermediary.

### The SSRF check is bypassable

`fetchToTemp` resolves and rejects private addresses, but then uses a default `http.Client` at `backend/pkg/v3/modules/media/http.go:105`.

Two gaps follow:

1. **Redirects:** the default client follows redirects without revalidating the destination. A public URL can redirect to loopback, RFC 1918, link-local, or cloud-metadata addresses.
2. **DNS rebinding:** validation and the actual dial perform separate resolutions. The transport can receive a different, private answer on its second lookup.

The request occurs before hash verification, so a later hash mismatch does not prevent the SSRF request.

`preview.defaultFetch` repeats the same pattern at `preview.go:223-253`. Existing tests cover literal private URLs but not redirects or rebinding.

**Required direction:**

- Enforce public-address validation in the actual dial path, while preserving the original hostname for TLS SNI and certificate verification.
- Revalidate every redirect, or disable redirects for untrusted media/preview retrieval.
- Stop background HTTP fetching for untrusted events by default. Fetch on visibility/explicit action, with per-origin and aggregate byte budgets.
- Offer a user-selected proxy/Tor option if IP privacy is a project goal.

---

## 4. Medium-high: the passphrase protects the key, not private message history

`dm_messages.content` is ordinary SQLite text (`backend/pkg/v3/repository/sql/schema.sql:657-664`). Incoming DM notifications also contain the complete body (`dm.go:310-320`), which is serialized into `notifications.payload`.

There is no application-level database encryption. Consequently, someone who obtains the SQLite file or an unencrypted application backup can read DM history and DM notifications without the account passphrase. Android sandboxing, full-disk encryption, and browser-profile protections mitigate some attacks, but they are different guarantees.

This contrasts with:

- Primal's documented Room/SQLCipher storage.
- RetroShare's documentation describing password protection for its data directory.
- Hyfae's own otherwise strong Argon2id protection of the identity key.

Other Nostr clients vary here; this is not a claim that every mainstream client encrypts every cached event.

**Recommended action:** state this boundary explicitly in the threat model, then encrypt private local state with a device-held data key. Include notification payloads in that analysis; encrypting only `dm_messages` would leave the same bodies in another table. Browser OPFS needs its own explicitly documented threat model.

---

## 5. Medium: “content-free telemetry” is not structurally true

The good part: telemetry is disabled when no `TELEMETRY_URL` is compiled in, and the opt-out path drops pending batches.

The privacy claim fails elsewhere:

- `DiagnosticsStore._add` forwards every diagnostic `message` and `detail` to `TelemetryService.recordDiag`.
- Engine operation errors are copied into diagnostics.
- Real backend errors include dynamic values such as post IDs and complete URLs—for example, post lookup and preview errors.
- `hyfcollect` explicitly allowlists `message` and `detail`, then copies their values without type, length, or content validation (`backend/cmd/hyfcollect/main.go:57-74,201-202`).
- Even with perfect text redaction, operation names such as `dm.send`, timestamps, screen visits, and a persistent install ID reveal behavioral metadata.

The collector test proves that an unknown `payload` field is dropped. It does not prove that private text cannot travel through the allowlisted free-text fields.

**Required direction:**

- Replace dynamic diagnostic text with enumerated error codes and explicitly approved metadata.
- Scrub URLs, event IDs, pubkeys, paths, search terms, and user-supplied strings before telemetry leaves the device.
- Describe the remaining data as behavioral telemetry, not harmless/content-free data.
- Keep the current opt-in/out choice visible; follow ADR 0047's own instruction to revisit default-on before a public beta.

---

## 6. Medium: the telemetry collector is unauthenticated and resource-unbounded

When exposed remotely as intended, `hyfcollect` permits any origin and any client to POST telemetry:

- `Access-Control-Allow-Origin: *`
- no enrollment credential,
- no per-IP or per-install rate limit,
- no daily storage cap,
- only a per-request body limit,
- only `ReadHeaderTimeout`, which does not bound a slow request body.

An attacker can forge operational metrics, append unlimited valid-looking events, fill the collector's disk, or hold handlers with slow bodies. CORS restrictions would not replace server-side abuse controls, but the current wildcard also makes drive-by browser submission easier.

The default `127.0.0.1` bind is safe in isolation; the risk appears when a reverse proxy exposes it for actual browser clients.

**Recommended action:** issue per-tester enrollment tokens, rate-limit by token and IP, cap retained storage, add read/write/idle timeouts, validate every field's type and length, and restrict allowed origins. A static secret embedded in the public app would not provide meaningful authentication.

---

## 7. Medium: releases are built without the test gate, and CI APKs cannot update one another

### Verification gap

`.github/workflows/wasm-pages.yml` builds and publishes tagged artifacts but contains no `make ci`, `go test`, `flutter test`, `flutter analyze`, or WASM test invocation. The comprehensive local gate is therefore advisory rather than a release requirement.

The only app-level relay/media integration test is explicitly report-only:

```dart
try {
  // media call
} catch (e) {
  outcome = 'FAIL $e';
}
debugPrint(...);
```

`frontend/integration_test/relay_media_test.dart:103-117` has no assertion that the outcome succeeded. A broken media flow can print `FAIL` and still pass.

### Android signing gap

The same release workflow generates a fresh “ephemeral” keystore on every run (`.github/workflows/wasm-pages.yml:166-188`). Android's signing model requires the signing key to remain stable for updates. APKs signed by different CI runs will not install as updates to one another; users must uninstall or use a differently signed local build, risking local-data loss.

Amethyst, by comparison, publishes its release-certificate fingerprint specifically so users can verify official APKs.

**Required direction:**

- Run the complete test gate before any tag publish job.
- Make relay/media integration fail on a failed outcome.
- Use a stable release key protected as a CI secret, or stop presenting ephemeral-key APKs as updateable releases.
- Resolve the documented ~1-in-3 FFI teardown flake, or remove that warning if the recent test changes already fixed it. At present, documentation and release confidence disagree.

---

## 8. Engineering debt: large dependency hubs and semantic documentation drift

The module boundaries are good, but several implementations have grown beyond them:

- `post.go` is roughly 4,800 lines and `Post` carries feed construction, publishing, ingest, reads, pins, moderation, trust, aliases, backfill, media effects, profiles, and notification dependencies.
- `cmd/hyfae_ffi/engine.go` is roughly 4,100 lines with package-level network/lifecycle state, pump orchestration, notification persistence, configuration, and request dispatch.
- `network/backfill.go` alone is about 109 KB.

The many optional interface widenings and nil-degraded paths make feature combinations difficult to reason about. Some security controls also fail open: DM and comment ingest admit traffic when the trust engine cannot be read. That favors availability, but under load or storage failure it disables the abuse boundary exactly when it is most needed.

Documentation has also drifted:

- `README.md` and `docs/architecture.md` still describe an optional libp2p/Yggdrasil swarm and dual Nostr/Yggdrasil identity, while ADR 0012/0051 say the swarm was retired.
- `CONTEXT.md` calls ADR 0054 the latest despite 0055 and 0056 being present.
- Generated API/ERD freshness tests cannot detect this class of semantic drift.

Split these files along their existing responsibilities—ingest, feed composition, lifecycle, publishing, and pump orchestration—rather than launching a unified rewrite. ADR 0054's rejection of a unified sync protocol is reasonable; the problem is file responsibility, not lack of another abstraction layer.

---

# Comparison with mainstream Nostr clients and RetroShare

| Area | Hyfae | Major Nostr clients | RetroShare |
|---|---|---|---|
| **Network model** | Relay-first events, NIP-65 discovery, custom want/fetch protocol, WebRTC media | Primarily relays/outbox; Primal optionally uses a caching service and privacy proxy | Authenticated friend-to-friend mesh, DHT/NAT traversal, optional Tor/I2P |
| **Conversation compatibility** | NIP-22 only; NIP-10 not reconstructed; custom DM rumor | Amethyst supports NIP-10/22/17; Coracle and Snort support NIP-17; Damus documents older NIP-04 | Native chat, mail, forums, channels; no Nostr interoperability |
| **Privacy** | Public trust shares, automatic remote fetches, no Tor/proxy path, plaintext DM cache | Nostr metadata is also exposed; Snort uses imgproxy, Primal offers a caching proxy, Damus limits global-feed image loading | Stronger baseline: TLS to authenticated friends, circles, pseudonymous identities, anonymous tunnels; Tor remains optional, not automatic anonymity |
| **Media/resource sharing** | Hash-verified WebRTC + Blossom, contribution ledger, WoT-based serving | Mostly Blossom/NIP-96/CDN/media proxies; little client-to-client resource sharing | Mature multi-source swarming and anonymous tunneled transfers |
| **Identity/key custody** | NIP-06, NIP-49, local vault, browser NIP-07, multiple accounts | Amethyst adds NIP-46/55; Coracle supports extensions and nsecbunker; several support NIP-49 | PGP node identity, multiple locations, separate signed or anonymous GXS identities |
| **Moderation/trust** | Distinctive per-tag, two-axis trust and viewer-local moderation | Snort/Coracle have social-graph/WoT filtering and recommendations; NIP-32 labels are more common | Friend admission, GXS reputation, identity bans, and visibility-restricting circles |
| **Architecture** | Shared Go engine on native/WASM, strong contract tests, weak release enforcement | Mature platform-specific clients; Primal trades some centralization for speed and usability | C++/libretroshare with plugins and a long operational history; primarily desktop-centric |
| **Economics** | Deliberately no zaps; resource sharing is the anti-free-rider mechanism | Zaps are central to Damus, Primal, Amethyst, and Snort | No Nostr-style payment dependency |

## Where Hyfae is ahead

Its **topic-scoped trust model and verified resource-sharing layer are the real differentiators**. Most Nostr clients do not attempt anything comparable. Its shared native/WASM engine is also architecturally cleaner than maintaining separate protocol implementations per platform.

Primal's caching architecture can provide speed and optional IP shielding, but it introduces a service users must trust. Hyfae's local engine avoids that dependency. Likewise, verified WebRTC/Blossom retrieval is more decentralized than ordinary CDN-only media delivery.

## Where it is behind

- Mainstream Nostr clients are substantially ahead in **interoperable messaging, remote-signer choices, relay-auth support, and release maturity**.
- RetroShare is ahead in **private-group boundaries, metadata minimization, pseudonymous identities, offline private communication, and anonymous file distribution**.
- Hyfae's public trust graph is intentionally more transparent, but it also reveals more detailed social judgment than an ordinary public follow list.

The best path is **not** to copy every mainstream feature or adopt zaps against the project thesis. Preserve the per-tag trust and resource-sharing work, but adopt standard NIP-10/NIP-17 interoperability and RetroShare-inspired privacy boundaries.

**Priority order:** DM identity/delivery integrity → NIP-10/NIP-17 interoperability → remote-fetch privacy/SSRF → plaintext private storage → telemetry/collector controls → release gating/signing → decomposition and documentation cleanup.

---

# External comparison sources

- Nostr: [NIP-10: Text Notes and Threads](https://github.com/nostr-protocol/nips/blob/master/10.md), [NIP-17: Private Direct Messages](https://github.com/nostr-protocol/nips/blob/master/17.md), [NIP-22: Comment](https://github.com/nostr-protocol/nips/blob/master/22.md), [NIP-65: Relay List Metadata](https://github.com/nostr-protocol/nips/blob/master/65.md).
- Clients: [Amethyst](https://github.com/vitorpamplona/amethyst), [Damus](https://github.com/damus-io/damus/blob/master/README.md), [Coracle](https://github.com/coracle-social/coracle), [Snort changelog](https://snort.social/changelog), [Primal Android](https://github.com/PrimalHQ/primal-android-app), [Primal network settings](https://primal.net/settings/network).
- RetroShare: [official overview and technical specifications](https://retrosharedocs.readthedocs.io/en/latest/), [friend-to-friend model](https://retrosharedocs.readthedocs.io/en/latest/about/about), [topology](https://retrosharedocs.readthedocs.io/en/latest/concept/topology), [identities, circles, reputation, and file sharing](https://retrosharedocs.readthedocs.io/en/latest/user-guide/interface), [account/data-directory setup](https://retrosharedocs.readthedocs.io/en/latest/user-guide/first-steps).
- Android release signing: [Android app signing documentation](https://developer.android.com/studio/publish/app-signing).
