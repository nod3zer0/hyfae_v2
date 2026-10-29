// Main-thread glue between the Flutter app (WasmHyfaeEngine, which
// reaches this as window.hyfaeWorkerBridge) and the engine Worker
// (hyfae_worker.js). Loaded by index.html before Flutter boots.
//
// Owns the browser-tier key storage (user-testing ticket 05 rewrote what that
// means): the engine publishes a freshly sealed key via the hyfaeNewSealedKey
// global and this glue writes it to IndexedDB, then restores it into the next
// init's config. What is stored is the envelope — Argon2id + AES-256-GCM over
// the phrase, or over the bare key for an account adopted from a NIP-49 backup
// (backend/pkg/sealedkey, ADR 0040) — so a wrong passphrase reveals nothing,
// which is what replaced the older design of storing the mnemonic in the clear
// here (the Q21 demo-tier tradeoff, now closed). The recovery phrase never
// reaches this file: it leaves the engine only through identity.reveal, an op
// the user asks for.
"use strict";

const IDENTITY_DB = "hyfae-identity";
const IDENTITY_STORE = "kv";
// The pre-ticket-05 plaintext mnemonic. Still read — to tell the engine a
// legacy key exists, which makes it refuse with "legacy-plaintext" and name
// this store rather than mint a fresh identity — and never written, changed or
// deleted by this file. Deleting the only copy of somebody's key is not a
// side effect of booting.
const MNEMONIC_KEY = "mnemonic";
// The sealed envelope, ticket 05. A separate key rather than a replacement of
// MNEMONIC_KEY so an existing plaintext entry survives the upgrade untouched.
const SEALED_KEY = "sealedKey";
// ADR 0027: "extension" selects the NIP-07 browser-extension identity
// (window.nostr); "local" (or absent) keeps the mnemonic identity.
// Stored beside the mnemonic so switching modes never destroys the
// other mode's identity — switching back restores the same local key.
const IDENTITY_MODE_KEY = "identityMode";

function idbGet(key) {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(IDENTITY_DB, 1);
    open.onupgradeneeded = () => open.result.createObjectStore(IDENTITY_STORE);
    open.onerror = () => reject(open.error);
    open.onsuccess = () => {
      const db = open.result;
      const tx = db.transaction(IDENTITY_STORE, "readonly");
      const req = tx.objectStore(IDENTITY_STORE).get(key);
      req.onerror = () => reject(req.error);
      req.onsuccess = () => resolve(req.result);
      tx.oncomplete = () => db.close();
    };
  });
}

function idbSet(key, value) {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(IDENTITY_DB, 1);
    open.onupgradeneeded = () => open.result.createObjectStore(IDENTITY_STORE);
    open.onerror = () => reject(open.error);
    open.onsuccess = () => {
      const db = open.result;
      const tx = db.transaction(IDENTITY_STORE, "readwrite");
      const req = tx.objectStore(IDENTITY_STORE).put(value, key);
      req.onerror = () => reject(req.error);
      req.onsuccess = () => resolve();
      tx.oncomplete = () => db.close();
    };
  });
}

// ── NIP-07 (ADR 0027): main-thread window.nostr access ──────────────
//
// The engine runs in the Worker; the extension injects window.nostr
// into the page. These helpers are the only code that touches the
// extension API, keeping the realm boundary in one place.

