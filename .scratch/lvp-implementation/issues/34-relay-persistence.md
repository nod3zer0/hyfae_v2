# 34: Relay persistence — pinned relays survive restart

**What to build:** The storage layer ticket 23's wire work exposed as missing.
`relay.add`/`remove`/`set_type` mutate only the in-memory `NetworkView`
(`PinRelay` writes a map at `netview.go:107`); the `Store` interface
(`repository.go:418`) has no relay repository at all, so every restart builds
a fresh view, Convergence falls back to `DefaultBootstrapRelays`, and the
user's configured relays, their types, and their `isCustom` flags vanish —
observed live: "upon restart the configured relays vanish." This ticket makes
manual relay configuration durable, mirroring how `friendship` already
persists (repo resolved at Provision, write-through on every mutation).

**Blocked by:** 23 (landed — the module whose state needs persisting)

**Status:** done

- [x] `RelayRepository` added to the `Store` interface (and the sql store):
      `Upsert(ctx, relay)` / `Delete(ctx, id)` / `List(ctx)`, one `relays`
      table (id = URL today, `relayType` int, no pinned column — every row
      *is* a pin; auto-managed convergence relays are never written).
- [x] `relay` module Provision: resolve `ctx.Store.Relay()`; `Validate`
      rejects a nil store (same discipline as friendship).
- [x] `handleAdd` writes through: `PinRelay` + `Connect` (existing) +
      `Upsert` — the persist happens before the connect so a dial failure
      still leaves a durable record convergence will keep retrying.
- [x] `handleRemove` writes through: `UnpinRelay` + guarded `Disconnect`
      (existing) + `Delete`.
- [x] `handleSetType` writes through: re-pin (existing) + `Upsert` with the
      new type.
- [x] Restore path: the FFI root (or the module's own first `list`) re-pins
      from the store after `InitEngine` builds the view — decide which;
      the FFI root is likely wrong (it must not know relay semantics), so
      prefer the module re-pinning at Provision + connecting, before
      Convergence's first tick replaces `DefaultBootstrapRelays`.
- [x] Store-failure policy: a failed `Upsert` must surface as an error event,
      not silently succeed in memory only — otherwise the same class of
      silent-divergence bug this project keeps filing tickets about.
- [x] Regression test: add through the module → `ShutdownEngine` →
      `InitEngine` on the same dataDir → `relay.list` shows the relay with
      `isCustom: true` and its type intact.
- [x] API.md regenerated if any request/response shape changes (none
      expected — this is storage, not wire).

## Comments

**2026-09-19 — filed.** Found by the user right after ticket 23 landed:
the module works over the wire but every mutation dies with the process.
Design sketch in the conversation: write-through on all three mutations,
restore at Provision. Deliberately *not* in scope: NIP-65 relay-list
publication (other peers learning our relay choices) — that's a separate,
heavier, Nostr-native mechanism to file if the need shows up.
