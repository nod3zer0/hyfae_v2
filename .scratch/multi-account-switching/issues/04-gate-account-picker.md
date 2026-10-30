# 04: The gate's account picker, and switch as close-and-pick

Type: task
Status: resolved 2026-10-30
Blocked by: 02, 03
ADR: 0037 (one identity per boot; a switch is a new boot, never a second
engine)

## Resolution

- **The seam** (`account_store_seam.dart` + `account_slot.dart`). A new
  `listAccountSlots()` answers `AccountSlot` records from the tier's store:
  web crosses the bridge's public slot projections (03), native asks the
  engine library itself through a defensive `hy_slots_json` binding (02), and
  neither tier treating "cannot read" as anything but "no list" - beta hosts
  get the pre-picker gate verbatim. `accountSlotsProvider`
  (`account_slots_provider.dart`) is the gate's autoDispose FutureProvider
  over it, so a post-boot listing re-reads.
- **Picker-first gate** (`account_gate.dart`). A listing of one or more opens
  `locked` (and any count-dependent reason) on the list; zero listings -
  including an unreadable store - keep the old form. `choose-account` and
  `no-such-account` are picker ALWAYS, even with an empty list (the add row
  is what a zero-row picker is for), and `no-such-account` re-asks a fresh
  listing so a record abolished between tap and boot cannot stay tappable.
- **Unlock.** A local slot narrows to its own passphrase form, with an
  identity line above the field naming WHICH account it opens (the miss a
  one-account design never notices); the boot carries the slot's pubkey as
  the selector. A marker slot boots from the tap itself, custody sentence on
  the row, and the bridge's handshake refusals surface as gate failures
  through `wasm_hyfae_engine`'s `[hyfae]`-prefixed error mapping rather than
  the mock banner. A wrong passphrase stays narrowed with the text kept -
  the refusal answers the field the reader stands in.
- **Add account.** The plus row reveals create/restore/import unchanged
  inside, with "add another account" copy instead of the cold-device copy
  and an "all accounts" road back; the back link is offered wherever the
  listing is non-empty.
- **DSN on native.** `BootRequest` carries `accountPubkey8` and
  `ffi_hyfae_engine` passes `dataDir/<pubkey8>/hyfae_v3.db` explicitly once a
  slot is named; the Go default stays the create/restore fallback.
- **Switch.** The menu's one log-out tile now names its destination ("this
  device's accounts"): the close IS the switch (01 decision 3), no second
  verb.
- **Tests.** `account_picker_gate_test.dart` pins list-first, narrowing,
  marker tap-boots, the re-list, the add row and the one-account rule;
  `account_gate_test.dart` gained a mocked `path_provider` channel, not a
  seam override, because an unmocked channel never replies under
  flutter_test (it hangs, rather than erroring - the none-tier comment that
  claimed otherwise is corrected) and every count-dependent reason would
  wait forever. The listing settle logic reads non-refreshing data only:
  an invalidated provider keeps vending its stale list while it refetches,
  which is exactly what a re-list must not pin. New copy is English-only
  with the Czech debt recorded in `untranslated.json` and the guard ratchet.

## Why

01 decision 3 puts the picker on the gate and the everyday verbs behind it;
01 decision 1 says what a row may show; the 2026-10-29 logout flow
(`frontend/lib/src/app/logout_flow.dart`) already built the close a switch
reuses. This ticket is the reader-facing half of multi-account: the one
screen where "which of these is you" is asked.

## Scope

Flutter, in `frontend/lib/src/app/` (gate, picker) and the bootstrap seam.

- **Picker-first gate.** When the listing op (02/03) answers ≥1 slot, the
  locked gate opens on the account list, not the bare passphrase form. Zero
  slots keeps today's create/restore gate verbatim.
- **Rows.** One row per slot: the app's ONE avatar component (cached avatar
  URL, fallback when unset or unreachable), the cached display name, and the
  truncated npub when neither is set. A marker slot's row adds the custody
  sentence - "signed by your browser extension" - so the list never claims a
  key this device does not hold (01 decision 4).
- **Unlock.** Tapping a local slot narrows to that slot's passphrase form,
  and the boot request carries the selector from 02/03. Tapping a marker slot
  re-runs the extension handshake, no passphrase at all.
- **Add account.** The plus row at the list's bottom reveals create, restore
  and import - the gate's existing three flows, unchanged inside, each
  ending in a new slot (and create still ending in phrase -> name -> tour).
- **Switch.** Inside a session, "switch account" is closeSession to the gate
  with the slot list there to answer - never a second engine, never a live
  handoff (01 decision 3, ADR 0037). The menu tile's words have to be exact
  about which of the two the tap does.
- **DSN on native.** The Dart bootstrap passes the per-slot `DbDsn`
  (`dataDir/<pubkey8>/hyfae_v3.db`) explicitly once a slot is chosen, so the
  engine default is a fallback, not the plan.

## Boundaries

- The listing must work fully locked: it reads slot records (public data),
  and fetching anything from relays while locked is out of scope.
- Picker rows never fetch kind-0; the cache written while unlocked (02/03)
  is the only source. An offline avatar is a fallback monogram, not a retry
  storm.
- No editing from the picker (rename/remove-this-account are their own
  ticket; the picker selects).