function postNip07Reply(w, id, ok, value) {
  w.postMessage({ t: "nip07res", id: id, ok: ok, value: value });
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
  // null until a boot seals a key: true once IndexedDB took it, false when the
  // write failed and a reload will find no account. Exposed as
  // hyfaeWorkerBridge.keyPersisted for the create screen's warning.
  let keyPersisted = null;
  let eventSink = null;
  let pendingEvents = [];
  let sendSeq = 0;
  let blobSeq = 0;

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
          console.warn(
            "[hyfae] persistent storage DENIED — the browser may evict " +
              "local data (posts, settings, identity) under disk pressure",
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

  function ensureWorker() {
    if (worker === null) {
      // Blob-wrapped worker URL: under cross-origin isolation (Flutter's
      // --wasm dev server sends COOP/COEP) Chrome blocks Worker scripts
      // served without their own COEP header, which we can't add to a
      // server we don't control. Blob URLs are exempt — same technique
      // Flutter's skwasm worker uses. The worker keeps working from
      // real file URLs regardless (its internal fetches are absolute
      // against the document base, not the blob).
      worker = fetch("hyfae_worker.js")
        .then((r) => r.text())
        .then(
          (src) =>
            new Worker(
              URL.createObjectURL(new Blob([src], { type: "text/javascript" })),
            ),
        )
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
    // boot: the passphrase, and what this boot should adopt (nothing, a typed
    // phrase, an encrypted backup and the password that opens it). The key
    // material this device already holds is loaded here (IndexedDB reads), not
    // inside the worker, so the worker stays a pure engine host with no storage
    // policy of its own — and so the engine, whose hy_init is synchronous, never
    // has to await anything (ADR 0037). A pasted backup is different in kind from
    // that read: it is something the reader brought, it travels straight through
    // to hy_init, and it becomes this browser's account only by being sealed into
    // the envelope this same glue writes back (ADR 0040).
    init(password, createAccount, restore, ncryptsec, ncryptsecPassword) {
      if (initPromise !== null) return initPromise;
      initPromise = (async () => {
        // Before the first read/write: ask the browser to stop treating
        // our storage as evictable, so an identity generated this
        // session survives browser storage pressure.
        requestPersistence();
        const w = await ensureWorker();
        // The envelope this boot will be asked to open, and the pre-ticket-05
        // plaintext key if one is still lying around. Two reads, one for each
        // half of the upgrade: a device that has both is a device that was
        // mid-migration when the engine changed, and it gets a refusal naming
        // the plaintext key rather than a fresh account.
        let sealedKey = "";
        try {
          sealedKey = (await idbGet(SEALED_KEY)) || "";
        } catch (err) {
          console.warn("[hyfae] key store unreadable:", err);
        }
        let legacyMnemonic = "";
        try {
          legacyMnemonic = (await idbGet(MNEMONIC_KEY)) || "";
        } catch (err) {
          console.warn("[hyfae] identity store unreadable:", err);
        }
        if (legacyMnemonic && !sealedKey) {
          // Nothing here can adopt that key — the engine refuses it as a key by
          // design — so the plaintext entry is reported, not touched.
          console.warn(
            "[hyfae] a pre-ticket-05 plaintext key is in IndexedDB; the engine " +
              "will refuse it until the words are restored as a phrase",
          );
        }
        // Extension-identity mode (ADR 0027): resolve the extension's
        // pubkey BEFORE init — InitEngine is synchronous and cannot
        // await window.nostr.getPublicKey() itself, so this is the one
        // place the async-to-sync boundary is paid. A requested
        // extension that cannot answer (uninstalled, denied) fails the
        // init loudly: the app must not silently fall back to the
        // local identity, which would sign with a different key than
        // the user chose.
        let identityMode = "local";
        let extensionPubkey = "";
        try {
          identityMode = (await idbGet(IDENTITY_MODE_KEY)) || "local";
        } catch (err) {
          console.warn("[hyfae] identity store unreadable:", err);
        }
        if (identityMode === "extension") {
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
        }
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
            password: password || "",
            createAccount: !!createAccount,
            restore: restore || "",
            ncryptsec: ncryptsec || "",
            ncryptsecPassword: ncryptsecPassword || "",
            sealedKey: sealedKey,
            legacyMnemonic: legacyMnemonic,
            identityMode: identityMode,
            pubkey: extensionPubkey,
            base: location.href,
          });
        });
        const ready = await reply;
        if (ready.newSealedKey && ready.status === 0) {
          // Only a boot that succeeded gets to overwrite the account key: a
          // create that then failed its boot must leave the previous envelope
          // where it was, or a failed retry would have locked the user out of
          // the account they already had.
          try {
            await idbSet(SEALED_KEY, ready.newSealedKey);
            keyPersisted = true;
          } catch (err) {
            // Loud, and now also reported: the engine booted, so the user is
            // looking at a working node whose key this browser will forget on
            // reload. WasmHyfaeEngine surfaces keyPersisted as a warning on the
            // recovery-phrase screen rather than letting the reload discover it.
            keyPersisted = false;
            console.error(
              "[hyfae] key persistence failed — a reload will find no account "
                + "on this device (write the recovery phrase down):",
              err,
            );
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

    // ADR 0027: whether a NIP-07 provider is present on this page —
    // the settings toggle's enable/disable input. Read-only probe; no
    // permission prompts (getPublicKey is only called at init).
    get nip07Available() {
      return !!(window.nostr && window.nostr.getPublicKey);
    },

    // ADR 0027: select the identity mode for the NEXT init. "extension"
    // runs the engine under window.nostr; "local" restores the mnemonic
    // identity. Persisted beside the mnemonic (never over it): the
    // local key survives a mode switch intact. No effect on a running
    // engine — identity is boot-time state; toggling mid-session would
    // leave events signed by two different keys.
    async setIdentityMode(mode) {
      await idbSet(IDENTITY_MODE_KEY, mode);
    },

    // The persisted mode, for rendering the toggle's current state.
    async identityMode() {
      try {
        return (await idbGet(IDENTITY_MODE_KEY)) || "local";
      } catch (_) {
        return "local";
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
      keyPersisted = null;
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
            const onDone = (e) => {
              if (e.data && e.data.t === "shutdownDone") {
                live.removeEventListener("message", onDone);
                resolve();
              }
            };
            live.addEventListener("message", onDone);
            live.postMessage({ t: "shutdown" });
          }),
        () => undefined,
      );
    },

    // Whether the last boot's sealed key reached IndexedDB (null when no boot
    // produced one). The recovery-phrase screen's warning input.
    get keyPersisted() {
      return keyPersisted;
    },

    // Stores a new envelope as this browser's account key — the destination for
    // the envelope an identity.changePassword response carries, since the engine
    // cannot write its own storage from inside the synchronous Go call that
    // re-sealed it. Rejects on a refused write so the sheet can say the change
    // did not land rather than reporting one that did.
    async setSealedKey(blob) {
      await idbSet(SEALED_KEY, blob);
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
})();
