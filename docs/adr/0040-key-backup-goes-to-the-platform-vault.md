# Key backup goes to the platform vault, in NIP-49 form

Date: 2026-10-28
Status: accepted
Amends: ADR 0037 ("no plaintext copy anywhere a read could reach it") — deliberately, see Context.

## Context

ADR 0037 made the recovery phrase the only way back, and showed it once at
creation with write-this-down framing. That design carries a user-behaviour
assumption nobody examined: that ordinary people copy twelve words onto paper
and keep the paper. They do not. The failure it prevents — an attacker reaching
a plaintext key — is rarer than the failure it causes, which is a user who never
wrote the words down, clears a browser profile, replaces a phone, and loses an
identity. A security property nobody achieves is worth less than a weaker one
people actually get, and for the closed user test
(`.scratch/user-testing-readiness/spec.md`: the browser tier is what testers get
handed) the realistic loss is the second one.

The owner's framing, 2026-10-28: a password manager already holds every other
account a person has, so the marginal risk of it holding this one is small, and
the marginal *protection* of a scheme the user will not execute is also small.
That is the right reading, with one correction kept in the record: vault entries
are not equivalent to each other. When a vault leaks, the bank card gets
cancelled and the email gets a reset — every other entry has a support path and
a visible lockout. The account key has neither, so the entry that looked least
important in the vault is the only one whose loss is permanent and silent. Hence
the copy that names the consequence instead of calling itself a secure backup.

**Threat model, stated so the ceiling is chosen rather than discovered:** the
adversary assumed is low-effort — opportunistic malware, a phished key, a leaked
clipboard, a borrowed unlocked phone. A public figure's key is assumed worth a
targeted effort, which this feature does not defend against; ADR 0042 names what
raises that ceiling.

## Decision

**The exported artifact is a NIP-49 `ncryptsec`, not a bespoke envelope.**
NIP-49 specifies a private key encrypted under a password — scrypt KDF,
XChaCha20-Poly1305, bech32 with the `ncryptsec` prefix, laid out as
`concat(VERSION_NUMBER, LOG_N, SALT, NONCE, ASSOCIATED_DATA, CIPHERTEXT)`.
Confirmed against the NIP text on 2026-10-28. The alternative was a
hyfae-specific blob; it was rejected because it is the same bytes with less
meaning — other clients can import `ncryptsec` and nothing else here, and an
opaque ciphertext string reads to a user as a backup file rather than as a seed
phrase, which is the fear problem the mnemonic has. `pkg/sealedkey`'s envelope
(ADR 0037) is *not* the export format: it is re-seated on every
`identity.changePassword`, so a vault copy of it goes silently stale while the
user believes they are backed up. The ncryptsec gets its own password, made
once at export, for exactly that reason.

**This is a knowing exception to ADR 0037, and it is recorded as one.** 0037's
premise is that no recoverable copy of the key exists outside the envelope. An
exported plaintext mnemonic in a vault, and to a lesser degree a `ncryptsec`
whose password sits beside it, reintroduce a copy that a vault breach reaches —
in a store that is usually cloud-synced and whose protection reduces to a vault
account with recovery paths the user does not control. The trade is accepted on
likelihood: not-backing-up is common and certain, vault compromise is rare. The
concession is priced in three places: never pre-ticked, never labelled
"secure", and the one sentence that carries the informed-consent obligation —
*if your password manager is compromised, someone can post as you, and there is
no way to undo it.*

**Two prompts, named by what they recover.** The sealing passphrase and the
account key solve different problems, and if they arrive together as "save
these two things" the user takes the passphrase for the backup and skips the
key. So: the passphrase prompt says it unlocks *this device*, the key prompt
says it recovers *anywhere*. The passphrase prompt is worth having on its own —
it closes ADR 0037's admitted gap ("no recovery of a lost passphrase",
:152-154), where a forgotten passphrase is currently permanent.

**Native tiers write to the platform vault; the browser tier downloads a file.**
A page cannot write an arbitrary secret to the OS or browser password store, and
the browser is the primary target — so it gets the `ncryptsec` as a download and
whatever vault the user keeps files in. The absent button must not read as a
bug, which is a copy problem, not a code problem.

**Updated 2026-11-04 (code-quality review):** "native tiers" was true in
intent but not in code for six days — `vaultSupported()` returned `true`
unconditionally on every `dart.library.io` platform, while the only
implementation (`secret_store_io.dart`) shelled out to Linux's `secret-tool`,
which does not exist on Android. The vault button was offered and could never
succeed there. Fixed by adding `secret_store_android.dart`
(`flutter_secure_storage`, Keystore-backed via `encryptedSharedPreferences`,
hardware-backed where the device supports it) and a runtime
`Platform.isAndroid` branch in `secret_store_io.dart`, which is the actual
split point: `dart.library.io` is true on every native platform, so the
Android/Linux distinction cannot be made by the conditional import in
`secret_store_seam.dart` and has to happen at runtime instead. iOS remains
unbuilt by this project (no build target exists for it) and is out of scope
for this fix.

**Vault reads require fresh authentication where the platform can require it;
where it cannot, the tier offers the file instead of a weaker save.** The vault
opens on the same face that unlocks the phone, and the sealed envelope did not:
storing the key there converts "someone can browse the app while my phone is
unlocked" into "someone can export my identity and keep it forever". That is the
escalation this decision accepts, and the re-auth requirement is what bounds it.

**The recovery phrase screen stops being a warning and starts being a choice.**
Its current body copy (`recoveryBody`, `frontend/lib/l10n/app_en.arb:4168`) is
accurate and also the fear machine: "if you lose them nobody can send them
back". With a one-tap path now offered, that sentence leads a user who is about
to do the sensible thing. The warning moves down, beside the paper option that
it describes.

**NIP-49 export/import lives in Go, not Dart,** on ADR 0037's own reasoning: the
browser tier and the native tiers run one implementation of anything touching
key bytes. `golang.org/x/crypto` is already a direct dependency of `backend/`,
carrying both scrypt and XChaCha20-Poly1305.

## Consequences

- Saving to the vault is not recoverability. It moves the secret to somewhere
  less frightening and more durable than paper; it does not make a lost vault,
  a forgotten vault master password, or a targeted adversary survivable. ADR
  0042 is what changes that, and ADR 0042 is not this.
- A vault entry that syncs is a plaintext key on every device that syncs to.
  Stated to the user in the same breath as the button, not in a doc nobody opens.
- `identity.reveal` (ADR 0037:104-109) remains the only source of key bytes for
  the export, so the extension identity and the registry-built instance keep
  refusing exactly as they do now, and the vault button inherits the open-account
  gate for free.
- Tier coverage, resolved 2026-11-04: Linux desktop uses `secret-tool`/libsecret
  directly rather than `flutter_secure_storage` — its Linux backend buys nothing
  beyond what the CLI already gives (libsecret has no per-item access control
  either way), so the dependency was not worth adding for that tier. Android
  uses `flutter_secure_storage` (Keystore-backed). iOS has no build target in
  this project and is not covered.
- Key custody still sits with the composition root (ADR 0037:76-85). The vault
  is reached through a conditional-import seam at
  `frontend/lib/src/core/ffi/secret_store_seam.dart`, and the engine never
  learns a vault exists.
