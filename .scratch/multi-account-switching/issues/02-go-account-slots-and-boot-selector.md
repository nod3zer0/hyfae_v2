# 02: Go - account slots keyed by pubkey, and a boot that names one

Type: task
Status: resolved 2026-10-30 - slots, selector, picker listing and cache hook in; browser storage is 03, picker UI is 04
Blocked by: 01
ADR: 0037 (passphrase stays a boot-time input), 0040 (sealing tiers unchanged)

## Why

Everything multi-account bottoms out here: the account package still answers
"the one account on this device" (`accountFor`), the `account-exists` refusal
means "this device has an account", and the node DB's default DSN is
`<dataDir>/hyfae_v3.db` with no notion of whose node it is. Until the engine
can hold N envelopes and be told which one a boot means, the browser storage
(03) and the picker (04) have nothing to point at.

## Scope

Backend only (`backend/pkg/v3/account`, `backend/cmd/hyfae_ffi`).

- **Slot layout, uniform from the first account** (01 decision 2: no
  migration, no installs). The sealed envelope's home moves from its current
  single-slot path under the data dir to `dataDir/<pubkey8>/`. Whatever file
  name the envelope has today keeps it - only the directory above it gains a
  subject.
- **Slot record.** Beside the envelope, a sidecar JSON (same directory):
  `mode` (local | extension), `displayName`, `avatarUrl` - the last two
  cached per 01 decision 1, rewritten on every unlocked profile set/fetch,
  empty until then. A marker slot is this record with no envelope.
- **A slots listing op** for the picker: the engine, while locked, can read
  slot records (they are deliberately public data) and answer pubkey, mode,
  cached name/avatar per slot. No passphrase crosses anything to get this
  list.
- **Boot selector.** The FFI boot config (`config.account*` inputs in
  engine.go's `accountFor` path) gains an optional target pubkey. Unlock opens
  THAT slot's envelope; a selector naming no slot is an error the gate can
  show, not a silent pick. With one slot and no selector, today's behavior is
  kept exactly - the upgrade from one account must not teach existing flows a
  new required field they cannot know.
- **The guard gets a subject.** `account-exists` stops meaning "this device"
  and means "this pubkey": create/restore/import refuse only when the
  resulting identity already has a slot, and the refusal says which.
- **DB DSN default.** When the config leaves `DbDsn` empty, the engine's
  default becomes `dataDir/<pubkey8>/hyfae_v3.db`, computed after the account
  is opened (it cannot know the subject before the envelope opens). An
  explicit `DbDsn` keeps winning - tests and the browser worker both pass
  their own.
- **Profile-write hooks the cache.** The identity/profile module's set and
  fetch refresh the slot sidecar, so the picker next boot shows what the
  relays were last told.

## Boundaries

- Sealing, the vault tier, scrypt parameters, and what crosses the FFI
  boundary are untouched (01: out of scope).
- No concurrent engines, no merged anything; a boot still opens exactly one
  identity (ADR 0037).
- The browser tier's storage is 03; this ticket is the Go half and the
  selector contract 03 codes against.

## Resolution notes (2026-10-30)

- Native layout is `dataDir/<pubkey8>/identity.sealed.json` plus a `slot.json`
  record beside it; `fileKeyStore` gained `Slots`/`Load(p8)`/`Persist(slot,
  blob)` and the record is merged on re-seal so the picker cache survives a
  passphrase change. No migration: a pre-ticket-05 root envelope is simply not
  a slot (01 decision 2).
- The listing is a free-standing FFI export, `hy_slots_json(dataDir)`, not an
  engine op: a locked boot has no engine to op against. It reads only slot
  records; read errors come back in the JSON rather than failing the ABI.
- The boot selector is `config.accountPubkey`; `chooseSlot` maps the three
  outcomes onto reasons: one slot and no selector unlocks as before, several
  slots and no selector is `choose-account` (new vocabulary), a selector naming
  nothing is `no-such-account` (new). Both reasons are pinned in
  `pkg/v3/account`'s wire-vocabulary tests.
- `account-exists` now guards the key, not the device (adopt first, compare
  pubkeys second); a p8 collision with a different key is an honest `storage`
  refusal, never a silent merge.
- Default DSN is `dataDir/<pubkey8>/hyfae_v3.db`, computed after the account
  opens; explicit `DbDsn` still wins.
- The picker cache is a profile-module hook (`AttachSelfProfileCache`), fired
  on set and on ingest of self's kind-0; the engine composition root wires it
  to `cacheSlotProfile`. The js twin publishes a `hyfaeSlotProfile` global for
  03's bridge to persist.
- The js tier stays gap-safe: `browserKeyStore` synthesizes one slot from the
  preloaded blob, `sealedKeyGlobal` keeps its plain-string payload so the
  current bridge keeps working until 03 widens the packet and the bridge
  together.
- Verified: `go build ./...`, `GOOS=js GOARCH=wasm go build -tags nop2p`,
  vet both tiers; `go test ./cmd/hyfae_ffi ./pkg/v3/account
  ./pkg/v3/modules/profile` and `go test ./pkg/...` (hyfsim excluded) all
  pass.
