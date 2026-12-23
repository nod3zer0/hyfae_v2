// Main-thread glue between the Flutter app (WasmHyfaeEngine, which
// reaches this as window.hyfaeWorkerBridge) and the engine Worker
// (hyfae_worker.js). Loaded by index.html before Flutter boots.
//
// Owns the browser-tier account storage: one slot record per account in
// IndexedDB (multi-account ticket 03, the twin of the native slot
// directories), each holding the public picker halves and, for local
// accounts, a sealed envelope — Argon2id + AES-256-GCM over the phrase, or
// over the bare key for an account adopted from a NIP-49 backup
// (backend/pkg/sealedkey, ADR 0040) — so a wrong passphrase reveals nothing.
// New envelopes arrive via the hyfaeNewSealedKey global the engine publishes
// and are restored into the next init's config the same way, because the
// engine inside its Worker cannot await IndexedDB. The recovery phrase never
// reaches this file: it leaves the engine only through identity.reveal, an
// op the user asks for.
"use strict";

const IDENTITY_DB = "hyfae-identity";
const IDENTITY_STORE = "kv";
// The pre-ticket-05 plaintext mnemonic. Still read — to tell the engine a
// legacy key exists, which makes it refuse with "legacy-plaintext" and name
// this store rather than mint a fresh identity — and never written, changed or
// deleted by this file. Deleting the only copy of somebody's key is not a
// side effect of booting.
const MNEMONIC_KEY = "mnemonic";
// The pre-slots sealed envelope, ticket 05's singleton. Superseded by the
// slot records (ticket 03) and, like the old root envelope on native, not
// migrated: no installs exist to carry over (design 01, "no migration"), so
// a browser that still has one gets a console note and the restore path,
// never a silent move of key material between stores.
const SEALED_KEY = "sealedKey";
// ADR 0027: "extension" is the NIP-07 browser-extension identity
// (window.nostr); "local" (or absent) is the mnemonic identity. Stored beside
// the mnemonic so switching never destroys the other mode's identity —
// switching back restores the same local key.
//
// Since auth-login ticket 03 this is a RECORD, not a control: the bridge
// writes it itself after a boot that succeeded, to name the identity that
// actually opened, and it is consulted by one kind of boot alone — the one that
// carries no credentials and no verb at all (a reload, the app's own probe).
// A boot that carries an answer is answered by that answer. The Settings
// toggle used to be the thing that wrote this, which let a stale pointer
// outvote a passphrase typed at the gate and, once, outvote a create.
//
// Still a pointer rather than a per-account setting because a credential-less
// boot has no account to ask about: it is the device asking what it is. Ticket
// 02's resume (RESUME_PREFIX below) narrows what this decides: an account whose
// passphrase this browser was asked to keep is chosen by its own record, so what
// is left for the pointer is the key it cannot cover — the extension's, which
// has no passphrase to wrap because it was never this browser's to hold.
const IDENTITY_MODE_KEY = "identityMode";
// auth-login ticket 01: the reader's own "close this session", remembered
// across the Worker that heard it. The mode key above says which identity this
// browser reaches for; this one says the person asked not to be reached for
// until they say otherwise. Log out sets it (holdSession below), a boot that
// carries an answer clears it, and nothing else writes it.
//
// Without it, log out is undone by its own re-boot: app.dart shuts the node
// down and boots credential-less, and a credential-less boot that finds
// mode=extension used to answer for itself through window.nostr — the reader
// back in the feed they just asked to leave, and a page reload doing the same
// again. The owner's decision is the other way round: log out lands on the
// gate and STAYS there until an explicit act, reloads included.
const SESSION_HELD_KEY = "sessionHeld";
// The slot records (multi-account ticket 03): one per account this browser
// holds, keyed "slot:<pubkey8>", shaped like the Go sidecar (slot.json) —
// pubkey8, pubkey, mode ("local" | "extension"; a marker slot is a record
// with no envelope), cached displayName/avatarUrl, and for local accounts
// the sealed envelope. Same rows, both tiers, so the picker never has to ask
// which platform it is reading.
const SLOT_PREFIX = "slot:";
// ADR 0044: "keep me signed in on this browser", one record per account, keyed
// "resume:<pubkey8>" beside the slot records it belongs to. The record is
// `{key, iv, data}`: a non-extractable AES-GCM key, and the boot-time
// passphrase of ADR 0037 wrapped under it.
//
// The passphrase rather than the envelope, which is what this ticket's own
// wording first said: the envelope is sealed UNDER that passphrase, so handing
// it back unchanged still needs the passphrase and buys nothing. Wrapping the
// passphrase means a resume hands `hy_init` exactly what a typing hands it, on
// the one path ADR 0037 already gates - so no new code path anywhere holds
// unsealed key material, and a passphrase change re-wraps one string.
//
// What it costs, because the record and the key that opens it are in the same
// origin: whoever can read this origin's storage, or run code inside it, can
// open the account without asking. The non-extractable flag stops the key's
// BYTES from leaving; it does nothing about using them in place. ADR 0044 says
// this out loud rather than selling it as security, and the checkbox copy says
// it too. Log out deletes these records (holdSession below), which is what
// keeps "signed out" meaning "the next load asks".
const RESUME_PREFIX = "resume:";
const pubkey8Of = (pubkey) => (pubkey || "").slice(0, 8);

// Whether this browser can hold a wrap key at all: WebCrypto's subtle API, and
// a place to keep the key. `crypto.subtle` is absent in an insecure context by
// design, which is the right answer here rather than an obstacle — a passphrase
// wrapped over a plain HTTP connection would be wrapped for nobody.
const canWrapPassphrase = () =>
  !!(globalThis.crypto && globalThis.crypto.subtle && globalThis.indexedDB);

// The one use of the wrap key: turn the passphrase into `{key, iv, data}`.
// `extractable: false` is the whole of the design and is the third argument
// below; a key created extractable could be exported, posted to a server and
// kept forever, which is the copy ADR 0037 refuses to write.
async function wrapPassphrase(passphrase) {
  const key = await crypto.subtle.generateKey(
    { name: "AES-GCM", length: 256 },
    false,
    ["encrypt", "decrypt"],
  );
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const data = await crypto.subtle.encrypt(
    { name: "AES-GCM", iv: iv },
    key,
    new TextEncoder().encode(passphrase),
  );
  return { key: key, iv: iv, data: data };
}

// The other use, and the only one the browser offers: hand the ciphertext back
// to the same key. There is no third use, which is the point of the flag.
async function unwrapPassphrase(record) {
  const plain = await crypto.subtle.decrypt(
    { name: "AES-GCM", iv: record.iv },
    record.key,
    record.data,
  );
  return new TextDecoder().decode(plain);
}

// The saved sign-ins that belong to accounts this browser could actually open,
// as {slot, rec} pairs: the slot records are the list, the resume rows hang off
// them by pubkey8, so an account that was deleted takes its sign-in with it
// without anything having to notice. One read per local account, which is the
// cost of keeping the records independent — a slot record does not know whether
// it is remembered, and a resume record does not pretend to be a second copy of
// the account.
async function rememberedSignIns(slots) {
  const found = [];
  for (const r of slots || []) {
    // An extension account has no passphrase to have wrapped — its key was
    // never this browser's to hold — and a slot with no envelope cannot open at
    // all, so neither is a candidate however its row reads.
    if (!r || !r.pubkey8 || r.mode === "extension" || !r.envelope) continue;
    const rec = await idbGet(RESUME_PREFIX + r.pubkey8);
    if (rec && rec.key && rec.iv && rec.data) found.push({ slot: r, rec: rec });
  }
  return found;
}

// Enrolment: wrap the passphrase that just worked, for the account it opened.
// Answers false — and writes nothing — when there is no envelope on that record
// to go with it: a wrapped passphrase beside no sealed key is a promise this
// browser cannot keep on the next load, and a half-written sign-in is worse than
// none, because the reader was told they would not be asked again.
async function enrollResume(pubkey8, passphrase) {
  if (!pubkey8 || !passphrase || !canWrapPassphrase()) return false;
  const slot = await idbGet(SLOT_PREFIX + pubkey8);
  if (!slot || !slot.envelope) return false;
  await idbSet(RESUME_PREFIX + pubkey8, await wrapPassphrase(passphrase));
  return true;
}

function idbOpen() {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(IDENTITY_DB, 1);
    open.onupgradeneeded = () => open.result.createObjectStore(IDENTITY_STORE);
    open.onerror = () => reject(open.error);
    open.onsuccess = () => resolve(open.result);
  });
}

