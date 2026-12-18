# Outbound sharing and anonymous shared-link reading

Status: implementing

## Product behavior

Every post has a Send action covering: Hyfae DM, copy post link, copy author
npub, platform share where supported, and media save where bytes are available.
Links use `nevent1` (NIP-19) with author and relay hints. A link opens the
installed app where the operating system supports that association; otherwise a
static wasm client resolves the event from relays without creating an account.

## Contracts

- DM content remains user-visible text. Post references are structured in the
  signed DM rumor and local row, never inferred from prose.
- References carry no private delivery destination or authorization. A receiver
  resolves them through the ordinary public-content fetch path.
- NIP-19 event pointers include only the event ID, author, and relay URLs the
  local node can substantiate. Invalid or absent hints do not fail the share.
- Anonymous browsing reads public content only, uses no account key, and never
  claims query/IP anonymity. Writes require an explicit account action.
- Anonymous media uses the existing local -> relay-signaled WebRTC -> HTTP
  ladder and a per-session request key; no persistent identity is copied.
- Every artifact derived from private content inherits its audience. Nothing in
  this feature treats a CID or event ID as an access-control boundary.

## Milestones

| # | Ticket | Blocked by |
|---|---|---|
| 01 | Post references and outbound share actions | — |
| 02 | Multiple verified media fallback URLs | — |
| 03 | Signed-out engine read mode and anonymous resolve operation | 01 |
| 04 | Shared-link app route and wasm landing route | 03 |
| 05 | Native OS link associations and custom scheme | 04 |
| 06 | Browser two-party media transfer proof | — |

Tickets 05 and 06 do not block the useful read/share flow. Anonymous session
lifecycle, abuse budgets, and complete request pseudonymity follow
`.scratch/privacy-groups/issues/05-anonymous-public-request-sessions.md`; this
feature does not declare that larger design complete.

## Verification

- Go DM wire/storage round trips, including recipient resolution.
- Dart NIP-19 golden vectors and malformed-input rejection.
- DM composer/history and share-action widget tests.
- Media fallback ordering, all-candidates-exhausted behavior, and hash-gate tests.
- Anonymous engine tests for operation allowlisting, missing events, relay hints,
  media signaling key lifetime, and forbidden content writes.
- Focused native and wasm builds; actual deep-link routing needs device evidence.
