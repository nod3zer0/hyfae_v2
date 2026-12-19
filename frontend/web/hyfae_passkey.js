// The WebAuthn passkey vault (ADR 0040 amendment, 2026-12-19): the browser
// tier's keyring, reached through the platform's own credential store. Where the
// native tiers ask the OS keyring, this asks the passkey provider — iCloud
// Keychain, Google Password Manager, Windows Hello — which is the same class of
// store the ADR's vault decision named, on the one tier that had only a
// download.
//
// The carrier is the largeBlob extension: the ncryptsec (the ADR's NIP-49
// export, already encrypted under its own password) is written INTO the passkey
// credential. It is protected by the passkey's own gate — the same
// biometric/device-credential prompt that unlocks the passkey gates the blob —
// and it travels with passkey sync, which is what makes "recovered on another
// browser, another device" true rather than aspirational. It is not a second
// factor: the page, running unlocked, can read the blob back once the reader
// answers the prompt, and the stored artifact is ciphertext, not the key.
//
// Firefox ships no largeBlob and this returns unsupported there rather than
// silently degrading; the download stays the fallback that tier sees.
//
// One credential per npub, forever: user.id is sha-256 of the npub string, so a
// second save for the same account finds its own credential, and a second
// account never writes into the first one's blob. The blob is never updated in
// place by a different account (an overwrite here is a recovery that opens to
// the wrong key, which is the worst way for a backup to fail).
"use strict";

// The RP ID is where the user is; the app is served from one origin and the
// passkey belongs to it. location.hostname covers http://localhost and a
// deployed host alike; a port is not carried (WebAuthn RPs are registrable
// domains, not authorities with ports).
const passkeyRpId = () => window.location.hostname;

// user.id must be ≤64 bytes: sha-256 of the npub string. user.name shows in the
// platform's own credential picker, so the npub itself rides there.
const passkeyUserIdBytes = async (npub) => {
  const data = new TextEncoder().encode(npub || "hyfae");
  const digest = await crypto.subtle.digest("SHA-256", data);
  return new Uint8Array(digest);
};

// WebAuthn and its extension outputs are bytes; base64url is the form that
// survives a JSON round trip and reads back byte-exact.
const passkeyBytesToB64url = (bytes) => {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
};

const passkeyB64urlToBytes = (s) => {
  const pad = s.length % 4 ? 4 - (s.length % 4) : 0;
  const norm = s.replace(/-/g, "+").replace(/_/g, "/") + "=".repeat(pad);
  const bin = atob(norm);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
};

// One probe, asked once per page that needs it: the platform can make
// passkeys, the browser knows the largeBlob extension, and the page is in a
// context where a credential ceremony is even allowed. The capability name is
// `extension:largeBlob` (WebAuthn L3 names extension capabilities with the
// prefix; Chrome answers exactly that key). Not cached here beyond the single
// evaluation — the bridge object memoizes per page load, which is the
// lifetime a capability answer can honestly cover.
const passkeySupported = () =>
  !!(
    window.PublicKeyCredential &&
    typeof window.PublicKeyCredential.parseCreationOptionsFromJSON ===
      "function" &&
    typeof window.PublicKeyCredential.parseRequestOptionsFromJSON ===
      "function" &&
    typeof PublicKeyCredential.getClientCapabilities === "function"
  );

// The capability answer's largeBlob entry, under its spec'd name.
const passkeyHasLargeBlob = async () => {
  const capabilities = await PublicKeyCredential.getClientCapabilities();
  return capabilities != null && capabilities["extension:largeBlob"] === true;
};

// A stable aborter shape: every ceremony here is cancellable, though the
// platform prompt is the reader's to dismiss and nothing on this page ever
// times one out for them.
const passkeySignal = () => {
  const controller = new AbortController();
  return controller.signal;
};