function idbGet(key) {
  return idbOpen().then(
    (db) =>
      new Promise((resolve, reject) => {
        const tx = db.transaction(IDENTITY_STORE, "readonly");
        const req = tx.objectStore(IDENTITY_STORE).get(key);
        req.onerror = () => reject(req.error);
        req.onsuccess = () => resolve(req.result);
        tx.oncomplete = () => db.close();
      }),
  );
}

function idbSet(key, value) {
  return idbOpen().then(
    (db) =>
      new Promise((resolve, reject) => {
        const tx = db.transaction(IDENTITY_STORE, "readwrite");
        const req = tx.objectStore(IDENTITY_STORE).put(value, key);
        req.onerror = () => reject(req.error);
        req.onsuccess = () => resolve();
        tx.oncomplete = () => db.close();
      }),
  );
}

// Removes a key outright rather than overwriting it with "". The difference
// matters for one thing only: whether a later read can tell "never asked" from
// "asked, then answered". The session hold is the only user today, and it is
// the answer half of a question the reader asked, so leaving an empty row
// behind would be a fact with no meaning.
function idbDelete(key) {
  return idbOpen().then(
    (db) =>
      new Promise((resolve, reject) => {
        const tx = db.transaction(IDENTITY_STORE, "readwrite");
        const req = tx.objectStore(IDENTITY_STORE).delete(key);
        req.onerror = () => reject(req.error);
        req.onsuccess = () => resolve();
        tx.oncomplete = () => db.close();
      }),
  );
}

