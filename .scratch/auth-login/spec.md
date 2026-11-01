# Spec: getting in, staying in (auth-login)

Owner report 2026-11-01, four complaints about the login surface on the
wasm build:

1. "logout is not working" - confirmed as a real bug: in NIP-07
   extension identity mode a log out is undone by its own re-boot
   (ticket 01).
2. "App logouts anyway on reload" - the Worker dies with the page and
   the next boot asks for what the Worker had. The owner chose the
   real fix: stay signed in through a non-extractable WebCrypto wrap
   in IndexedDB, never plaintext at rest (ticket 02).
3. "NIP addon login should be option to login in the login/register
   screen as the key saved there is the account - its not additional
   login to some other account" - the extension identity is today a
   Settings toggle inside a running app; it becomes a first-class
   choice on the account gate (ticket 03).
4. "language settings need to be also present on register/login page"
   - the gate is the first screen and it cannot switch language
   (ticket 04).
5. "The Frontend 2 menus are getting confusing", narrowed by the owner
   to the menu sheet (ticket 05, grilling first).

## Decisions taken with the owner

- Reload on wasm should keep the session (WebCrypto path, ticket 02);
  "passphrase every cold load" as a permanent rule was rejected.
- Log out must land on the gate and STAY there until an explicit act,
  including across reloads - extension identity included.
- The extension key is an account like any other: the gate treats it
  as a login option, not as a mode layered on top of whatever account
  is open.

## Boundaries of the effort

- No new plaintext key material anywhere at rest (the standing rule
  ADR 0040 exists for); ticket 02's whole design rests on the wrap key
  being non-extractable.
- The sealing passphrase stays a boot-time input for local accounts
  (ADR 0037); ticket 02 enrolls an extra unlock path, it does not
  remove the passphrase path.
