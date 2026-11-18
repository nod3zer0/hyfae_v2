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
//                    ncryptsecPassword, sealedKey, slots, accountPubkey,
//                    identityMode, pubkey, base} |
//                   {t:"demoSeed", force, slots, base} |
//                   {t:"send", json, id} |
//                   {t:"readBlob", path, id} | {t:"writeModel", bytes} |
//                   {t:"modelStatus"} | {t:"shutdown"}
//   worker -> main: {t:"ready", status, newSealedKey, error} | {t:"sent", id, status} |
//                 {t:"blobBytes", id, bytes} |
//                 {t:"event", json} | {t:"error", message} | {t:"shutdownDone"} |
//                 {t:"modelWritten"} | {t:"modelStatus", present} |
//                 {t:"slotProfile", json} |
//                 {t:"demoSeeded", ok, pubkey, pubkey8, packet, reseeded, error}
"use strict";

// The OPFS database file is per account (multi-account ticket 03): the node
// DB is written BY an identity (trust opinions, read state), so it is named
// after that identity's slot key, mirroring the Go side's default DSN of
// DataDir/<pubkey8>/hyfae_v3.db. Which file a boot opens is settled by
// hy_prepare_account before the handles below are pre-opened, because the
// name is only knowable once the envelope names its key.
function dbNameFor(pubkey8) {
  return "hyfae_v3-" + pubkey8 + ".db";
}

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

