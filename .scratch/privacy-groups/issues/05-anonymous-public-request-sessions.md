# 05: Anonymous public request sessions

Status: proposed
Type: design
Blocked by: 01, 04

## Goal

Let public-content discovery and fulfillment avoid disclosing the requester's
long-term account pubkey. This is requester pseudonymity, not query
confidentiality or relay-level IP anonymity.

## Required design

- Prefer valid events signed by a fresh ephemeral keypair per logical request
  session over literally unsigned Nostr events. Ordinary direct-relay `REQ`
  remains the unsigned-at-application-layer option where no social-DHT want
  propagation is needed.
- Retain the ephemeral key for replacement/retraction and destroy it when the
  request closes. Define persistence for standing/offline requests.
- Cover the complete lifecycle: WantList, Have correlation, FetchRequest,
  replacement/retraction, fulfillment, response listeners, and any media
  resolution. A later account-signed fetch must not re-link the request.
- Use random handles and existing SeenOn response provenance; do not add an
  account-specific or requester-selected delivery destination.
- Separate anonymous response leases/subscriptions from identified account
  traffic where connection reuse would trivially correlate them.
- Do not publish account presence, capabilities, forwarder acknowledgments,
  or follow-observed evidence under the ephemeral requester.
- Restrict anonymous requests to public content and anonymous/unknown
  serving class unless a separate anonymous membership credential exists.
- Replace per-pubkey anonymous allowances, which are Sybil-able, with a
  justified responder-wide, room/token-based, or equivalent abuse-control
  design. Measure shared-pool exhaustion and duplicate-amplification risks.
- Decide whether response IDs need encryption to the ephemeral key. Record
  the cost to current public Have/fulfillment duplicate suppression.
- Document that query text, authors, IDs, tags, timing, and relay IP metadata
  remain visible unless other layers protect them. Transport session reuse
  can also link ephemeral requests.

## Acceptance

- Two separate logical requests contain no cryptographic account link, while
  replacement/retraction remains authenticated within one request session.
- No identified want, fetch, media signal, acknowledgment, or subscription is
  emitted as a side effect of completing the anonymous request.
- Anonymous serving cannot mint a fresh allowance by rotating keys and
  cannot exercise the account's trusted/circle privileges.
- The wire design states the exact guarantee and does not call it private
  search or protection against a global timing observer.
