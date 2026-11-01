# 01: Log out is a no-op in extension identity mode

Type: task
Status: claimed
Blocked by: (none; 03 builds on the same seam)
ADR: 0027 (signer capability), 0037 (boot-time passphrase)

## Why

Owner report 2026-11-01: "logout is not working" - after confirming
the dialog the app stays exactly where it was. The mechanism is in
`web/hyfae_bridge.js` (~402-472): at init, when the stored identity
mode is `extension`, the bridge calls `window.nostr.getPublicKey()`
and boots the node under the extension **regardless of what
credentials the boot was asked for**. `app.dart`'s `_logOut()` is
`_engine.shutdown()` + `_boot()` with `BootRequest.unlockExisting`
(empty passphrase) - on the web tier with extension mode stored, that
re-boot answers through the extension and the reader is back in the
feed they just asked to leave. The Log out button is a no-op by
construction for extension accounts.

## Scope

- Log out must produce a state that shows the gate and KEEPS showing
  it until an explicit act - across the re-boot AND across a later
  reload. The stored identity choice must not silently undo the
  reader's own "close this session".
- Mechanism to decide in the ticket (owner decision 3 in the spec
  shapes it): a hold flag in the bridge's storage that init consults
  next to the mode, cleared only by a gate answer (03's extension
  row). A boot that finds mode=extension + held boots credential-less
  and answers `locked`.
- Local-mode logout stays exactly as today (it already lands on the
  gate - this ticket must not touch it).
- The confirm dialog's wording stays honest for both tiers.

## Boundaries

- Not the reload-persistence design (ticket 02).
- Not moving the extension choice onto the gate (ticket 03) - 01 only
  has to make the hold real; 03 gives it a way back.

## Resolution

Shipped 2026-11-02.

- The hold is one IndexedDB key: `sessionHeld` in the bridge's `kv` store,
  written by the new `holdSession()` (`web/hyfae_bridge.js`) and consulted by
  `init()` next to - not instead of - `identityMode`. The two answer different
  questions and the comment in the file says so: the mode is what this browser
  reaches for, the hold is what this person asked for.
- What clears it: a boot that carries an answer. A passphrase typed, an
  account created/restored/imported, or a picker tap naming the account to
  open (`accountPubkey` non-empty) - the bridge deletes the key and boots
  normally. A boot that carries nothing is the device asking what it is, which
  is what a shutdown's re-boot and a page reload both are, so it stays held.
  There is deliberately no `clearSessionHold` on the Dart side: an answered
  ask is not a thing the caller should have to remember.
- A held boot goes credential-less and local, and the engine then says what it
  already knows how to say from the slot records - `locked` for one account,
  `choose-account` for several - which the gate turns into the picker. Nothing
  new was invented for the answer, which is the point of putting the hold in
  front of the extension rather than behind a new state.
- An unreadable hold is read as *not* held. Stated because it is a judgement:
  the failure that follows is today's bug (back inside the session, with the
  Log out row visible to try again) rather than a lock-out nobody can explain.
- The call site is `closeSession()` in `logout_flow.dart`, one line, before the
  shutdown: the ask goes down first so a close interrupted between the two
  fails toward the lock screen. Both doors (menu sheet, account screen) go
  through it, and the seam's native body is empty, so the tier where log out
  already worked is untouched.
- The dialog's last clause changed: "the same passphrase opens it again" is
  false for an account held by the extension, which reaches the same row
  through no passphrase at all and now actually lands on the screen the
  sentence describes. It reads "the same way you do now" in English and
  Czech. One sentence that is true for both accounts, not a copy per mode.

Verified: `node --check web/hyfae_bridge.js`; `flutter analyze` clean on the
touched Dart files; the two logout paths in `menu_sheet_logout_test.dart`
assert the ask happens and happens *before* the node stops, and that a
declined confirm asks for nothing; full suite 665 green.

Not verified: the bridge's own behaviour. There is no JS harness in this repo
(no runner to add the case to), and the standard set by multi-account ticket 03
for this file is `node --check` plus the Dart seams, which is all this got. The
hold logic is therefore read, not run. The owner's five-minute check on the
wasm build with a NIP-07 extension installed: log out, expect the gate; reload,
expect the gate still; tap the account's row, expect to be back in.

Two notes for the next tickets:

- 03's brief said the hold needs 03 for a way back. It mostly already has one:
  multi-account 04 made the picker's extension row boot on the tap alone, and
  that tap names the account, which clears the hold. What 03 still owns is the
  case the marker record never arrived for - the record is written after a
  successful extension boot, so a browser that set the mode from the Settings
  toggle and never completed a boot has no row to tap, and a held boot there
  reads `no-account` and opens the create form.
- 02's resume must read this same flag and refuse to resume while it is held,
  or it undoes this by another route. **Done 2026-11-02:** ticket 02 reads the
  hold before it looks for a saved sign-in, and its own half of the same
  promise is that `holdSession` - this ticket's method - now deletes the
  saved sign-ins too, so a log out both holds the gate and leaves nothing to
  resume through. ADR 0044 states the pair.
