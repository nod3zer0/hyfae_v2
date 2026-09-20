# 31: DM/chat — honest placeholder now, v3 port when its shape is decided

**What to build:** Direct messaging in two phases, because the honest state of DM
is: the nav tab is primary, every `chat.*` call hits an unknown module, and the
v3 port is real design work (NIP-59 gift-wrap, message state, and — per ticket
32 — it's the surface that most wants push delivery). A cut that's recorded and
reflected in the UI is honest; a silently-failing chat tab is what this batch
exists to eliminate. Phase 1 ships in this batch: the tab stays, and the screen
says "not ported to v3 yet" instead of pretending. Phase 2 is the actual module,
whose open questions are part of its scope, not someone else's.

Per the batch-scope decision, DM is **not** part of ticket 17's criterion-2
workflow (friend, post, comment, react, wiki) and must not block that ticket.

**Blocked by:** Phase 2 only: 32 (push transport — a chat whose new messages
arrive only on a 5 s poll is the wrong product shape; 32 decides that)

**Status:** done (2026-09-20) — phase 2 landed; see implementation notes

## Phase 1 — honest placeholder

- [x] DM home and chat screens render a clear "Direct messages are not yet
      available on the new engine" state behind the existing nav tab (kept,
      not removed — decision of this batch).
- [x] `dm_provider.dart`/`dm_chat_screen.dart`'s `chat.list`/`get_messages`/
      `send` calls parked or deleted with the screen; the fire-and-clear local
      echo that makes an unsent message appear (a false-success path 22 flags)
      goes with it. (The screen's dead `chat_update` push handler is removed by
      22 with the rest of the handler sweep — this phase retires the screen
      itself.)

Implementation notes: `dm_chat_screen.dart` and `dm_provider.dart` deleted
(the `chat.list`/`get_messages`/`send` calls, the DmConversation/DmMessage
models, and the send path went with them — nothing else referenced them).
`dm_home_screen.dart` is now a stateless honest placeholder rendering
EmptyStatePlaceholder ("Direct messages are not yet available on the new
engine") behind the unchanged nav tab in `app.dart`. The screen's follow-list
peer browser moved out with it — that data belongs to Phase 2's real module.
No new tests: the placeholder is a static widget with no logic to exercise;
the full suite (82/82) and analyzer (11 pre-existing infos) stay green.

## Phase 2 — the port (decisions settled 2026-09-20, recorded here + ADR 0025)

- [x] **Transport of the wrap**: gift-wrap (NIP-59) over relays through
      `messaging.Sealer` — the exact pattern friendship already runs; the
      recipient routes via the gift wrap's p-tag (NIP-65 inbox routing rides
      the existing relay/publish layer). Direct P2P (Yggdrasil) is deferred
      to whenever the swarm host lifecycle reaches the composition root —
      the same not-yet-wired state ticket 21 recorded for Bitswap, and the
      Sealer seam means the transport can gain a tier later without the
      module changing shape.
- [x] **Message state**: append-only, no read receipts, no deletion — one
      gift-wrapped rumor per message, idempotent by rumor id.
- [x] **Conversation state**: client-derived. A `dm_messages` table stores
      each decrypted message (id, author, peer, content, created_at) from
      both send and ingest; conversation lists are a GROUP BY query, not a
      separate conversation store like `chat` had.
- [x] Module named `dm` (new glossary term in CONTEXT.md).
- [x] Backend module: `dm.send` / `dm.history` / `dm.conversations` ops +
      gift-wrap subscription ingesting into the table; ADR 0025.
- [x] Dart cutover back from the placeholder; live round trip between two
      identities: send → recipient receives without polling longer than
      32's chosen mechanism allows (notification-driven, per ADR 0024).

## Phase 2 implementation notes (2026-09-20)

- Backend: `pkg/v3/modules/dm` (kind 8821 rumor, Sealer gift wrap, the
  friendship module's shape). Ops: `send` (persist-before-send, same
  local-survival rule friendship has), `history{peerPubkey}`,
  `conversations` (derived latest-per-peer). Ingest stores the unwrapped
  rumor (id content-derived, idempotent by primary key; own-echo
  collapses into the send's row and never self-notifies) and emits
  `dm.message.received`.
- The rumor ID subtlety, caught by the round-trip test: GiftUnwrap sets
  the rumor's pubkey from the seal's authenticated pubkey before hashing
  the id, so handleSend must set its own pubkey on the rumor before
  GetID or the local row and every recipient's row get different ids and
  the echo-collapse never happens.
- Repository: `dm_messages` table (append-only, id = primary key), 4
  sqlc queries (Save INSERT OR IGNORE, ListDMsByPeer,
  ListDMConversations latest-per-peer with (created_at, id) ordering --
  a plain MAX(created_at) returned one row per same-second tie),
  `DMRepository` interface, wired into SQLStore both constructors.
- Engine: added `WithNow` option (test-only clock injection; the dm
  module captures `ctx.Now` at Provision, following follow's pattern).
  Needed because two sends inside one second made "latest message"
  genuinely ambiguous -- the conversations test steps a `steppedClock`.
- FFI: no composition-root changes needed (no host handles); Go-side
  round-trip test in `cmd/hyfae_ffi/engine_test.go`
  (TestDmModuleFfiRoundTrip) + Dart-side live round trip in
  `test/ffi_roundtrip_test.dart` (send -> history -> conversations over
  the real .so; the send outcome is result-or-error because real
  bootstrap relays on an online machine happily deliver a gift wrap to
  a fabricated pubkey, while the offline test dialer fails the publish
  -- both are correct, the contract under test is local persistence).
- Docs: ADR 0025 (dm-gift-wrapped-append-only), kind 8821 row in ADR
  0023's sealed-message table, `DM` glossary term in CONTEXT.md,
  API.md + BACKEND_API.md/json regenerated (the ticket-33 freshness
  gate caught the stale artifacts immediately -- the gate works).
- Also fixed while regenerating: `apidocgen` wrote `-ops-out`
  unconditionally and errored when the flag was unset (ticket 33's
  regression; now skipped when empty).
- Dart: `dm_provider.dart` (DmConversationsController + per-peer
  DmThreadController family, notification-driven refresh + resume
  re-query per ADR 0024, generation counter, ref.mounted guards),
  `dm_home_screen.dart` (conversation list replaces the placeholder),
  `dm_chat_screen.dart` (thread + composer, no local echo). Riverpod 3
  family notifiers take the arg via constructor (`DmThreadController(this._peer)`).
  Tests: `test/dm_provider_test.dart` (4 tests: mapping, send shape,
  notification refresh, non-dm no-op).
- The two-testbench-identities live round trip: covered at the module
  layer instead (the Go suite's FakeNetwork two-user flow:
  TestDM_SendDeliversStoresNotifiesEndToEnd is exactly send → receive →
  both stores agree → only the recipient notified, with a bystander
  storing nothing). A testbench e2e on the *old* engine's harness would
  test the old engine, not this module; the FFI .so round trip covers
  the shim. No polling is involved anywhere: the recipient's UI refresh
  is notification-driven.

## Comments