// Returns {ok:true, id} or {ok:false, unavailable|error}.
//
// Two ceremonies, because that is what the extension actually offers (measured
// on Chrome 158, 2026-12-19): the create with `support: "required"` answers
// `{supported: true}` and writes nothing — the blob goes in on an assertion
// against the just-made credential, `write` → `{written: true}`. The reader
// answers two prompts on a first save, which the platform owns from start to
// finish.
const passkeySave = async (npub, secret) => {
  try {
    if (!passkeySupported()) return { ok: false, unavailable: true };
    if (!(await passkeyHasLargeBlob())) return { ok: false, unavailable: true };
    const challenge = crypto.getRandomValues(new Uint8Array(32));
    const userId = await passkeyUserIdBytes(npub);
    const creationJson = {
      rp: { id: passkeyRpId(), name: "Hyfae" },
      user: {
        id: passkeyBytesToB64url(userId),
        name: npub || "hyfae account key",
        displayName: npub || "Hyfae account key",
      },
      challenge: passkeyBytesToB64url(challenge),
      pubKeyCredParams: [
        { type: "public-key", alg: -8 },
        { type: "public-key", alg: -7 },
        { type: "public-key", alg: -257 },
      ],
      authenticatorSelection: {
        residentKey: "required",
        userVerification: "required",
      },
      extensions: { largeBlob: { support: "required" } },
    };
    const credential = await navigator.credentials.create({
      publicKey:
        PublicKeyCredential.parseCreationOptionsFromJSON(creationJson),
      signal: passkeySignal(),
    });
    if (!credential) return { ok: false, error: "no credential returned" };
    const supported = credential.getClientExtensionResults().largeBlob;
    if (!supported || supported.supported !== true) {
      return { ok: false, error: "the authenticator cannot carry a blob" };
    }
    // The write: an assertion on the credential just made, carrying the
    // secret as unpadded base64url. allowCredentials names the one credential
    // this ceremony is about — here, unlike recovery, the ID is in hand.
    const assertion = await navigator.credentials.get({
      publicKey: PublicKeyCredential.parseRequestOptionsFromJSON({
        rpId: passkeyRpId(),
        challenge: passkeyBytesToB64url(
          crypto.getRandomValues(new Uint8Array(32)),
        ),
        userVerification: "required",
        allowCredentials: [{ type: "public-key", id: credential.id }],
        extensions: {
          largeBlob: {
            write: passkeyBytesToB64url(new TextEncoder().encode(secret)),
          },
        },
      }),
      signal: passkeySignal(),
    });
    if (!assertion) return { ok: false, error: "no assertion returned" };
    const blobResult = assertion.getClientExtensionResults().largeBlob;
    if (!blobResult || blobResult.written !== true) {
      return {
        ok: false,
        error: "the authenticator did not take the blob",
      };
    }
    return { ok: true, id: credential.id };
  } catch (err) {
    // NotAllowedError (the reader dismissed the prompt), InvalidStateError and
    // the rest are all "nothing was written" to the caller, which is the only
    // contract this function has: the refused shape, with the browser's own
    // sentence carried for the note that names it.
    return { ok: false, error: String((err && err.message) || err) };
  }
};

// Returns {ok:true, secret} | {ok:false, unavailable} | {ok:false, error} —
// including "no credential with a blob on this device", which is `no-credential`
// and is a normal answer, not a failure: it is the state of a browser this
// account was never saved from (or a deleted passkey), and the restore form's
// refusal sentence is built for it.
//
// The allowCredentials list is deliberately empty. The credential ID a save
// produced lives in the very storage a cleanup took away, so a recovery cannot
// name the credential — and does not need to: these are discoverable
// credentials, the platform shows the reader the passkeys this site issued
// (displayName carries the npub), and the blob they pick IS the account, the
// ncryptsec naming its own key when the backup password opens it.
const passkeyLoad = async () => {
  try {
    if (!passkeySupported()) return { ok: false, unavailable: true };
    if (!(await passkeyHasLargeBlob())) return { ok: false, unavailable: true };
    const requestJson = {
      rpId: passkeyRpId(),
      challenge: passkeyBytesToB64url(
        crypto.getRandomValues(new Uint8Array(32)),
      ),
      userVerification: "required",
      allowCredentials: [],
      extensions: { largeBlob: { read: true } },
    };
    const assertion = await navigator.credentials.get({
      publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(requestJson),
      signal: passkeySignal(),
    });
    if (!assertion) return { ok: false, error: "no assertion returned" };
    const blobResult = assertion.getClientExtensionResults().largeBlob;
    if (!blobResult || blobResult.blob == null) {
      // A live credential without a blob: written by an older save path, or the
      // reader re-created the passkey. Same answer as none at all — the pasted
      // path is the way forward either way.
      return { ok: false, error: "no-credential" };
    }
    const bytes = new Uint8Array(blobResult.blob);
    let text = "";
    for (const b of bytes) text += String.fromCharCode(b);
    return { ok: true, secret: text };
  } catch (err) {
    // The dominant real case: no matching passkey on this device/profile —
    // the platform answers NotAllowedError after the reader cannot pick one.
    // That is "nothing to load here", not an exception the reader can act on.
    const name = err && err.name ? err.name : "";
    if (name === "NotAllowedError" || name === "SecurityError") {
      return { ok: false, error: "no-credential" };
    }
    return { ok: false, error: String((err && err.message) || err) };
  }
};
