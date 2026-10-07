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
  const waitingSend = new Map(); // not needed (fire and forget), kept minimal
  let eventSink = null;

  function ensureWorker() {
    if (worker === null) {
      worker = new Worker("hyfae_worker.js");
      worker.onmessage = (e) => {
        const msg = e.data;
        switch (msg.t) {
          case "event":
            if (eventSink) eventSink(msg.json);
            break;
          case "error":
            console.error("[hyfae worker]", msg.message);
            break;
        }
      };
      worker.onerror = (e) => {
        console.error("[hyfae worker] uncaught:", e.message || e);
      };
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
        const w = ensureWorker();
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
          w.postMessage({ t: "init", mnemonic: mnemonic });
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

    send(json) {
      const w = ensureWorker();
      w.postMessage({ t: "send", json: json });
      return Promise.resolve(0);
    },

    shutdown() {
      if (worker === null) return Promise.resolve();
      const w = worker;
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

    set onEvent(fn) {
      eventSink = fn;
    },
  };
})();
