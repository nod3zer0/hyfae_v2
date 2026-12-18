# Privacy groups over follows (parked — do not build before the thesis deadline)

Owner note, 2026-11-14, recorded from a live session so it survives:

> For the future privacy update. We should keep the follows but add the
> ability to create groups (close friends, work friends, etc.) and let
> users add modifiers to these (share only to this group, apply only
> for those, etc.).

## Reading this against what exists

- **Follows stay the base graph** — every trust, feed, and
  convergence mechanism keys on them; groups are a layer over, never a
  replacement (this is also why the parked want-broadcast privacy work
  in ADR 0048 waited for circles rather than changing the follow set).
- The domain language already reserves names for this: **SharedCircle**
  (mutual-consent, shared-key private group) and **CircleConfig /
  CirclePolicy** in CONTEXT.md; the network-resilience deferred section
  names "a parked, RetroShare-style circles scoping mechanism."
- The modifier semantics the owner names map to two different planes:
  - **Audience modifiers** ("share only to this group") = the SharedCircle
    publish path (NIP-59 gift-wrap to members, kind 10002-style relay
    scoping) — the privacy boundary.
  - **Filtering modifiers** ("apply only for those") = PersonalLens-style
    view scoping — a group used as a WoT-derived filter set, a
    guardrail not a privacy boundary.

## Do not do yet

Filed as parked scope. Any wire-format decisions (group kind number,
membership event shape, modifier grammar) belong to a future grilling
session when circles are picked up deliberately — nothing here should
leak speculative fields into current events.

## Expanded design direction (2026-12-18)

Status: design capture only. The tickets below are proposed, not approval to
implement or unpark the feature.

### Product boundary

- A persistent pseudonymous identity is desirable. Trust, invitations,
  vouches, and circle standing attach to that pubkey; the privacy goal is
  unlinkability from the real-world person, IP address, device, and external
  accounts, not identity-free operation.
- Public posts and the public tag feed remain fast, public, relay-backed
  rooms. Circles add explicit audience and serving boundaries; they do not
  make the whole product private or replace follows.
- Circle membership is manually curated. Public/expertise WoT may suggest
  contacts but never silently grants membership, rank, or access. This
  supersedes any implication above that a lens must be WoT-derived.
- Tags answer "what is this about?" Circles answer "which people?" The UI
  distinguishes posts **from** a circle's authors (a lens over visible posts)
  from posts **to** a shared circle (an audience-bound circle feed).
- Private commerce/e-shop workflows remain a separate product concern. This
  work may provide reusable identity, encryption, routing, and policy
  primitives, but does not specify checkout, payment, or dispute flows.

### Scope invariants

1. Every derived artifact inherits its content audience: wants, Haves,
   fetches, referrals, relay hints, media discovery, media bytes, cache
   indexes, previews, notifications, and backfill.
2. Resource-sharing policy can narrow service but can never widen the
   content's original audience. A CID is not an access-control boundary;
   private media requires encryption and authorized serving.
3. Public rendezvous remains public. Circle rendezvous is partitioned and
   never falls back to public rooms unless the circle explicitly accepts the
   weaker metadata boundary.
4. Stable, well-connected volunteers host encrypted one-to-many rooms and
   replicas. Phones and NATed nodes consume them through outbound sessions;
   no device is required to be publicly reachable for correctness.
5. Anonymous public requests detach the long-term account key, but do not
   hide the query or provide global-adversary anonymity. Circle-authorized
   requests additionally need membership evidence and Sybil-resistant
   service budgets.
6. Circle rules are deterministic local policy, not blockchain contracts.
   Honest-client rules are not confidentiality enforcement; read access needs
   epoch keys and/or a private relay.

### Tickets

| # | Ticket | Blocked by |
|---|---|---|
| 01 | Privacy threat model and metadata budget | — |
| 02 | Metadata minimization and persona hygiene | 01 |
| 03 | Local and shared circles | 01 |
| 04 | Scoped propagation, circle rooms, and device roles | 02, 03 |
| 05 | Anonymous public request sessions | 01, 04 |
| 06 | Native Tor/I2P transport with fail-closed network planes | 01, 02 |
| 07 | Circle invitations, vouches, ranks, and access tiers | 03 |
| 08 | Deterministic circle charters and automatic governance | 07 |
| 09 | Turtle-style forwarded retrieval | 05, 06 |
| 10 | Adversarial privacy and anonymity validation | 04, 06, 08, 09 |

### Honest guarantee boundary

Tor/I2P can protect source-IP visibility but do not prevent end-to-end timing
correlation, blocking, malicious members, device compromise, or behavioral
re-identification. Replaceable/ephemeral relay events may still be archived.
Small circles reduce observer count while also reducing anonymity sets. No
"safe for a totalitarian-government threat model" claim is allowed without a
separate adversarial evaluation and explicit residual-risk statement.
