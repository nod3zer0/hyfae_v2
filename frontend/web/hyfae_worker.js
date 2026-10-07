// The browser tier's engine Worker: owns the Go wasm module and the
// OPFS sync access handles it persists through.
//
// Boot order (the danmestas go-sqlite3-opfs convention):
//   1. importScripts wasm_exec.js (defines the Go class)
//   2. pre-open the OPFS sync access handles for hyfae_v3.db + its
//      -journal/-wal siblings — FileSystemSyncAccessHandle is
//      Worker-only, which is why this whole engine lives here and not
//      on the main thread
//   3. instantiate + run hyfae.wasm (the same cmd/hyfae_ffi package
//      built for GOOS=js — its main() blocks forever, so go.run()
//      returns immediately and the exports stay live)
//   4. call _opfs_init(handles) — registers the VFS with the wasm
//      SQLite inside the engine (the VFS blocks on its own initReady
//      channel until this lands, so 3-before-4 is safe)
//
// Message protocol (JSON with a `t` type tag), mirrored by
// web/hyfae_bridge.js on the main thread:
//   main -> worker: {t:"init", mnemonic} | {t:"send", json} | {t:"shutdown"}
//   worker -> main: {t:"ready", status, newMnemonic} |
//                 {t:"event", json} | {t:"error", message}
"use strict";

const DB_NAME = "hyfae_v3.db";

async function openOpfsHandles() {
  const root = await navigator.storage.getDirectory();
  const handles = {};
  // The VFS resolves file names inside OPFS root, so the handles are
  // keyed by bare name (no subdirectory) — matching what SQLite asks
  // the VFS to open for DSN "file:hyfae_v3.db?vfs=opfs".
  for (const suffix of ["", "-journal", "-wal"]) {
    const name = DB_NAME + suffix;
    const fh = await root.getFileHandle(name, { create: true });
    handles[name] = await fh.createSyncAccessHandle();
  }
  return handles;
}

async function boot() {
  const handles = await openOpfsHandles();

  importScripts("wasm_exec.js");
  const go = new Go();
  const result = await WebAssembly.instantiateStreaming(
    fetch("hyfae.wasm"),
    go.importObject,
  );
  // go.run returns as soon as main() blocks (the wasm build's main is
  // `select {}`); the exports stay alive for the Worker's lifetime.
  go.run(result.instance);

  // Register the OPFS handles with the engine's SQLite VFS. Must run
  // before the first query; hy_init below is the first.
  self._opfs_init(handles);

  return result.instance;
}

// Event pump: drain the engine's bounded event ring every 50ms and
// forward each event individually. One hy_poll_event_json call returns
// everything accumulated since the last drain.
let pumpTimer = null;
function startEventPump() {
  if (pumpTimer !== null) return;
  pumpTimer = setInterval(() => {
    const events = self.hy_poll_event_json();
    if (!events) return;
    for (const e of events) {
      postMessage({ t: "event", json: e });
    }
  }, 50);
}

self.onmessage = async (e) => {
  const msg = e.data;
  try {
    switch (msg.t) {
      case "init": {
        // First message: boot the engine and hy_init it with the
        // OPFS DSN and the persisted mnemonic (empty = generate).
        await boot();
        const config = {
          dataDir: "/opfs",
          dbDsn: "file:" + DB_NAME + "?vfs=opfs",
          mnemonic: msg.mnemonic || "",
        };
        const status = self.hy_init(JSON.stringify(config));
        const newMnemonic = self.hyfaeNewIdentityMnemonic || null;
        postMessage({ t: "ready", status: status, newMnemonic: newMnemonic });
        if (status === 0) startEventPump();
        break;
      }
      case "send": {
        const status = self.hy_send_json(msg.json);
        if (status !== 0) {
          postMessage({ t: "error", message: "hy_send_json failed: " + status });
        }
        break;
      }
      case "shutdown": {
        self.hy_shutdown();
        if (pumpTimer !== null) clearInterval(pumpTimer);
        pumpTimer = null;
        postMessage({ t: "shutdownDone" });
        break;
      }
    }
  } catch (err) {
    postMessage({ t: "error", message: (err && err.message) || String(err) });
  }
};
