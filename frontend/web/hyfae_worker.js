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
//   main -> worker: {t:"init", password, createAccount, restore, ncryptsec,
//                    ncryptsecPassword, sealedKey, identityMode, pubkey, base} |
//                   {t:"send", json, id} |
//                   {t:"readBlob", path, id} | {t:"writeModel", bytes} |
//                   {t:"modelStatus"} | {t:"shutdown"}
//   worker -> main: {t:"ready", status, newSealedKey, error} | {t:"sent", id, status} |
//                 {t:"blobBytes", id, bytes} |
//                 {t:"event", json} | {t:"error", message} | {t:"shutdownDone"} |
//                 {t:"modelWritten"} | {t:"modelStatus", present}
"use strict";

const DB_NAME = "hyfae_v3.db";

// The tag-suggestion model artifact's OPFS filename — mirrors the Go
// side's artifactName (backend/cmd/hyfae_ffi/suggesthost.go). The
// engine cannot read OPFS itself, so the worker persists the bytes
// here and replays them through suggesthost.storeModel at boot: the
// download is genuinely one-time across reloads.
const MODEL_NAME = "static-embedding.hyfm";

// This Worker is created from a blob URL wrapping this same file: under
// cross-origin isolation (Flutter's --wasm dev server sends COOP/COEP
// for skwasm), Chrome refuses to load a Worker script whose response
// lacks its own COEP header (net::ERR_BLOCKED_BY_RESPONSE
// coep-frame-resource-needs-coep-header) — a server we don't control
// (flutter run) can't add one. A blob: URL sidesteps the check entirely,
// which is exactly how Flutter's own skwasm worker loads. But the blob
// URL is opaque, so relative URLs inside the worker cannot resolve
// against location.href — the host sends the document's base with the
// init message (msg.base), and resolveUrl() builds absolute URLs from
// it. When served as a plain file the base is location.href itself and
// everything works either way.
function resolveUrl(name, base) {
  return new URL(name, base || location.href).href;
}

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

// The model artifact's OPFS persistence (tag-suggestion ticket 02).
// Plain async file handles (not sync access handles): only SQLite's
// VFS needs FileSystemSyncAccessHandle, and those are exclusive-lock
// objects we would have to juggle — a plain writable handle is the
// right tool for a write-once-read-at-boot file.
async function writeModelFile(bytes) {
  const root = await navigator.storage.getDirectory();
  const fh = await root.getFileHandle(MODEL_NAME, { create: true });
  const writable = await fh.createWritable();
  await writable.write(bytes);
  await writable.close();
}

async function modelFileExists() {
  const root = await navigator.storage.getDirectory();
  try {
    await root.getFileHandle(MODEL_NAME);
    return true;
  } catch (_) {
    return false;
  }
}

// Re-ingest the persisted model through the engine's op — the Go side
// cannot read OPFS, so the bytes cross the wire contract on every
// boot. The op answers empty on absence, so a missing file is a no-op.
async function replayModelIntoEngine() {
  if (!(await modelFileExists())) return;
  const root = await navigator.storage.getDirectory();
  const fh = await root.getFileHandle(MODEL_NAME);
  const file = await fh.getFile();
  const buf = await file.arrayBuffer();
  const bytes = new Uint8Array(buf);
  // base64: the op's payload shape (see suggesthost.go).
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode.apply(
      null,
      bytes.subarray(i, i + chunk),
    );
  }
  const b64 = btoa(binary);
  const req = {
    requestId: Date.now(),
    module: "suggesthost",
    operation: "storeModel",
    type: "command",
    payload: { dataBase64: b64 },
  };
  self.hy_send_json(JSON.stringify(req));
}