// Remove one OPFS artifact, distinguishing an already-absent sibling from a
// storage failure that must leave the account listed for another attempt.
async function removeOpfsIfPresent(root, name) {
  for (let attempt = 0; attempt < 20; attempt++) {
    try {
      await root.removeEntry(name);
      return;
    } catch (err) {
      if (err && err.name === "NotFoundError") return;
      // Sync access handles outlive terminate() briefly. Match the bounded
      // backoff in openOpfsHandles instead of failing active-account deletion.
      if (!err || err.name !== "NoModificationAllowedError" || attempt === 19) {
        throw err;
      }
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
  }
}

// Every key under one prefix, for the one thing that needs the whole family at
// once: a log out destroying this browser's saved sign-ins, which are per
// account and therefore not knowable one at a time from the caller (log out
// names no account — see holdSession). What it returns gets deleted, not
// blanked: a resume row holding nothing is not "not enrolled", it is a row that
// lies about being one (the reason idbDelete exists at all).
function idbKeysWithPrefix(prefix) {
  return idbOpen().then(
    (db) =>
      new Promise((resolve, reject) => {
        const tx = db.transaction(IDENTITY_STORE, "readonly");
        const req = tx.objectStore(IDENTITY_STORE).getAllKeys();
        req.onerror = () => reject(req.error);
        req.onsuccess = () =>
          resolve(
            (req.result || []).filter(
              (k) => typeof k === "string" && k.startsWith(prefix),
            ),
          );
        tx.oncomplete = () => db.close();
      }),
  );
}

// Every slot record, in key order. The listing the picker asks for (and the
// one the engine's chooseSlot decides against): public records only are the
// rule elsewhere, but the envelopes ride along here because the SAME read is
// what preloads an unlock — and what slots() below strips back out.
function idbListSlots() {
  return idbOpen().then(
    (db) =>
      new Promise((resolve, reject) => {
        const tx = db.transaction(IDENTITY_STORE, "readonly");
        const store = tx.objectStore(IDENTITY_STORE);
        const keysReq = store.getAllKeys();
        const valsReq = store.getAll();
        tx.onerror = () => reject(tx.error);
        tx.oncomplete = () => {
          const keys = keysReq.result || [];
          const vals = valsReq.result || [];
          const out = [];
          for (let i = 0; i < keys.length; i++) {
            if (typeof keys[i] === "string" && keys[i].startsWith(SLOT_PREFIX)) {
              out.push(vals[i]);
            }
          }
          resolve(out);
          db.close();
        };
      }),
  );
}

// The slot record write, with the Go sidecar's merge rule (mergeSlotRecord):
// a patch's non-empty fields win, so a re-seal that knows only the identity
// halves cannot erase the name and avatar the picker was showing — and a
// profile refresh cannot lose the envelope.
async function idbMergeSlot(patch) {
  const base = (await idbGet(SLOT_PREFIX + patch.pubkey8)) || {};
  const into = Object.assign({}, base);
  for (const k of ["pubkey8", "pubkey", "mode", "displayName", "avatarUrl", "envelope"]) {
    if (patch[k]) into[k] = patch[k];
  }
  await idbSet(SLOT_PREFIX + into.pubkey8, into);
}

// ── NIP-07 (ADR 0027): main-thread window.nostr access ──────────────
//
// The engine runs in the Worker; the extension injects window.nostr
// into the page. These helpers are the only code that touches the
// extension API, keeping the realm boundary in one place.

function postNip07Reply(w, id, ok, value) {
  w.postMessage({ t: "nip07res", id: id, ok: ok, value: value });
}

// The one failure nip07Call cannot produce itself: window.nostr was
// gone when the ask arrived. Answers like any failed op — the parked
// goroutine settles with the reason instead of hanging until the op
// timeout (live-app-fixes ticket 09: an undefined helper threw inside
// the handler and the settle never happened).
function postNip07Error(w, id, message) {
  postNip07Reply(w, id, false, message);
}

async function nip07Call(op, params) {
  switch (op) {
    case "signEvent":
      return await window.nostr.signEvent(JSON.parse(params.event));
    case "nip44Encrypt":
      return await window.nostr.nip44.encrypt(params.peer, params.text);
    case "nip44Decrypt":
      return await window.nostr.nip44.decrypt(params.peer, params.text);
    default:
      throw new Error("unknown NIP-07 op: " + op);
  }
}

// The signEvent reply is an event object; encrypt/decrypt reply with a
// string. The Go side unmarshals whichever it expects — both cross as
// JSON strings.
function stringifyNip07(result) {
  return typeof result === "string" ? result : JSON.stringify(result);
}

(function installBridge() {
  let worker = null;
  let initPromise = null;
  // The passkey vault's page-level capability answer (hyfae_passkey.js).
  // Memoized because it is a browser round trip asked by the recovery screen
  // before rendering; null means "nobody has asked yet this page load".
  let passkeyCapabilityPromise = null;
  // ADR 0044: whether THIS page load threw away a saved sign-in it could not
  // open. State rather than an event because of when it is discovered and when
  // anybody is around to hear it — during the app's own first boot, before the
  // gate exists — and read once by the gate through takeResumeNote. Page
  // lifetime is the right span: the fact is about this load, and a reload
  // re-derives it (or, by then, the record is gone and cannot repeat itself).
  let resumeNote = false;
  // Per slot, since ticket 03 keyed the records by account: true once
  // IndexedDB took that boot's new envelope, false when the write failed and
  // a reload will find no account behind it, absent when the boot sealed
  // nothing. Read through keyPersistedFor(pubkey) — the recovery screen's
  // warning input, answered for the account the screen is actually showing.
  let keyPersistedBySlot = {};
  let eventSink = null;
  let pendingEvents = [];
  let sendSeq = 0;
  let blobSeq = 0;

  // The records the picker may see: the public halves only. The envelope
  // stays in the store and in exactly one engine hand-off (the init
  // preload's sealedKey field) — a listing that carried it would hand the
  // locked gate a copy of every sealed key for no reason it has.
  function publicSlots(records) {
    return (records || []).map((r) => {
      const out = {};
      for (const k of ["pubkey8", "pubkey", "mode", "displayName", "avatarUrl"]) {
        if (r && r[k]) out[k] = r[k];
      }
      return out;
    });
  }

  // Ceiling on the pre-sink event buffer. The window it covers is real
  // but bounded (boot to onEvent attach); the cap is the backstop for
  // the pathological case (a sink that never attaches under a worker
  // that keeps emitting), where an unbounded array would grow for the
  // life of the page. Oldest-first drop — the newest events stay the
  // freshest state on flush.
  const MAX_PENDING_EVENTS = 500;

  // Storage durability: request persistent storage for this origin
  // (navigator.storage.persist). Without it the browser treats OPFS and
  // IndexedDB as best-effort and may evict them all under disk pressure —
  // including the sealed key, whose passphrase cannot be re-derived either.
  // Chrome grants the request unless the origin exceeds quota. The unit of
  // persistence is the whole origin: post cache and key cannot be marked
  // separately, but the split is survivable by design — the cache re-fetches
  // from relays, and the key's real backup is the recovery phrase behind
  // identity.reveal, which is what ticket 05's create screen makes the user
  // confirm they have kept.
  // Loud either way (honesty rule): the mode is logged, never silent.
  async function requestPersistence() {
    try {
      if (navigator.storage && navigator.storage.persist) {
        const already = await navigator.storage.persisted();
        if (already) {
          console.info("[hyfae] storage is persistent");
          return;
        }
        const granted = await navigator.storage.persist();
        if (granted) {
          console.info("[hyfae] persistent storage granted by the browser");
        } else {
          // The denial names its escape hatches: the grant is Chrome's
          // engagement heuristic (installed PWA, notification
          // permission, bookmarks/file access, frequent use), not a
          // quota failure — the message points at the action that
          // flips it instead of just alarming.
          console.warn(
            "[hyfae] persistent storage DENIED — the browser may evict " +
              "local data (posts, settings, identity) under disk pressure. " +
              "Install the app (PWA) or allow notifications to have Chrome " +
              "grant persistence; keep the recovery phrase regardless.",
          );
        }
      } else {
        console.warn(
          "[hyfae] navigator.storage.persist unavailable — local data " +
            "is best-effort and may be evicted under disk pressure",
        );
      }
    } catch (err) {
      console.warn("[hyfae] persistence check failed:", err);
    }
  }

  // The raw worker spawn, factored out of ensureWorker for the demo
  // seed (demo-account ticket 06): the seed runs in a DEDICATED one-shot
  // worker, because _opfs_init's handle registration is once per Go
  // runtime and a runtime that seeded the demo's file must never be the
  // one a later boot opens handles in. The persistent engine worker this
  // one is kept apart from keeps the once-per-page shape it always had.
  function spawnEngineWorker() {
    // Blob-wrapped worker URL: under cross-origin isolation (Flutter's
    // --wasm dev server sends COOP/COEP) Chrome blocks Worker scripts
    // served without their own COEP header, which we can't add to a
    // server we don't control. Blob URLs are exempt — same technique
    // Flutter's skwasm worker uses. The worker keeps working from
    // real file URLs regardless (its internal fetches are absolute
    // against the document base, not the blob).
    return fetch("hyfae_worker.js")
      .then((r) => r.text())
      .then(
        (src) =>
          new Worker(
            URL.createObjectURL(new Blob([src], { type: "text/javascript" })),
          ),
      );
  }

  function ensureWorker() {
    if (worker === null) {
      worker = spawnEngineWorker()
        .then((w) => {
          w.onmessage = (e) => {
            const msg = e.data;
            switch (msg.t) {
              case "nip07req": {
                // The engine's extensionSigner (ADR 0027) asking
                // window.nostr on the main thread. The op is
                // signEvent / nip44Encrypt / nip44Decrypt; params is the
                // JSON string the Go side marshaled. A missing
                // window.nostr (extension uninstalled mid-session)
                // rejects loudly — the goroutine surfaces it as the
                // op's error, never a silent no-op signature.
                if (!window.nostr) {
                  postNip07Error(
                    w,
                    msg.id,
                    "window.nostr is gone — the extension was uninstalled or disabled",
                  );
                  break;
                }
                nip07Call(msg.op, JSON.parse(msg.params))
                  .then((result) =>
                    postNip07Reply(w, msg.id, true, stringifyNip07(result)),
                  )
                  .catch((err) =>
                    postNip07Reply(w, msg.id, false, String(err)),
                  );
                break;
              }
              case "event":
                // The worker starts emitting as soon as its engine boots
                // (subscriptions fan out before init() resolves on the
                // Dart side, which is what assigns onEvent). Buffer
                // until then; the setter flushes on attach. Broadcast
                // streams never buffer for late subscribers — this glue
                // is the seam that owes the backstop.
                if (eventSink) eventSink(msg.json);
                else {
                  if (pendingEvents.length >= MAX_PENDING_EVENTS) {
                    console.warn(
                      "[hyfae] pre-sink event buffer full — dropping the " +
                        "oldest (onEvent never attached?)",
                    );
                    pendingEvents.shift();
                  }
                  pendingEvents.push(msg.json);
                }
                break;
              case "slotProfile": {
                // The engine learned self's name or avatar (a set, or a
                // kind-0 of self's that arrived over ingest) and published
                // the pair for the picker's slot record — this thread owns
                // the records, so the write happens here, merged so a
                // refresh cannot cost the record its envelope.
                (async () => {
                  const refresh = JSON.parse(msg.json);
                  const p8 = pubkey8Of(refresh.pubkey);
                  if (!p8 || !refresh.pubkey) return;
                  const base = (await idbGet(SLOT_PREFIX + p8)) || {};
                  await idbMergeSlot({
                    pubkey8: p8,
                    pubkey: refresh.pubkey,
                    mode: base.mode || "local",
                    displayName: refresh.displayName,
                    avatarUrl: refresh.avatarUrl,
                  });
                })().catch((err) =>
                  console.warn("[hyfae] profile cache write failed:", err),
                );
                break;
              }
              case "rtc":
                rtcFromWorker(w, msg);
                break;
              case "error":
                console.error("[hyfae worker]", msg.message);
                break;
            }
          };
          w.onerror = (e) => {
            console.error("[hyfae worker] uncaught:", e.message || e);
          };
          return w;
        });
    }
    return worker;
  }

  window.hyfaeWorkerBridge = {
    // WasmHyfaeEngine.initialize() awaits this, with the credential half of the
    // boot: the passphrase, what this boot should adopt (nothing, a typed
    // phrase, an encrypted backup and the password that opens it), and — since
    // auth-login ticket 03 — whether the reader asked for the key their browser
    // extension holds (useExtension, the gate's fourth way in). The key
    // material this device already holds is loaded here (IndexedDB reads), not
    // inside the worker, so the worker stays a pure engine host with no storage
    // policy of its own — and so the engine, whose hy_init is synchronous, never
    // has to await anything (ADR 0037). A pasted backup is different in kind from
    // that read: it is something the reader brought, it travels straight through
    // to hy_init, and it becomes this browser's account only by being sealed into
    // the envelope this same glue writes back (ADR 0040).
    //
    // [keepSignedIn] is the reader's own ask beside that passphrase (ADR 0044):
    // this browser may keep the passphrase so the next load does not ask. It
    // arrives as an argument of the boot that earned it rather than as a setting,
    // for the reason the mode pointer stopped being a setting — a stored yes
    // applied to whichever boot came next, whatever that boot had been asked for.
    // Nothing here acts on it until the boot has succeeded.
    init(
      password,
      createAccount,
      restore,
      ncryptsec,
      ncryptsecPassword,
      accountPubkey,
      useExtension,
      keepSignedIn,
      disableBootstrapRelays,
      mediaHttpAllowPrivate,
      anonymous,
    ) {
      if (initPromise !== null) return initPromise;
      initPromise = (async () => {
        if (anonymous) {
          // A shared-link reader is not an account boot: no persistence request,
          // IndexedDB slot read, sealed-key preload, OPFS handle, resume pointer,
          // or wrapped sign-in is touched. The worker creates only its volatile
          // session signer and in-memory database.
          const w = await ensureWorker();
          const ready = await new Promise((resolve) => {
            const onReady = (e) => {
              if (e.data && e.data.t === "ready") {
                w.removeEventListener("message", onReady);
                resolve(e.data);
              }
            };
            w.addEventListener("message", onReady);
            w.postMessage({
              t: "init",
              anonymous: true,
              disableBootstrapRelays: !!disableBootstrapRelays,
              mediaHttpAllowPrivate: !!mediaHttpAllowPrivate,
              base: document.baseURI,
            });
          });
          if (ready.status !== 0) {
            initPromise = null;
            const dying = worker;
            worker = null;
            pendingEvents = [];
            if (dying !== null) dying.then((w) => w.terminate(), () => null);
          }
          return {
            status: ready.status,
            newSealedKey: null,
            error: ready.error,
          };
        }
        // Before the first read/write: ask the browser to stop treating
        // our storage as evictable, so an identity generated this
        // session survives browser storage pressure.
        requestPersistence();
        const w = await ensureWorker();
        // The picker records this browser holds, and — since ticket 03 —
        // the preload and the selector both derive from them: the chosen
        // slot's envelope crosses to the engine, the whole list crosses for
        // the choose-account/no-such-account answers, and neither crosses
        // on demand (hy_init is synchronous, so reads happen here).
        let slots = [];
        try {
          slots = await idbListSlots();
        } catch (err) {
          console.warn("[hyfae] slot store unreadable:", err);
        }
        let legacyMnemonic = "";
        try {
          legacyMnemonic = (await idbGet(MNEMONIC_KEY)) || "";
        } catch (err) {
          console.warn("[hyfae] identity store unreadable:", err);
        }
        try {
          if (await idbGet(SEALED_KEY)) {
            // The pre-slots singleton. Not adopted into the records (design
            // 01: no migration, no installs to carry) — a browser still
            // holding one is told so, and the account comes back through the
            // restore screen like a legacy plaintext key does.
            console.warn(
              "[hyfae] a pre-ticket-03 single-slot key is in IndexedDB; it is not " +
                "one of this browser's account records — restore the account from its phrase",
            );
          }
        } catch (err) {
          console.warn("[hyfae] identity store unreadable:", err);
        }
        // The selector, and the slot it names. accountPubkey is the picker's
        // tap (04 wires it); empty with exactly one local account keeps the
        // pre-slots habit of unlocking the only one there is. An explicit
        // verb (create/restore/import) never preloads: it is about making a
        // record, not opening one.
        const selector = accountPubkey || "";
        let chosen = null;
        if (selector) {
          chosen =
            slots.find((r) => r && (r.pubkey === selector || r.pubkey8 === selector)) ||
            null;
        } else if (!createAccount && !restore && !ncryptsec) {
          const locals = slots.filter((r) => r && r.mode !== "extension");
          if (locals.length === 1) chosen = locals[0];
        }
        // auth-login ticket 01: has the reader asked to be left closed, and has
        // that ask been answered yet? Read next to the mode rather than instead
        // of it, because the two say different things: the mode is what this
        // browser reaches for, the hold is what this person asked for.
        let sessionHeld = false;
        try {
          sessionHeld = (await idbGet(SESSION_HELD_KEY)) === "1";
        } catch (err) {
          // Unreadable is read as not held. The reader then meets today's
          // failure - straight back into the session they asked to leave, with
          // the Log out row visibly there to try again - which is worse than
          // the alternative but recoverable, where a lock-out nobody can
          // explain is not. Said here because the choice is a judgement, not a
          // default.
          console.warn("[hyfae] session state unreadable:", err);
        }
        // What answers the hold: a passphrase typed, an account made or
        // adopted, the picker naming the account to open, or the extension
        // asked for by name (ticket 03 - that one matters, because a held
        // browser is exactly the state a reader who logged out of an extension
        // account arrives in, and the row that gets them back in must count as
        // an answer or the gate would be a door with no handle). Anything else -
        // the app's own credential-less boot after a shutdown, a reload, a
        // "Try again" on the same error - is the device asking what it is, not
        // the reader saying who they are.
        const explicit =
          !!password ||
          !!createAccount ||
          !!restore ||
          !!ncryptsec ||
          !!accountPubkey ||
          !!useExtension;
        if (sessionHeld && explicit) {
          try {
            await idbDelete(SESSION_HELD_KEY);
          } catch (err) {
            console.warn("[hyfae] could not clear the session hold:", err);
          }
          sessionHeld = false;
        } else if (sessionHeld) {
          console.info(
            "[hyfae] held after a log out: booting credential-less rather than " +
              "reaching for the stored identity — the gate stays until an answer",
          );
        }
        // Extension-identity mode (ADR 0027), asked three ways and answering
        // one. The gate's own row (useExtension, auth-login ticket 03) names the
        // key this browser does not hold; the picker's tap names it through the
        // marker slot it tapped; and a boot that carries nothing at all — a
        // reload, the app's own probe — is answered by the pointer below, which
        // is the record of what this browser last actually opened. Nothing here
        // reads like a device-wide switch any more, because the identity is not
        // a device-wide setting: it belongs to the account being opened, and
        // since 03 the gate is where accounts get chosen.
        //
        // The pointer therefore no longer outvotes an answer. A passphrase
        // typed at the gate opens the local key it names even on a browser whose
        // last session ran under an extension, and a create creates. That was
        // the toggle's standing trap: the stale pointer applied to whichever boot
        // came next, whatever that boot had been asked for.
        //
        // Either way the extension resolves its pubkey
        // BEFORE init — InitEngine is synchronous and cannot await
        // window.nostr.getPublicKey() itself, so this is the one place the
        // async-to-sync boundary is paid. A requested extension that cannot
        // answer (uninstalled, denied) fails the init loudly: the app must
        // not silently fall back to the local identity, which would sign
        // with a different key than the user chose.
        // The hold outranks the mode: an unanswered log out is asked not to
        // open anything, and a boot that asks window.nostr for a key has
        // opened something. Left local and credential-less, the engine reads
        // its own slot records and answers `locked` or `choose-account`, which
        // is the sentence the gate knows how to show.
        let extensionWanted = false;
        if (!sessionHeld) {
          if (useExtension || (chosen && chosen.mode === "extension")) {
            extensionWanted = true;
          } else if (!explicit) {
            try {
              extensionWanted = (await idbGet(IDENTITY_MODE_KEY)) === "extension";
            } catch (err) {
              console.warn("[hyfae] identity store unreadable:", err);
            }
          }
        }
        let extensionPubkey = "";
        if (extensionWanted) {
          if (!window.nostr || !window.nostr.getPublicKey) {
            throw new Error(
              "[hyfae] extension identity selected but window.nostr is " +
                "absent — install/enable the NIP-07 extension or switch " +
                "back to the local identity in settings",
            );
          }
          try {
            extensionPubkey = await window.nostr.getPublicKey();
          } catch (err) {
            throw new Error(
              "[hyfae] extension identity failed: " + String(err),
            );
          }
          if (!extensionPubkey) {
            throw new Error(
              "[hyfae] extension identity returned an empty pubkey",
            );
          }
          if (chosen && chosen.pubkey && extensionPubkey !== chosen.pubkey) {
            // The marker names one key and the extension holds another: sign
            // for neither, because the picker row the person tapped is the
            // only honest reading of which account they meant.
            throw new Error(
              "[hyfae] the selected extension account does not match the key " +
                "the extension answered with — pick the account the extension holds, " +
                "or switch the extension's key",
            );
          }
        }
        // ADR 0044: the sign-in this browser was asked to keep, read by the one
        // boot that cannot have asked for it — a credential-less one. A boot with
        // a passphrase typed, a create, an import, a picker's tap or the
        // extension's row already carries its own answer, and taking a saved
        // passphrase in front of any of those would be this file repeating the
        // mistake the mode pointer used to make: a stored yes outvoting what the
        // reader actually asked for on this screen.
        //
        // Unwrapping is the whole of it: what comes out is the string the gate
        // would have handed hy_init, so the engine cannot tell a resume from a
        // typing and nothing new holds a key. The hold outranks it for the
        // obvious reason — an unanswered log out asked not to be opened, and this
        // path is exactly how it would have been undone.
        let bootPassword = password || "";
        let resumedFor = "";
        if (!sessionHeld && !extensionWanted && !explicit) {
          let remembered = [];
          try {
            remembered = await rememberedSignIns(slots);
          } catch (err) {
            console.warn("[hyfae] saved sign-in store unreadable:", err);
          }
          // Which account this browser keeps signed in. The preload above already
          // settled on the only local account there is, when there was one; with
          // several accounts on the device, one remembered sign-in is still
          // unambiguous and two are not, so the browser asks a person which they
          // mean rather than choosing their account for them.
          const target = chosen
            ? remembered.find((m) => m.slot.pubkey8 === chosen.pubkey8)
            : remembered.length === 1
              ? remembered[0]
              : null;
          if (target) {
            try {
              bootPassword = await unwrapPassphrase(target.rec);
              chosen = target.slot;
              resumedFor = target.slot.pubkey8;
            } catch (err) {
              // The record cannot be opened: storage restored from another
              // browser, an eviction that took the key and left the ciphertext,
              // a row written by a version that wrapped something else. Either
              // way it is not a sign-in any more, so it goes, the gate is told
              // through takeResumeNote below, and the boot continues as the
              // credential-less boot it is — which lands on the passphrase form,
              // the screen that can still open the account.
              try {
                await idbDelete(RESUME_PREFIX + target.slot.pubkey8);
              } catch (err2) {
                console.warn("[hyfae] unreadable sign-in record not removed:", err2);
              }
              resumeNote = true;
              console.warn(
                "[hyfae] the saved sign-in could not be opened, asking instead:",
                err,
              );
            }
          }
        }
        // A boot that opens the extension's key carries no envelope, whatever
        // slot the preload above happened to settle on: an extension account has
        // no envelope to open (design 01), and handing hy_init both a local
        // envelope and an extension pubkey would let it open the key the reader
        // did not pick. Single-account browsers hit this exactly once — the
        // "the only local one there is" habit preloading a slot for a boot that
        // then asked for the extension's key instead (auth-login ticket 03).
        const sealedKey =
          !extensionWanted && chosen && chosen.mode !== "extension"
            ? chosen.envelope || ""
            : "";
        const reply = new Promise((resolve, reject) => {
          const onReady = (e) => {
            if (e.data && e.data.t === "ready") {
              w.removeEventListener("message", onReady);
              resolve(e.data);
            }
          };
          w.addEventListener("message", onReady);
          // base: the document's URL, so the blob-hosted worker can
          // resolve wasm_exec.js / hyfae.wasm (its own location is the
          // opaque blob: URL).
          w.postMessage({
            t: "init",
            // bootPassword, not password: the same string when the reader typed
            // it, the unwrapped one when this boot was resumed (ADR 0044). The
            // engine's argument cannot tell which, and is not meant to.
            password: bootPassword,
            createAccount: !!createAccount,
            restore: restore || "",
            ncryptsec: ncryptsec || "",
            ncryptsecPassword: ncryptsecPassword || "",
            sealedKey: sealedKey,
            slots: publicSlots(slots),
            accountPubkey: selector,
            legacyMnemonic: legacyMnemonic,
            identityMode: extensionWanted ? "extension" : "local",
            pubkey: extensionPubkey,
            disableBootstrapRelays: !!disableBootstrapRelays,
            mediaHttpAllowPrivate: !!mediaHttpAllowPrivate,
            base: document.baseURI,
          });
        });
        const ready = await reply;
        if (ready.status === 0) {
          // The pointer says which identity this browser last ACTUALLY opened —
          // a record, not a request, and written here rather than by a settings
          // row so it cannot disagree with the session the reader is in
          // (auth-login ticket 03). It is what a reload reads to resume the same
          // account, so a browser whose last session ran under an extension
          // reloads into that extension and one that created a local key reloads
          // into that key — and a stale value from the old toggle starts
          // correcting itself on the first boot that succeeds.
          //
          // Only a success writes. A boot that refused opened nothing, so the
          // last thing the reader actually used is still the truest answer to
          // "which account is this browser's".
          try {
            await idbSet(
              IDENTITY_MODE_KEY,
              extensionWanted ? "extension" : "local",
            );
          } catch (err) {
            // Best effort: the engine is running, and the pointer only decides
            // what an unanswered reload reaches for.
            console.warn("[hyfae] identity pointer not written:", err);
          }
        }
        let sealedPubkey8 = "";
        if (ready.status === 0 && ready.newSealedKey) {
          // Only a boot that succeeded gets to write the account record: a
          // create that then failed its boot must leave the previous envelope
          // where it was, or a failed retry would have locked the user out of
          // the account they already had. The packet the engine handed over
          // is the record's identity halves plus the new envelope; the merge
          // keeps whatever name and avatar the picker already knew.
          try {
            const packet = JSON.parse(ready.newSealedKey);
            await idbMergeSlot({
              pubkey8: packet.pubkey8,
              pubkey: packet.pubkey,
              mode: packet.mode,
              envelope: packet.sealedKey,
            });
            keyPersistedBySlot[packet.pubkey8] = true;
            sealedPubkey8 = packet.pubkey8 || "";
          } catch (err) {
            // Loud, and now also reported: the engine booted, so the user is
            // looking at a working node whose key this browser will forget on
            // reload. The recovery screen surfaces the false rather than
            // letting the reload discover it.
            let p8 = "";
            try {
              p8 = JSON.parse(ready.newSealedKey).pubkey8 || "";
            } catch (_) {
              // Both write and parse failed; the warn below names neither.
            }
            if (p8) keyPersistedBySlot[p8] = false;
            console.error(
              "[hyfae] key persistence failed — a reload will find no account "
                + "on this device (write the recovery phrase down):",
              err,
            );
          }
        }
        if (ready.status === 0 && extensionWanted && extensionPubkey) {
          // The marker record: an extension account is a slot with no
          // envelope (design 01), and this is the moment it comes into
          // existence — the key itself was never this browser's to store, so
          // there is nothing else that could have written the row the picker
          // lists it by. Written for either way in, the gate's row and the
          // picker's own re-tap; auth-login ticket 03 moved the choice here,
          // where the add path used to be a Settings toggle and a restart.
          // Best effort: the engine is already running under the extension's
          // key, and the picker learning the record next boot must not be
          // reported as the boot having failed.
          try {
            await idbMergeSlot({
              pubkey8: pubkey8Of(extensionPubkey),
              pubkey: extensionPubkey,
              mode: "extension",
            });
            keyPersistedBySlot[pubkey8Of(extensionPubkey)] = null;
          } catch (err) {
            console.warn("[hyfae] extension account record not written:", err);
          }
        }
        if (resumedFor && ready.status !== 0) {
          // The saved passphrase opened nothing. Deleting the record is the
          // self-healing half of ADR 0044: a row that produces a refusal on
          // every reload has no other way out, because the reader typing the
          // right passphrase does not touch it (only a re-wrap or a log out
          // does), so the refusal would repeat on each load until somebody
          // cleared the browser's data. What it costs is one more typing, and
          // the note says which thing stopped working.
          //
          // It cannot tell "this passphrase is stale" from "the engine refused
          // for a reason that has nothing to do with the key" — a store that
          // failed answers the same way — and losing a sign-in to that is the
          // cheaper mistake, since the reader finds out by being asked once.
          try {
            await idbDelete(RESUME_PREFIX + resumedFor);
            resumeNote = true;
            console.warn(
              "[hyfae] the saved sign-in did not open the account; it is " +
                "removed and the passphrase will be asked for",
            );
          } catch (err) {
            console.warn("[hyfae] stale sign-in record not removed:", err);
          }
        }
        if (ready.status === 0 && keepSignedIn && !extensionWanted) {
          // The ask, honoured one boot late: the passphrase that just opened
          // this account gets wrapped for it (ADR 0044). After the success and
          // after the envelope write, for the reason those two share with this
          // file's oldest rule — a boot that failed opened nothing, and a boot
          // whose envelope did not land would resume into an empty device.
          //
          // A refusal here is not fatal and is not reported to the reader: the
          // session they asked for is running, and what they lose is the
          // convenience, discovered as one more passphrase on the next reload
          // rather than as a promise that was quietly not kept.
          const p8 = sealedPubkey8 || pubkey8Of(chosen ? chosen.pubkey : "");
          try {
            if (!(await enrollResume(p8, bootPassword))) {
              console.warn(
                "[hyfae] this browser cannot keep the sign-in (no sealed key " +
                  "for this account, or no WebCrypto) — it will ask again",
              );
            }
          } catch (err) {
            console.warn("[hyfae] sign-in not saved:", err);
          }
        }
        if (ready.status !== 0) {
          // A failed boot must not be memoized. initPromise exists so two
          // concurrent initialize() calls cannot boot two engines, and a
          // SUCCESS worth caching is exactly what it caches; caching a
          // failure instead would freeze it, and user-testing ticket 01's
          // "Try again" would re-display one error forever. Tear this
          // Worker down so the next init() starts a clean one (the wasm
          // instance, its OPFS handles and its event pump all die with it).
          // `worker` holds the promise that resolves to the Worker - that is
          // what makes ensureWorker idempotent - so terminating is itself
          // async, and a rejected boot promise has no Worker to terminate.
          initPromise = null;
          const dying = worker;
          worker = null;
          pendingEvents = [];
          if (dying !== null) {
            dying.then(
              (w) => {
                w.terminate();
              },
              () => null,
            );
          }
        }
        // `error` is the engine's own JSON for why a nonzero status happened
        // (hy_last_error_json), passed through untouched: this glue owns the
        // transport, not the interpretation, and WasmHyfaeEngine turns it
        // into the screen the user sees.
        return {
          status: ready.status,
          newSealedKey: ready.newSealedKey,
          error: ready.error,
        };
      })();
      // The other half of not memoizing a failure. A boot that REJECTED never
      // reached hy_init at all — the async-only part of the handshake is the
      // only thing that rejects here, an extension that is absent or that the
      // reader just refused — so there is no wasm engine to tear down, only the
      // cached refusal to drop. Without this the second tap on the gate's
      // extension row returns the first refusal from the cache, and "the
      // extension denied it, ask again" becomes a screen that can never be
      // escaped (the reason this promise is not memoized blindly in the first
      // place, spelled out where a refused boot is dropped after hy_init).
      initPromise.catch(() => {
        initPromise = null;
      });
      return initPromise;
    },

    // Resolves hy_send_json's real status (parity with FfiHyfaeEngine.send):
    // each call carries an id the worker echoes in its {t:"sent"} reply, so
    // concurrent sends resolve to their own statuses, never each other's.
    send(json) {
      return ensureWorker().then((w) => {
        const id = ++sendSeq;
        const reply = new Promise((resolve) => {
          const onSent = (e) => {
            if (e.data && e.data.t === "sent" && e.data.id === id) {
              w.removeEventListener("message", onSent);
              resolve(e.data.status);
            }
          };
          w.addEventListener("message", onSent);
          w.postMessage({ t: "send", json: json, id: id });
        });
        return reply;
      });
    },

    cancelRequest(requestId) {
      return ensureWorker().then((w) => {
        w.postMessage({ t: "cancel", requestId: requestId });
      });
    },

    // The browser render path's byte door (ADR 0038): hy_read_blob's
    // bytes for a resolved media path, correlated by id exactly like
    // send() — the feed resolves N attachments concurrently, and an
    // uncorrelated reply would hand one card another card's JPEG.
    // The structured clone COPIES (no transfer list): the worker's Go
    // runtime keeps serving and re-rendering from the same bytes, and
    // there is no transferring wasm memory anyway. Null means miss —
    // evicted, or a row that outlived its in-RAM bytes across a reload.
    readBlob(path) {
      return ensureWorker().then((w) => {
        const id = ++blobSeq;
        const reply = new Promise((resolve) => {
          const onBytes = (e) => {
            if (e.data && e.data.t === "blobBytes" && e.data.id === id) {
              w.removeEventListener("message", onBytes);
              resolve(e.data.bytes || null);
            }
          };
          w.addEventListener("message", onBytes);
          w.postMessage({ t: "readBlob", path: path, id: id });
        });
        return reply;
      });
    },

    // ADR 0027: whether a NIP-07 provider is present on this page — since
    // auth-login ticket 03 the gate's input for whether to offer the extension
    // row at all (a row that would be refused is not offered; the reader gets
    // the other three ways in instead). Read-only probe; no permission prompts
    // (getPublicKey is only called at init, by the boot that row starts).
    //
    // The mode itself has no setter any more. It used to be chosen here, by a
    // Settings switch, for whichever boot came next; it is now written below,
    // after a boot that succeeded, because which key opens this browser is a
    // fact about the account the reader chose rather than a device setting.
    get nip07Available() {
      return !!(window.nostr && window.nostr.getPublicKey);
    },

    // ADR 0044: whether this browser could hold a saved sign-in at all, which is
    // the account gate's input for offering the "keep me signed in" ask. Absent
    // rather than greyed out, the rule the extension's row settled: no WebCrypto
    // (an insecure context), no IndexedDB, and every native tier — where there is
    // no browser to keep anything, and the checkbox would be a question with
    // nobody behind it.
    //
    // Deliberately not "is there already one": the row is the way a first one
    // gets made, so asking this before enrolment could never answer yes.
    get canKeepSignedIn() {
      return canWrapPassphrase();
    },

    // ADR 0044: read-once answer to "did this load throw away a saved sign-in it
    // could not open?". One-shot because the sentence is about one event on this
    // load: the gate shows it above the passphrase it is now asking for, and a
    // later gate in the same session — one the reader reached by logging out, say
    // — would be reading it as news long after it stopped being true.
    takeResumeNote() {
      const note = resumeNote;
      resumeNote = false;
      return note;
    },

    // auth-login ticket 01: log out asks this browser to keep the gate shut
    // behind it, so the next load (or this one's own credential-less re-boot)
    // reads the ask instead of the stored identity. Called BEFORE the shutdown
    // rather than after it: a close that is interrupted - tab closed mid-way, a
    // shutdown that throws, a reload that beats the write - must fail toward
    // the lock screen, because "left, but had to come back in" is recoverable
    // and "still in, though I asked to be out" is the thing the reader cannot
    // see or undo.
    //
    // It names no account on purpose. A log out closes this browser's session;
    // which account opens next is the gate's to be asked about.
    //
    // Since ADR 0044 it also destroys every saved sign-in, for that same reason:
    // "signed out" is the one property a reader is entitled to assume without
    // reading about the design, and a resume that survived a log out would undo
    // the ticket that wrote this method. Both halves are asked BEFORE the node
    // stops, so a close interrupted in between fails toward the lock screen —
    // held, and with nothing left to resume through.
    //
    // The deletes are best effort after the hold is written: an ask that landed
    // with a stale record behind it still keeps the reader at the gate, which is
    // the outcome that had to be safe, while the reverse (records gone, gate not
    // held) would let a credential-less boot walk back in.
    async holdSession() {
      await idbSet(SESSION_HELD_KEY, "1");
      try {
        for (const key of await idbKeysWithPrefix(RESUME_PREFIX)) {
          await idbDelete(key);
        }
      } catch (err) {
        console.warn("[hyfae] saved sign-ins not revoked on log out:", err);
      }
    },

    // Tear the engine down — which since ticket 05 is what "log out" means:
    // there is no locked flag to set on a node that no longer exists, and the
    // sealed key goes with the process that had it open.
    shutdown() {
      const w = worker;
      if (w === null) return Promise.resolve();
      // The memoized boot goes with the engine. initPromise exists so two
      // concurrent initialize() calls cannot boot two engines, and the success
      // worth caching is exactly what it caches; but a log out is followed by a
      // boot with credentials nobody has typed yet, so leaving a resolved
      // success here would hand the NEXT WasmHyfaeEngine this promise and let
      // it believe it had booted against a worker it is about to terminate.
      initPromise = null;
      keyPersistedBySlot = {};
      worker = null;
      // The sink and any pre-sink backlog die with the engine — a
      // post-shutdown flush into a stale sink would deliver events
      // from an engine that no longer exists (defense in depth: the
      // Dart side also tears its subscription down at shutdown).
      eventSink = null;
      pendingEvents = [];
      // `worker` holds the promise that resolves to the Worker (that is what
      // makes ensureWorker idempotent), so the handshake below has to await it
      // rather than postMessage to it — and a Worker that never came up leaves
      // nothing to hand-shake with, which is a completed shutdown, not a failed
      // one.
      return Promise.resolve(w).then(
        (live) =>
          new Promise((resolve) => {
            // The handshake is BOUNDED and the worker TERMINATED either way
            // (reload-freeze fix, 2026-12-09): hy_shutdown's Go teardown
            // waits on pump/relay closes that a dead socket can stall, and
            // an unbounded await here hung _logOut before _boot — the
            // white screen after a few relogins. The old code also never
            // terminated the worker after the handshake, leaking a full
            // wasm runtime plus its OPFS sync handles per log out; enough
            // of those and the next boot's _opfs_init starves. A worker
            // that answered shutdownDone has nothing left to serve, and
            // one that never answers is exactly the one to kill.
            let settled = false;
            const finish = () => {
              if (settled) return;
              settled = true;
              try {
                live.terminate();
              } catch (_) {
                // Already gone: the page navigated mid-shutdown.
              }
              resolve();
            };
            const onDone = (e) => {
              if (e.data && e.data.t === "shutdownDone") {
                live.removeEventListener("message", onDone);
                finish();
              }
            };
            live.addEventListener("message", onDone);
            live.postMessage({ t: "shutdown" });
            // 5s: longer than the healthy teardown, shorter than a user's
            // patience with a frozen screen. Terminating mid-teardown is
            // safe — the next boot spawns a clean worker (the same rule
            // the failed-boot path already applies).
            setTimeout(finish, 5000);
          }),
        () => undefined,
      );
    },

    // Whether the most recent boot's new envelope for THIS account reached
    // IndexedDB (null when the boot sealed nothing). The recovery-phrase
    // screen's warning input, answered per account since the records are
    // per account now: a browser holding several must be able to say which
    // one it would forget.
    keyPersistedFor(pubkey) {
      const v = keyPersistedBySlot[pubkey8Of(pubkey)];
      return v === undefined ? null : v;
    },

    // The picker rows for the locked gate (multi-account ticket 03): every
    // account record's public half, and nothing else. Matches the Go
    // listing op's answer shape (hy_slots_json), so the gate reads one row
    // shape across tiers.
    async slots() {
      let slots = [];
      try {
        slots = await idbListSlots();
      } catch (err) {
        console.warn("[hyfae] slot store unreadable:", err);
      }
      return publicSlots(slots);
    },

    // Deletes one account's local artifacts. The hold goes down before the
    // worker dies so an interrupted deletion cannot silently reopen a session.
    // OPFS is removed before the slot record: any storage failure therefore
    // leaves the account visible for an explicit retry instead of hiding it.
    async deleteAccount(pubkey) {
      if (typeof pubkey !== "string" || !/^[0-9a-f]{64}$/.test(pubkey)) {
        throw new Error("account deletion needs the account's full public key");
      }
      const slots = await idbListSlots();
      const slot = slots.find((r) => r && r.pubkey === pubkey);
      if (!slot) throw new Error("account not found on this device");
      await idbSet(SESSION_HELD_KEY, "1");
      await window.hyfaeWorkerBridge.shutdown();

      const root = await navigator.storage.getDirectory();
      const dbName = "hyfae_v3-" + slot.pubkey8 + ".db";
      for (const suffix of ["", "-journal", "-wal", "-mirror", "-mirror-journal"]) {
        await removeOpfsIfPresent(root, dbName + suffix);
      }
      await idbDelete(RESUME_PREFIX + slot.pubkey8);
      await idbDelete(SLOT_PREFIX + slot.pubkey8);
      delete keyPersistedBySlot[slot.pubkey8];
      return true;
    },

    // The web tier's demo answer (demo-account ticket 06): constant true,
    // because this file and hyfae.wasm are one build — the glue knowing
    // the seam is the honest probe, the web twin of hy_demo_seed's
    // defensive symbol lookup on native. A mismatched pair (a cached
    // wasm older than this bridge) surfaces at demoSeed instead, which
    // answers unavailable rather than hanging.
    get demoSeedAvailable() {
      return true;
    },

    // Seeds (or, with force, re-seeds) the scripted demo account in a
    // DEDICATED one-shot worker: the seed registers that runtime's only
    // _opfs_init against the demo's OPFS file, and the worker is
    // terminated when the answer lands, so the boot that follows spawns
    // its own runtime with handles to spare. Always resolves — the
    // worker answers demoSeeded on every path including a stale wasm —
    // with {ok, pubkey, pubkey8} or {ok:false, unavailable, error}.
    async demoSeed(force) {
      requestPersistence();
      let slots = [];
      try {
        slots = await idbListSlots();
      } catch (err) {
        console.warn("[hyfae] slot store unreadable:", err);
      }
      const w = await spawnEngineWorker();
      try {
        const outcome = await new Promise((resolve, reject) => {
          w.onmessage = (e) => {
            const msg = e.data;
            if (!msg) return;
            // The seed worker boots nothing, so no event, slotProfile,
            // or nip07req can arrive here — only the answer, or the
            // uncorrelated error the worker's catch-all posts.
            if (msg.t === "demoSeeded") resolve(msg);
            else if (msg.t === "error") reject(new Error(msg.message));
          };
          w.onerror = (e) =>
            reject(new Error(e.message || "the demo seed worker failed"));
          w.postMessage({
            t: "demoSeed",
            force: !!force,
            slots: publicSlots(slots),
            base: document.baseURI,
          });
        });
        if (!outcome.ok) {
          return {
            ok: false,
            unavailable: !!outcome.unavailable,
            error: outcome.error || "the demo seed was refused",
          };
        }
        if (outcome.packet) {
          // The record the engine cannot write itself — this thread is
          // the storage owner. A failed write answers failed, not done:
          // the boot the row just promised would open an empty account,
          // and the picker listing it is the bug this guard exists to
          // refuse.
          let packet;
          try {
            packet = JSON.parse(outcome.packet);
          } catch (err) {
            return {
              ok: false,
              error: "the seeded slot record could not be read: " + err,
            };
          }
          try {
            await idbMergeSlot({
              pubkey8: packet.pubkey8,
              pubkey: packet.pubkey,
              mode: packet.mode,
              displayName: packet.displayName,
              envelope: packet.sealedKey,
            });
          } catch (err) {
            return {
              ok: false,
              error: "the demo account did not reach storage: " + err,
            };
          }
        }
        return { ok: true, pubkey: outcome.pubkey, pubkey8: outcome.pubkey8 };
      } finally {
        // One-shot by design (see spawnEngineWorker's comment): dead
        // workers hold no OPFS handles and no _opfs_init, and the boot
        // this seed exists to precede spawns its own.
        w.terminate();
      }
    },

    // Stores a new envelope as this browser's account key for THE NAMED
    // ACCOUNT — the destination for the envelope an identity.changePassword
    // response carries, since the engine cannot write its own storage from
    // inside the synchronous Go call that re-sealed it. The caller knows
    // which account it changed (an unlocked engine opens exactly one), so the
    // record is keyed by the caller's word rather than a boot-time guess.
    // Rejects on a refused write so the sheet can say the change did not
    // land rather than reporting one that did.
    //
    // [passphrase] is the new one, and it is here for ADR 0044's second rule: a
    // saved sign-in that still holds the OLD passphrase is not a resume, it is a
    // refusal with extra steps — so the one write that knows both halves of the
    // change re-wraps, and the two can never disagree. It renews an enrolment
    // that exists and never makes one: a passphrase change is not consent to be
    // remembered, and the ask lives on the gate (ADR 0040's rule in its new form).
    async setSealedKey(pubkey, blob, passphrase) {
      await idbMergeSlot({
        pubkey8: pubkey8Of(pubkey),
        pubkey: pubkey,
        mode: "local",
        envelope: blob,
      });
      const p8 = pubkey8Of(pubkey);
      if (!passphrase) return;
      try {
        if (await idbGet(RESUME_PREFIX + p8)) {
          await idbSet(RESUME_PREFIX + p8, await wrapPassphrase(passphrase));
        }
      } catch (err) {
        // The change itself landed, which is what the caller is waiting to hear.
        // What this costs is the next reload asking for the passphrase — the
        // ordinary case, not a fault to report as one.
        console.warn("[hyfae] saved sign-in not re-wrapped after a change:", err);
      }
    },

    // The pre-ticket-05 plaintext key, for the one screen that can act on it:
    // offering the words to the restore path. Read-only — nothing here deletes
    // the only copy of a key.
    async readLegacyMnemonic() {
      try {
        return (await idbGet(MNEMONIC_KEY)) || null;
      } catch (_) {
        return null;
      }
    },

    // Hands a text file to the browser as a download (ticket 02) — the browser
    // tier's substitute for a keyring, which a page cannot reach. The anchor has
    // to live here: the Dart that asks for the save runs in the engine Worker, and
    // a Worker has no DOM.
    //
    // Resolves true when the save was started and false when it could not be
    // (a blocked blob: URL, a page without a body to hang the anchor on). It does
    // not pretend to know whether the file was kept, so the copy on the other end
    // says "check your downloads" rather than "saved".
    async saveFile(name, contents) {
      let url = null;
      try {
        url = URL.createObjectURL(
          new Blob([contents], { type: "text/plain;charset=utf-8" }),
        );
        const a = document.createElement("a");
        a.href = url;
        a.download = name;
        a.rel = "noopener";
        document.body.appendChild(a);
        a.click();
        a.remove();
        return true;
      } catch (_) {
        return false;
      } finally {
        // Revoked on a timer rather than inline: a blob URL released before the
        // download has been handed to the browser's save machinery arrives as an
        // empty file, which is the worst way for a backup to fail.
        if (url) setTimeout(() => URL.revokeObjectURL(url), 5000);
      }
    },

    // The passkey vault (ADR 0040 amendment, 2026-12-19). The functions live in
    // web/hyfae_passkey.js; these forwards exist so the Dart seam talks to one
    // object, the same rule every other method here follows. Both ceremonies
    // show the platform's own prompt — which is the vault's gate, and why the
    // reader answers it rather than this code hurrying it.
    async passkeySaveToVault(npub, secret) {
      return passkeySave(npub, secret);
    },

    async passkeyLoadFromVault() {
      return passkeyLoad();
    },

    // Asked once per page load by the recovery screen's capability read. A
    // page-level memoization because the answer needs a
    // getClientCapabilities() round trip, which is cheap but is still the
    // browser's answer rather than this code's opinion — and because the
    // screen asks it before rendering, a probe per frame would be the cost.
    get passkeyVaultAvailable() {
      if (passkeyCapabilityPromise === null) {
        passkeyCapabilityPromise = passkeySupported()
          ? passkeyHasLargeBlob().catch(() => false)
          : Promise.resolve(false);
      }
      return passkeyCapabilityPromise;
    },

    // The model artifact delivery (tag-suggestion ticket 02): the
    // downloaded bytes land in OPFS (persistence) and in the engine
    // (suggesthost.storeModel, this session's suggestions). Resolves
    // once the worker confirms the write.
    writeModel(bytes) {
      return ensureWorker().then((w) => {
        const reply = new Promise((resolve) => {
          const onWritten = (e) => {
            if (e.data && e.data.t === "modelWritten") {
              w.removeEventListener("message", onWritten);
              resolve();
            }
          };
          w.addEventListener("message", onWritten);
          w.postMessage({ t: "writeModel", bytes: bytes });
        });
        return reply;
      });
    },

    // Whether the model artifact is already in OPFS — the download
    // prompt's decision input (one-time offer, never re-shown once
    // the bytes are there).
    modelStatus() {
      return ensureWorker().then((w) => {
        const reply = new Promise((resolve) => {
          const onStatus = (e) => {
            if (e.data && e.data.t === "modelStatus") {
              w.removeEventListener("message", onStatus);
              resolve(e.data.present);
            }
          };
          w.addEventListener("message", onStatus);
          w.postMessage({ t: "modelStatus" });
        });
        return reply;
      });
    },

    get onEvent() {
      return eventSink;
    },

    set onEvent(fn) {
      eventSink = fn;
      // Flush anything the worker emitted before the sink attached
      // (init() resolving races the engine's first subscription pushes).
      if (fn && pendingEvents.length > 0) {
        const queued = pendingEvents;
        pendingEvents = [];
        for (const json of queued) fn(json);
      }
    },
  };

  // ===== RTC host (media-webrtc ticket 10) =====
  //
  // The engine Worker has no RTCPeerConnection (spec exposes it to
  // Window only), so hyfae_worker.js installs a proxy shim and every
  // real peer connection lives HERE. This side owns the actual objects:
  // "pc<n>" ids from the shim's constructor, "dc<n>" ids from its
  // createDataChannel, "rdc<n>" ids for channels arriving through
  // ondatachannel. Async calls answer with {ok, val} / {ok:false, err};
  // events mirror-and-forward; the shim's synchronous property reads
  // are served by its local mirror, which these events keep current.
  const rtcObjs = new Map(); // id -> {kind:"pc", pc} | {kind:"dc", dc, pcId}
  let rtcIds = 1;

  function rtcReply(w, seq, ok, val, err) {
    if (!seq) return; // fire-and-forget (close, dc send)
    w.postMessage({ t: "rtc", op: "reply", seq: seq, ok: ok, val: val || null, err: err || "" });
  }

  function rtcDesc(d) {
    return d ? { sdp: d.sdp, type: d.type } : null;
  }

  function rtcFromWorker(w, msg) {
    // The relay-run harness chased a wasm media failure to this seam:
    // without this line a silent host-side hang looks like a vanished
    // reply, and the shim's pending promise waits out the fetch cap.
    console.log("[rtc-host] op=" + msg.op + (msg.name ? " call=" + msg.name : "") + (msg.ev ? " ev=" + msg.ev : "") + " pc=" + msg.pc + " seq=" + msg.seq);
    try {
      if (msg.op === "new") {
        const pc = new RTCPeerConnection(msg.cfg || undefined);
        rtcObjs.set(msg.id, { kind: "pc", pc: pc });
        pc.onicecandidate = (e) => {
          w.postMessage({
            t: "rtc", pc: msg.id, ev: "icecandidate",
            cand: e.candidate ? e.candidate.toJSON() : null,
            gathering: pc.iceGatheringState,
            // the shim mirrors localDescription so the bridge's
            // LocalDescription() read (the SDP the batcher embeds
            // candidates into) is current, not the set-time snapshot
            local: rtcDesc(pc.localDescription),
          });
        };
        pc.oniceconnectionstatechange = () => {
          w.postMessage({
            t: "rtc", pc: msg.id, ev: "state",
            ice: pc.iceConnectionState, conn: pc.connectionState,
            evIce: true, evConn: false,
          });
        };
        pc.onconnectionstatechange = () => {
          w.postMessage({
            t: "rtc", pc: msg.id, ev: "state",
            ice: pc.iceConnectionState, conn: pc.connectionState,
            evIce: false, evConn: true,
          });
        };
        pc.onicegatheringstatechange = () => {
          w.postMessage({ t: "rtc", pc: msg.id, ev: "gathering", gathering: pc.iceGatheringState });
        };
        pc.ondatachannel = (e) => {
          const id = "rdc" + rtcIds++;
          rtcObjs.set(id, { kind: "dc", dc: e.channel, pcId: msg.id });
          wireWorkerDC(w, id, e.channel, msg.id);
          w.postMessage({
            t: "rtc", pc: msg.id, ev: "datachannel",
            dc: { id: id, label: e.channel.label, readyState: e.channel.readyState },
          });
        };
        return;
      }
      if (msg.op === "dccreate") {
        const host = rtcObjs.get(msg.pc);
        if (!host) return rtcReply(w, 0, false, null, "unknown pc " + msg.pc);
        const dc = host.pc.createDataChannel(msg.label, msg.init || undefined);
        rtcObjs.set(msg.id, { kind: "dc", dc: dc, pcId: msg.pc });
        wireWorkerDC(w, msg.id, dc, msg.pc);
        return;
      }
      if (msg.op === "dcsend") {
        const host = rtcObjs.get(msg.dc);
        if (!host) return;
        host.dc.send(new Uint8Array(msg.data));
        return;
      }
      if (msg.op === "dcclose") {
        const host = rtcObjs.get(msg.dc);
        if (host) host.dc.close();
        return;
      }
      if (msg.op === "call") {
        const host = rtcObjs.get(msg.pc);
        if (!host) return rtcReply(w, msg.seq, false, null, "unknown pc " + msg.pc);
        const pc = host.pc;
        const args = msg.args || [];
        let p;
        switch (msg.name) {
          case "createOffer":
          case "createAnswer":
            p = pc[msg.name](args[0] || undefined).then((d) => ({ sdp: d.sdp, type: d.type }));
            break;
          case "setLocalDescription":
            p = pc.setLocalDescription(args[0] || undefined).then(() => ({ local: rtcDesc(pc.localDescription) }));
            break;
          case "setRemoteDescription":
            p = pc.setRemoteDescription(args[0] || undefined).then(() => ({ remote: rtcDesc(pc.remoteDescription) }));
            break;
          case "addIceCandidate":
            p = pc.addIceCandidate(args[0] || undefined).then(() => null);
            break;
          case "getConfiguration":
            p = Promise.resolve(pc.getConfiguration());
            break;
          case "close":
            pc.close();
            p = Promise.resolve(null);
            break;
          default:
            return rtcReply(w, msg.seq, false, null, "rtc host: no such call " + msg.name);
        }
        p.then(
          (val) => {
            rtcReply(w, msg.seq, true, val, "");
          },
          (err) => rtcReply(w, msg.seq, false, null, String(err && err.message || err)),
        );
      }
    } catch (err) {
      rtcReply(w, msg.seq || 0, false, null, String(err && err.message || err));
    }
  }

  // Push a real data channel's events across: the shim mirrors
  // readyState before each handler fires, because pion's bridge reads
  // the property synchronously inside its handlers.
  function wireWorkerDC(w, id, dc, pcId) {
    dc.onopen = () => {
      w.postMessage({ t: "rtc", pc: pcId, dc: id, ev: "open" });
    };
    dc.onmessage = (e) => {
      w.postMessage({ t: "rtc", pc: pcId, dc: id, ev: "message", data: e.data });
    };
    dc.onclosing = () => {
      w.postMessage({ t: "rtc", pc: pcId, dc: id, ev: "closing" });
    };
    dc.onclose = () => {
      w.postMessage({ t: "rtc", pc: pcId, dc: id, ev: "close" });
    };
    dc.onerror = (e) => {
      w.postMessage({
        t: "rtc", pc: pcId, dc: id, ev: "error",
        err: (e.error && e.error.message) || "data channel error",
      });
    };
  }

  // The worker's postMessage handle, probe/e2e surface only (the
  // checkpoint door rides it): production flows go through the bridge's
  // own methods. The memoized value is a Promise — unwrap it.
  window.hyfaeWorkerPost = async (msg) => {
    if (worker === null) return false;
    const w = await worker;
    w.postMessage(msg);
    return true;
  };

  // The mirror's pagehide door (the narrow-pipe fix): pagehide and
  // visibilitychange(hidden) are the two moments the browser warns a
  // page is going away, and the engine Worker's in-memory live database
  // dies with it. Forward both to the worker's checkpoint case, which
  // flushes the live database into the OPFS snapshot synchronously in
  // the worker while the page still lives. A worker that isn't booted
  // (or was shut down) has nothing to flush; the message is dropped by
  // the null check, never queued.
  function forwardCheckpoint() {
    if (worker === null) return;
    worker.postMessage({ t: "checkpoint" });
  }
  window.addEventListener("pagehide", forwardCheckpoint);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") forwardCheckpoint();
  });
})();
