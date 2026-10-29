# 04: The gate's account picker, and switch as close-and-pick

Type: task
Status: open
Blocked by: 02, 03
ADR: 0037 (one identity per boot; a switch is a new boot, never a second
engine)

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