async function openOpfsHandles(dbName) {
  const root = await navigator.storage.getDirectory();
  const handles = {};
  // The VFS resolves file names inside OPFS root, so the handles are
  // keyed by bare name (no subdirectory) — matching what SQLite asks
  // the VFS to open for DSN "file:<dbName>?vfs=opfs".
  for (const suffix of ["", "-journal", "-wal"]) {
    const name = dbName + suffix;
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

// bootWasm instantiates the module without touching OPFS: the handles wait
// for hy_prepare_account to name the account's file (see dbNameFor), and the
// account half of a boot reads and writes no database.
async function bootWasm(base) {
  importScripts(resolveUrl("wasm_exec.js", base));
  const go = new Go();
  const result = await WebAssembly.instantiateStreaming(
    fetch(resolveUrl("hyfae.wasm", base)),
    go.importObject,
  );
  // go.run returns as soon as main() blocks (the wasm build's main is
  // `select {}`); the exports stay alive for the Worker's lifetime.
  go.run(result.instance);
  return result.instance;
}

// Event pump (perf-hardening ticket 06): the Go engine calls
// onEventsReady when it queues an event, so the worker drains
// immediately instead of waking on a fixed 50ms timer. The safety-net
// timer covers the boot window before the engine's first event and
// the picker's profile-cache flush, at a 10x longer interval.
let pumpTimer = null;
function drainAndPost() {
  const events = self.hy_poll_event_json();
  if (events) {
    for (const e of events) {
      postMessage({ t: "event", json: e });
    }
  }
  // The picker's profile cache arrives through a global, not an event
  // (the ingest that fired the hook asked for nothing), so the pump -
  // the one recurring beat a booted engine has - is where it is relayed.
  flushSlotProfile();
}
function startEventPump() {
  if (pumpTimer !== null) return;
  // The wake primitive handles the event half; the safety-net timer
  // covers the profile-cache flush and any missed wake, at a 10x
  // longer interval than the old fixed pump.
  self.onEventsReady = () => drainAndPost();
  pumpTimer = setInterval(() => drainAndPost(), 500);
}
// The engine publishes a self-profile refresh for the picker's slot record
// through hyfaeSlotProfile (identity_js.go's cacheSlotProfile) rather than an
// op reply: the write that prompted it may be an ingest nobody asked about.
// Read-and-clear, exactly like hyfaeNewSealedKey: a refresh the bridge has
// been handed is the bridge's to persist, and two refreshes inside one beat
// collapse into the newer, which is what a last-write-wins cache wants.
function flushSlotProfile() {
  if (!self.hyfaeSlotProfile) return;
  const json = self.hyfaeSlotProfile;
  try {
    delete self.hyfaeSlotProfile;
  } catch (err) {
    console.warn("[hyfae] could not clear hyfaeSlotProfile:", err);
  }
  postMessage({ t: "slotProfile", json: json });
}

// NIP-07 plumbing (ADR 0027): the wasm module's extensionSigner calls
// hyfaeNip07Bridge.request(op, params) — a global the Go side installs
// at startup — which parks the calling goroutine on a Promise and hands
// the request here. window.nostr lives on the main thread, not in a
// Worker, so the request crosses realms by postMessage and the reply
// comes back as {t:"nip07res", id, ok, value}, fed verbatim into the
// bridge's settleRequest — the bridge owns the Promise pairing (a
// resolver keeps only its first argument; live-app-fixes ticket 09).
// Ids are Go-side; this side routes only.
self.hyfaeNip07Out = (id, op, params) => {
  postMessage({ t: "nip07req", id: id, op: op, params: params });
};

self.onmessage = async (e) => {
  const msg = e.data;
  try {
    switch (msg.t) {
      case "init": {
        // First message: boot the engine in two stages (multi-account ticket
        // 03). The wasm comes up with no OPFS handles at all; hy_prepare_account
        // runs the account half (unlock, create, or the adopt paths) and names
        // the account the passphrase opened; only then are the handles for THAT
        // account's database pre-opened and hy_init run with the answer staged.
        // This is why the file can be per account at all: the sync handles must
        // exist before the store opens, and the file's name is only knowable
        // once the envelope names its key.
        // msg.base is the document's URL, for resolving wasm_exec.js
        // and hyfae.wasm when this worker runs from a blob URL.
        // msg.identityMode/pubkey (ADR 0027): the bridge resolved
        // window.nostr.getPublicKey() on the main thread before init
        // when the extension identity is selected — the engine config
        // carries both straight through to accountFor.
        await bootWasm(msg.base);
        const config = {
          dataDir: "/opfs",
          password: msg.password || "",
          createAccount: !!msg.createAccount,
          restore: msg.restore || "",
          // A NIP-49 backup the reader brought, and the password that opens it
          // (ADR 0040). Two fields and not one string, because they are two
          // secrets by design: this password was chosen when the backup was made
          // and never changes, while `password` above is this browser's sealing
          // passphrase and is re-seated by every passphrase change. This worker
          // only carries them to the engine and never reads either.
          ncryptsec: msg.ncryptsec || "",
          ncryptsecPassword: msg.ncryptsecPassword || "",
          sealedKey: msg.sealedKey || "",
          // The picker's records and the tap on one of them (ticket 03): the
          // public halves of what IndexedDB holds, keyed by pubkey, and which
          // of them this boot opens ("" = the only one there is, the pre-slots
          // shape the bridge keeps for a single-account browser).
          slots: msg.slots || [],
          accountPubkey: msg.accountPubkey || "",
          // The pre-ticket-05 plaintext key, kept in the config for one
          // purpose: a non-empty value makes the engine refuse with
          // "legacy-plaintext" and name the browser identity store, instead of
          // quietly generating a fresh identity and orphaning the account whose
          // events are already on relays. This worker never reads its contents
          // beyond passing the field along, and nothing here deletes it.
          mnemonic: msg.legacyMnemonic || "",
          identityMode: msg.identityMode || "local",
          pubkey: msg.pubkey || "",
          // Relay-less boot (demo-account ticket 07): the store's off-verdicts
          // for the seed relays come with the boot instead of being
          // rediscovered the slow way, per the engine config field.
          disableBootstrapRelays: !!msg.disableBootstrapRelays || false,
        };
        // Stage one: the account, and nothing else. A refusal here (locked,
        // wrong passphrase, a name no slot answers to) never opened a store,
        // so neither the handles nor the engine exist to be cleaned up — the
        // bridge's failed-boot teardown terminates the whole worker.
        const preparedJson = self.hy_prepare_account(JSON.stringify(config));
        let prepared = null;
        if (typeof preparedJson === "string") {
          try {
            prepared = JSON.parse(preparedJson);
          } catch (err) {
            console.warn("[hyfae] hy_prepare_account answered unparseably:", err);
          }
        }
        if (prepared === null) {
          let prepareError = null;
          try {
            prepareError = self.hy_last_error_json();
          } catch (err) {
            console.warn("[hyfae] hy_last_error_json unavailable:", err);
          }
          postMessage({ t: "ready", status: 1, newSealedKey: null, error: prepareError });
          break;
        }
        const dbName = dbNameFor(prepared.pubkey8);
        const handles = await openOpfsHandles(dbName);
        // Register the OPFS handles with the engine's SQLite VFS. Must run
        // before the first query; hy_init below is the first.
        self._opfs_init(handles);
        config.dbDsn = "file:" + dbName + "?vfs=opfs";
        const status = self.hy_init(JSON.stringify(config));
        // The slot packet the engine sealed during this boot, if it sealed
        // one (create/restore): a JSON string with the record's identity
        // halves and the new envelope (identity_js.go's Persist). Forwarded
        // unparsed — this worker carries it, the bridge owns the store shape.
        // Read-and-clear: a later init in this same worker must not find
        // yesterday's packet waiting under the same name.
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
      case "demoSeed": {
        // The one-tap demo seed (demo-account ticket 06), run in this
        // worker and only ever this way: the bridge spawns a DEDICATED
        // worker for the seed and terminates it when the reply lands.
        // That is what makes the staging below safe to repeat across a
        // page's lifetime — _opfs_init closes its channel exactly once
        // per Go runtime, so a runtime that seeded once can never seed
        // (or boot) again with another set of OPFS handles.
        const seedFail = (error) =>
          postMessage({ t: "demoSeeded", ok: false, error: error });
        await bootWasm(msg.base);
        if (
          typeof self.hy_demo_seed_prepare !== "function" ||
          typeof self.hy_demo_seed_run !== "function"
        ) {
          // A stale hyfae.wasm predates the seam. Answered rather than
          // thrown: the bridge's resolver correlates on demoSeeded, and
          // an uncaught throw here would hang it forever (the readBlob
          // case's always-reply rule).
          postMessage({
            t: "demoSeeded",
            ok: false,
            unavailable: true,
            error: "this hyfae.wasm predates the demo seed seam",
          });
          break;
        }
        const preparedJson = self.hy_demo_seed_prepare(
          JSON.stringify({ force: !!msg.force, slots: msg.slots || [] }),
        );
        let prepared = null;
        try {
          prepared = JSON.parse(preparedJson);
        } catch (err) {
          seedFail("the seed prepare answered unparseably: " + err);
          break;
        }
        if (!prepared.ok) {
          seedFail(prepared.error || "the seed was refused without a reason");
          break;
        }
        if (!prepared.packet) {
          // Idempotent: this browser already holds the seeded demo slot.
          // No packet, no run — a repeated tap on the row is a boot.
          postMessage({
            t: "demoSeeded",
            ok: true,
            pubkey: prepared.pubkey,
            pubkey8: prepared.pubkey8,
            reseeded: false,
          });
          break;
        }
        const dbName = dbNameFor(prepared.pubkey8);
        if (prepared.reseeded) {
          // The reset path: the old database files go BEFORE the fresh
          // handles open. No handle for them exists in this one-shot
          // runtime yet, so removeEntry does not have to close anything.
          const rootForDelete = await navigator.storage.getDirectory();
          for (const suffix of ["", "-journal", "-wal"]) {
            try {
              await rootForDelete.removeEntry(dbName + suffix);
            } catch (_) {
              // A sibling that never existed is exactly the shape "gone"
              // takes here.
            }
          }
        }
        const handles = await openOpfsHandles(dbName);
        // Before hy_demo_seed_run, never after: the VFS blocks its Open
        // on the initReady channel, and while Go parks on it the worker
        // thread waits for this call to return — run-then-init would
        // deadlock the single thread.
        self._opfs_init(handles);
        const runJson = self.hy_demo_seed_run(
          JSON.stringify({ pubkey8: prepared.pubkey8 }),
        );
        let run = null;
        try {
          run = JSON.parse(runJson);
        } catch (err) {
          seedFail("the seed run answered unparseably: " + err);
          break;
        }
        if (!run.ok) {
          seedFail(run.error || "the seed failed without a reason");
          break;
        }
        postMessage({
          t: "demoSeeded",
          ok: true,
          pubkey: run.pubkey,
          pubkey8: run.pubkey8,
          reseeded: !!prepared.reseeded,
          packet: prepared.packet,
          counters: run.counters || null,
        });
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
        // A profile.set among the ops just answered fired the picker-cache
        // hook; the pump would catch it in 50ms, but the reply beat is
        // already here.
        flushSlotProfile();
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
