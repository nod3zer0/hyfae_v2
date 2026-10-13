// Main-thread glue between the Flutter app (WasmHyfaeEngine, which
// reaches this as window.hyfaeWorkerBridge) and the engine Worker
// (hyfae_worker.js). Loaded by index.html before Flutter boots.
//
// Owns the browser-tier identity persistence: the worker hands back a
// freshly generated identity's mnemonic (the Go side publishes it via
// the hyfaeNewIdentityMnemonic global, never logging or sending it),
// and this glue stores it in IndexedDB — unencrypted, per the browser
// tier's settled design (Q21; a demo-tier tradeoff, not a claim about
// production custody).
"use strict";

const IDENTITY_DB = "hyfae-identity";
const IDENTITY_STORE = "kv";
const MNEMONIC_KEY = "mnemonic";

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

(function installBridge() {
  let worker = null;
  let initPromise = null;
  let eventSink = null;
  let pendingEvents = [];
  let sendSeq = 0;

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
  // including the identity mnemonic, which is not re-derivable. Chrome
  // grants the request unless the origin exceeds quota. The unit of
  // persistence is the whole origin: post cache and identity cannot be
  // marked separately, but the split is survivable by design — the cache
  // re-fetches from relays, and the identity's real backup is the
  // exportable mnemonic (the tier design keeps that seam open).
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
    // WasmHyfaeEngine.initialize() awaits this. The mnemonic is loaded
    // here (IndexedDB read), not inside the worker, so the worker stays
    // a pure engine host with no storage policy of its own.
    init() {
      if (initPromise !== null) return initPromise;
      initPromise = (async () => {
        // Before the first read/write: ask the browser to stop treating
        // our storage as evictable, so an identity generated this
        // session survives browser storage pressure.
        requestPersistence();
        const w = await ensureWorker();
        let mnemonic = "";
        try {
          mnemonic = (await idbGet(MNEMONIC_KEY)) || "";
        } catch (err) {
          console.warn("[hyfae] identity store unreadable:", err);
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
            mnemonic: mnemonic,
            base: location.href,
          });
        });
        const ready = await reply;
        if (ready.newMnemonic) {
          try {
            await idbSet(MNEMONIC_KEY, ready.newMnemonic);
          } catch (err) {
            console.error(
              "[hyfae] identity persistence failed — a reload will "
                + "generate a NEW identity (mnemonic could not be stored):",
              err,
            );
          }
        }
        return { status: ready.status, newMnemonic: ready.newMnemonic };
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

    shutdown() {
      if (worker === null) return Promise.resolve();
      const w = worker;
      // The sink and any pre-sink backlog die with the engine — a
      // post-shutdown flush into a stale sink would deliver events
      // from an engine that no longer exists (defense in depth: the
      // Dart side also tears its subscription down at shutdown).
      eventSink = null;
      pendingEvents = [];
      return new Promise((resolve) => {
        const onDone = (e) => {
          if (e.data && e.data.t === "shutdownDone") {
            w.removeEventListener("message", onDone);
            resolve();
          }
        };
        w.addEventListener("message", onDone);
        w.postMessage({ t: "shutdown" });
      });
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