async function boot(base) {
  const handles = await openOpfsHandles();

  importScripts(resolveUrl("wasm_exec.js", base));
  const go = new Go();
  const result = await WebAssembly.instantiateStreaming(
    fetch(resolveUrl("hyfae.wasm", base)),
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

// NIP-07 plumbing (ADR 0027): the wasm module's extensionSigner calls
// hyfaeNip07Bridge.request(op, params) — a global the Go side installs
// at startup — which parks the calling goroutine on a Promise and hands
// the request here. window.nostr lives on the main thread, not in a
// Worker, so the request crosses realms by postMessage and the reply
// comes back through the bridge's settleRequest, resolving the parked
// goroutine. Ids are Go-side; this side routes only.
self.hyfaeNip07Out = (id, op, params) => {
  postMessage({ t: "nip07req", id: id, op: op, params: params });
};

self.onmessage = async (e) => {
  const msg = e.data;
  try {
    switch (msg.t) {
      case "init": {
        // First message: boot the engine and hy_init it with the OPFS DSN
        // plus this browser's account half (user-testing ticket 05): the
        // passphrase, what to do with it, and the sealed envelope the bridge
        // read out of IndexedDB beforehand — the engine cannot await a storage
        // read from inside the synchronous hy_init, so its host supplies the
        // bytes in both directions (ADR 0037).
        // msg.base is the document's URL, for resolving wasm_exec.js
        // and hyfae.wasm when this worker runs from a blob URL.
        // msg.identityMode/pubkey (ADR 0027): the bridge resolved
        // window.nostr.getPublicKey() on the main thread before init
        // when the extension identity is selected — the engine config
        // carries both straight through to identityFor.
        await boot(msg.base);
        const config = {
          dataDir: "/opfs",
          dbDsn: "file:" + DB_NAME + "?vfs=opfs",
          password: msg.password || "",
          createAccount: !!msg.createAccount,
          restore: msg.restore || "",
          // A NIP-49 backup the reader brought, and the password that opens it
          // (ADR 0040). Two fields and not one string, because they are two
          // secrets by design: this password was chosen when the backup was made
          // and never changes, while `password` above is this browser's sealing
          // passphrase and is re-seated by every passphrase change. This worker
          // only carries them to hy_init and never reads either.
          ncryptsec: msg.ncryptsec || "",
          ncryptsecPassword: msg.ncryptsecPassword || "",
          sealedKey: msg.sealedKey || "",
          // The pre-ticket-05 plaintext key, kept in the config for one
          // purpose: a non-empty value makes the engine refuse with
          // "legacy-plaintext" and name the browser identity store, instead of
          // quietly generating a fresh identity and orphaning the account whose
          // events are already on relays. This worker never reads its contents
          // beyond passing the field along, and nothing here deletes it.
          mnemonic: msg.legacyMnemonic || "",
          identityMode: msg.identityMode || "local",
          pubkey: msg.pubkey || "",
        };
        const status = self.hy_init(JSON.stringify(config));
        // The envelope the engine sealed during this boot, if it sealed one
        // (create/restore). Read-and-clear: a later init in this same worker
        // must not find yesterday's envelope waiting under the same name.
        const newSealedKey = self.hyfaeNewSealedKey || null;
        try {
          delete self.hyfaeNewSealedKey;
        } catch (err) {
          console.warn("[hyfae] could not clear hyfaeNewSealedKey:", err);
        }
        // A nonzero status is all the wasm ABI can carry in a number; the
        // reason rides beside it, read straight off the module. Guarded
        // because a stale hyfae.wasm (built before hy_last_error_json
        // existed) throws TypeError on a missing function, and losing the
        // ready message entirely would hang init() forever.
        let initError = null;
        if (status !== 0) {
          try {
            initError = self.hy_last_error_json();
          } catch (err) {
            console.warn("[hyfae] hy_last_error_json unavailable:", err);
          }
        }
        postMessage({
          t: "ready",
          status: status,
          newSealedKey: newSealedKey,
          error: initError,
        });
        if (status === 0) {
          startEventPump();
          // The model artifact, when the user downloaded it once, is
          // re-ingested every boot (the Go side cannot read OPFS).
          await replayModelIntoEngine();
        }
        break;
      }
      case "writeModel": {
        // Persist the downloaded artifact, then hand the bytes to
        // the engine through the storeModel op — the download UI's
        // two-step (file for restarts, op for this session).
        await writeModelFile(msg.bytes);
        await replayModelIntoEngine();
        postMessage({ t: "modelWritten" });
        break;
      }
      case "modelStatus": {
        const present = await modelFileExists();
        postMessage({ t: "modelStatus", present: present });
        break;
      }
      case "send": {
        const status = self.hy_send_json(msg.json);
        // Reply with the real status so the bridge's send() promise can
        // resolve it — parity with FfiHyfaeEngine.send, whose Dart side
        // gets hy_send_json's actual return. The {t:"error"} console
        // path stays for loudness; the caller-facing value travels here.
        postMessage({ t: "sent", id: msg.id, status: status });
        if (status !== 0) {
          postMessage({ t: "error", message: "hy_send_json failed: " + status });
        }
        break;
      }
      case "readBlob": {
        // The byte door into the Go runtime's blob store (ADR 0038):
        // a resolved media path names a key in the blobfile js twin's
        // memory, and hy_read_blob answers its bytes — or null for a
        // miss. Always replying is load-bearing, even when the export
        // is missing (a stale hyfae.wasm predates it) or threw: the
        // bridge correlates on this id, and the outer {t:"error"} is
        // uncorrelated — a swallowed reply would hang that render's
        // promise forever.
        let bytes = null;
        try {
          if (typeof self.hy_read_blob === "function") {
            bytes = self.hy_read_blob(msg.path);
          }
        } catch (err) {
          console.warn("[hyfae] hy_read_blob failed:", err);
          bytes = null;
        }
        postMessage({
          t: "blobBytes",
          id: msg.id,
          bytes: bytes === undefined ? null : bytes,
        });
        break;
      }
      case "nip07res": {
        // The main thread answered a window.nostr round trip; settle
        // the parked goroutine's Promise inside the wasm module.
        self.hyfaeNip07Bridge.settleRequest(msg.id, msg.ok, msg.value);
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
