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
//                   {t:"send", json, id} | {t:"cancel", requestId} |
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

// stageShippedSeed writes the demoseed-ship artifact into OPFS: the
// scenario replayed once on the build machine, shipped as
// hyfae_demo_seed.db.gz + demo_seed_media/<cid>.gz beside the wasm.
// One fetch per file, gunzip through the stream API, one OPFS write
// per file. The seed-version stamp rides the prepared packet's check
// in hy_demo_seed_prepare (the version constant is in both the wasm
// and the artifact), so a stale artifact is refused there and the
// caller falls back to the in-wasm seeder.
//
// Answers true when the database (and every media blob) staged; false
// when the artifact is simply absent (404 — a dev server without the
// packed files), which is the caller's signal to seed in-wasm. A THROW
// is a real failure (network refused mid-copy, OPFS write failed) and
// propagates: half a staged store must not read as "not shipped".
async function stageShippedSeed(pubkey8, base) {
  const root = await navigator.storage.getDirectory();
  // The seed-version stamp ships beside the artifact AND is compiled
  // into the wasm (demoseed.SeedVersion — both sides cut from one
  // build). A mismatch means the served artifact is stale (a service
  // worker's cached .gz while the wasm updated, most plausibly): stage
  // nothing, answer false, and the caller seeds in-wasm — a slow boot
  // with correct content beats a fast one with the wrong world.
  try {
    const versionResp = await fetch(resolveUrl("hyfae_demo_seed.version", base));
    if (!versionResp.ok) return false;
    const shippedVersion = (await versionResp.text()).trim();
    const preparedVersion = self.hy_demo_seed_version
      ? String(self.hy_demo_seed_version())
      : null;
    if (preparedVersion === null || shippedVersion !== preparedVersion) {
      console.warn(
        "[hyfae] demo seed artifact version mismatch: shipped",
        shippedVersion, "wasm wants", preparedVersion,
      );
      return false;
    }
  } catch (err) {
    console.warn("[hyfae] demo seed version check failed, seeding in-wasm:", err);
    return false;
  }
  // The mirror snapshot file: the js tier's boot restores the live
  // database FROM <dbName>-mirror (mirror_js.go's restore), so the
  // staged bytes land there — writing the bare <dbName> instead would
  // be read by nothing and the first boot would open empty. The bare
  // name's handles are pre-registered by openOpfsHandles below in the
  // ordinary boot flow; the staged snapshot is what the VFS's
  // Restore-from side reads. Writing the SNAPSHOT (not the live db)
  // also keeps the shape the mirror's own checkpoints produce, so the
  // first boot after staging behaves exactly like the boot after a
  // checkpoint: restore, schema-verify, run.
  const dbNameSuffix = "-mirror";
  const snapName = dbNameFor(pubkey8) + dbNameSuffix;
  const dbResp = await fetch(resolveUrl("hyfae_demo_seed.db.gz", base));
  if (dbResp.status === 404) return false;
  if (!dbResp.ok) {
    throw new Error("demo seed artifact fetch: HTTP " + dbResp.status);
  }
  const fh = await root.getFileHandle(snapName, { create: true });
  const writable = await fh.createWritable();
  try {
    await dbResp.body
      .pipeThrough(new DecompressionStream("gzip"))
      .pipeTo(writable);
  } catch (err) {
    try { await writable.abort(); } catch (_) { /* already closed */ }
    throw err;
  }
  // The media fixtures ride the shared restage below — same fetches,
  // same keys; the seed path just happens right after the db write.
  await restageDemoMedia(pubkey8, base);
  return true;
}

// restageDemoMedia fetches the shipped media fixtures into the blobfile
// twin's in-RAM store, keyed the way the shipped database's media rows
// name them (/opfs/<p8>/media/<cid> — the key hy_read_blob and the
// render path answer).
//
// Called from BOTH paths: the one-shot seed worker (the db it writes
// rows into needs its bytes) and EVERY boot of the demo account — the
// twin's store lives exactly as long as the runtime, so a reload's
// boot must re-stage before the feed's attachments can render (the
// "pinned blob bytes not in tab memory" warnings the 14:31 live run
// showed for every demo image). The manifest lists the cids; each is
// a few hundred bytes, fetched and gunzipped whole. An absent manifest
// (a dev server without the packed media) answers silently — no bytes
// staged, the media plane's own no-source warnings stay honest.
async function restageDemoMedia(pubkey8, base) {
  const manifestResp = await fetch(
    resolveUrl("demo_seed_media/manifest.json", base),
  );
  if (!manifestResp.ok) return;
  const cids = await manifestResp.json();
  const mediaDir = "/opfs/" + pubkey8 + "/media/";
  for (const cid of cids) {
    const mediaResp = await fetch(
      resolveUrl("demo_seed_media/" + cid + ".gz", base),
    );
    if (!mediaResp.ok) {
      throw new Error("demo media fetch " + cid + ": HTTP " + mediaResp.status);
    }
    const stream = mediaResp.body.pipeThrough(new DecompressionStream("gzip"));
    const buffer = await new Response(stream).arrayBuffer();
    if (!self.hy_stage_blob(mediaDir + cid, new Uint8Array(buffer))) {
      throw new Error("demo media staging failed for " + cid);
    }
  }
}

async function openOpfsHandles(dbName) {
  const root = await navigator.storage.getDirectory();
  const handles = {};
  // The VFS resolves file names inside OPFS root, so the handles are
  // keyed by bare name (no subdirectory) — matching what SQLite asks
  // the VFS to open for DSN "file:<dbName>?vfs=opfs". The -mirror
  // sibling is the snapshot file the store's mirror plane copies the
  // in-memory live database into (mirror_js.go); Backup opens it
  // through the same VFS, so its handle must be pre-registered too —
  // and so must its own -journal: the backup destination is a real
  // file, its pager opens "<name>-journal" (delete-mode journal) on
  // the first write, and an unregistered name is a CANTOPEN that
  // fails every checkpoint (live 2026-12-09: pagehide checkpoints
  // died with "unable to open database file").
  //
  // Each acquisition retries: a sibling worker's sync access handles
  // outlive its terminate() for a beat (measured live 2026-12-11 —
  // the demo seed's one-shot worker answered, was terminated, and
  // the boot worker's createSyncAccessHandle still lost the race),
  // and a failed acquisition left the engine serving an empty
  // in-memory database ("no such table: notes" once a second,
  // forever). The handles free within ~100ms of the holder's death;
  // a bounded backoff rides that out instead of losing the boot.
  for (const suffix of [
    "", "-journal", "-wal",
    "-mirror", "-mirror-journal",
  ]) {
    const name = dbName + suffix;
    const fh = await root.getFileHandle(name, { create: true });
    let handle = null;
    for (let attempt = 0; attempt < 20; attempt++) {
      try {
        handle = await fh.createSyncAccessHandle();
        break;
      } catch (err) {
        if (attempt === 19) throw err;
        await new Promise((r) => setTimeout(r, 50));
      }
    }
    handles[name] = handle;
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

// ===== RTC proxy (media-webrtc ticket 10) =====
//
// A dedicated Worker's global scope has no RTCPeerConnection — the
// spec exposes the interface to Window only — so pion's wasm bridge
// died at NewPeerConnection and every browser fetch ended ~1 s after
// its choose with end{failed}; no offer ever left the worker (live
// 2026-11-22: one image request, zero bytes, hundreds of signals).
//
// This proxy shims exactly the surface pion's js bridge touches
// (peerconnection_js.go, datachannel_js.go): asynchronous calls
// forward to the main thread over the worker port and come back as
// settled promises; the synchronous state properties the bridge reads
// between calls (`Get("iceConnectionState")` at event time,
// `Get("readyState")`) are mirrored locally and updated before the
// handler fires. `self.window = self` in bootWasm makes the bridge's
// `window.RTCPeerConnection` lookup reach this shim.
//
// IDs: the worker mints pc/dc ids ("pc<n>" / "dc<n>") so a
// constructor or createDataChannel needs no round trip before use;
// the main thread mints "rdc<n>" for channels that arrive through
// ondatachannel. All of them live in one map on the main side.
let rtcSeq = 1;
let rtcIds = 1;
const rtcPending = new Map();
const rtcPCs = new Map();
const rtcDCs = new Map();

// Every shim → main message rides the worker's own port, which the
// bridge's dispatcher routes by the `t: "rtc"` tag.
function rtcSend(msg) {
postMessage(msg);
}

function RTCProxyPC(config) {
this.__id = "pc" + rtcIds++;
rtcPCs.set(this.__id, this);
this.iceConnectionState = "new";
this.connectionState = "new";
this.iceGatheringState = "new";
this.signalingState = "stable";
this.localDescription = undefined;
this.remoteDescription = undefined;
this.onicecandidate = undefined;
this.oniceconnectionstatechange = undefined;
this.onconnectionstatechange = undefined;
this.ondatachannel = undefined;
rtcSend({ t: "rtc", op: "new", id: this.__id, cfg: config || null });
}
RTCProxyPC.prototype.createDataChannel = function (label, init) {
const id = "dc" + rtcIds++;
const dc = new RTCProxyDC(id, { label: label, readyState: "connecting" }, init);
rtcDCs.set(id, dc);
rtcSend({ t: "rtc", op: "dccreate", pc: this.__id, id: id, label: label, init: init || null });
return dc;
};
RTCProxyPC.prototype.createOffer = function (options) {
return rtcCall(this.__id, "createOffer", [options || null]);
};
RTCProxyPC.prototype.createAnswer = function (options) {
return rtcCall(this.__id, "createAnswer", [options || null]);
};
RTCProxyPC.prototype.setLocalDescription = function (desc) {
return rtcCall(this.__id, "setLocalDescription", [desc || null]);
};
RTCProxyPC.prototype.setRemoteDescription = function (desc) {
return rtcCall(this.__id, "setRemoteDescription", [desc || null]);
};
RTCProxyPC.prototype.addIceCandidate = function (candidate) {
return rtcCall(this.__id, "addIceCandidate", [candidate || null]);
};
RTCProxyPC.prototype.getConfiguration = function () {
return rtcCall(this.__id, "getConfiguration", []);
};
RTCProxyPC.prototype.close = function () {
rtcSend({ t: "rtc", op: "call", pc: this.__id, name: "close", args: [], seq: 0 });
};

// One-shot main-thread call with a real reply: seq 0 marks
// fire-and-forget (close, dc send/close) — no pending entry, no reply.
function rtcCall(pc, name, args) {
const seq = rtcSeq++;
return new Promise((resolve, reject) => {
rtcPending.set(seq, { resolve: resolve, reject: reject });
rtcSend({ t: "rtc", op: "call", pc: pc, name: name, args: args || [], seq: seq });
});
}

function RTCProxyDC(id, props, init) {
this.__id = id;
this.label = "";
this.id = null;
this.readyState = "connecting";
this.ordered = true;
this.maxPacketLifeTime = null;
this.maxRetransmitTime = null;
this.maxRetransmits = null;
this.protocol = "";
this.negotiated = false;
this.bufferedAmount = 0;
this.bufferedAmountLowThreshold = 0;
if (init) {
// The mirror takes what the caller's init named synchronously; the
// main thread's real channel is built from the same init.
for (const key of ["ordered", "maxPacketLifeTime", "maxRetransmits", "protocol", "negotiated", "id"]) {
if (init[key] !== undefined) this[key] = init[key];
}
}
if (props) Object.assign(this, props);
this.onopen = undefined;
this.onclose = undefined;
this.onclosing = undefined;
this.onerror = undefined;
this.onmessage = undefined;
}
RTCProxyDC.prototype.send = function (data) {
rtcSend({ t: "rtc", op: "dcsend", dc: this.__id, data: data });
};
RTCProxyDC.prototype.close = function () {
rtcSend({ t: "rtc", op: "dcclose", dc: this.__id });
};

// Main-thread → worker: call replies settle promises; events update
// the local mirror FIRST (the bridge reads the property synchronously
// inside the handler) and then dispatch to the pion-installed handler.
function rtcFromMain(msg) {
if (msg.op === "reply") {
const p = rtcPending.get(msg.seq);
rtcPending.delete(msg.seq);
// The description mirrors update in the SAME message as the reply:
// the Go goroutine resumes on resolve and may read LocalDescription()
// immediately — a separate desc event would race it and pion's
// valueToSessionDescription would see undefined.
const pc = msg.pc ? rtcPCs.get(msg.pc) : null;
if (pc) {
if (msg.val && msg.val.local) pc.localDescription = msg.val.local;
if (msg.val && msg.val.remote) pc.remoteDescription = msg.val.remote;
}
if (!p) return;
if (msg.ok) p.resolve(msg.val);
else p.reject(new Error(msg.err || "rtc proxy call failed"));
return;
}
const pc = rtcPCs.get(msg.pc);
if (!pc) return;
switch (msg.ev) {
case "icecandidate":
if (msg.gathering) pc.iceGatheringState = msg.gathering;
// the mirror must track the browser's local description as
// candidates gather — LocalDescription() reads it to build the
// SDP the batcher embeds candidates into
if (msg.local) pc.localDescription = msg.local;
if (pc.onicecandidate) pc.onicecandidate({ candidate: msg.cand });
break;
case "gathering":
pc.iceGatheringState = msg.gathering;
break;
case "state":
pc.iceConnectionState = msg.ice;
pc.connectionState = msg.conn;
if (msg.evIce && pc.oniceconnectionstatechange) pc.oniceconnectionstatechange({});
if (msg.evConn && pc.onconnectionstatechange) pc.onconnectionstatechange({});
break;
case "datachannel": {
const dc = new RTCProxyDC(msg.dc.id, msg.dc);
rtcDCs.set(msg.dc.id, dc);
if (pc.ondatachannel) pc.ondatachannel({ channel: dc });
break;
}
}
const dc = rtcDCs.get(msg.dc);
if (!dc) return;
switch (msg.ev) {
case "open":
dc.readyState = "open";
if (dc.onopen) dc.onopen({});
break;
      case "message":
        // Binary frames cross as ArrayBuffer and wrap into Uint8Array
        // (pion's valueToDataChannelMessage keys on the constructor
        // name); string frames pass through untouched.
        if (typeof msg.data === "string") {
          if (dc.onmessage) dc.onmessage({ data: msg.data });
        } else if (dc.onmessage) {
          dc.onmessage({ data: new Uint8Array(msg.data) });
        }
        break;
case "closing":
if (dc.onclosing) dc.onclosing({});
break;
case "close":
dc.readyState = "closed";
if (dc.onclose) dc.onclose({});
break;
case "error":
if (dc.onerror) dc.onerror({ error: { message: msg.err } });
break;
case "buffered":
dc.bufferedAmount = msg.amount;
break;
}
}

// The shim must exist before the engine wasm boots: pion resolves
// window.RTCPeerConnection at NewPeerConnection time, but installing
// at script load costs nothing and keeps boot order irrelevant.
self.RTCPeerConnection = function (config) {
return new RTCProxyPC(config);
};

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
// pion's wasm bridge (webrtc v4, peerconnection_js.go) reaches the
// page's RTCPeerConnection through `window` — a name that only exists
// on the main thread. This engine runs in a dedicated Worker (OPFS
// sync handles are Worker-only, see header), where `window` is
// undefined — so the lookup returned undefined and every fetcher died
// between choose and offer with end{failed} (live 2026-11-22, ticket
// 10: one image request, zero bytes, hundreds of signals). The alias
// alone is not enough — the spec exposes RTCPeerConnection to Window
// only, so the Worker scope has none even aliased (reproduced in
// Chrome 158) — which is why bootWasm pairs this alias with the
// RTCProxyPC shim installed at script load below: the bridge finds
// `window.RTCPeerConnection` and drives the main-thread pc through
// the worker port. Alias before the wasm boots; only
// peerconnection_js.go reads the name — every other pion js bridge
// uses js.Global() directly, which is already self.
self.window = self;
const go = new Go();
  // The engine filename is stable, so an HTTP or service-worker cache can
  // otherwise keep a previous build after deployment. The tiny stamp file is
  // always revalidated; the stamped WASM URL is unique per engine build.
  let wasmURL = resolveUrl("hyfae.wasm", base);
  try {
    const stampResp = await fetch(resolveUrl("hyfae-build.stamp", base), {
      cache: "no-store",
    });
    if (stampResp.ok) {
      const stamp = (await stampResp.text()).trim();
      if (stamp) wasmURL += `?build=${encodeURIComponent(stamp)}`;
    }
  } catch (_) {
    // Static test/development servers may not ship the stamp; use the plain URL.
  }
  const result = await WebAssembly.instantiateStreaming(
    fetch(wasmURL),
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
          anonymous: !!msg.anonymous,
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
          // Hermetic test boots (wasm-e2e): the HTTP fetch source's
          // public-address gate lifts for a boot that asks — the sim
          // tier's documented posture, never a production one.
          mediaHttpAllowPrivate: !!msg.mediaHttpAllowPrivate || false,
        };
        if (msg.anonymous) {
          config.dbDsn = ":memory:";
          const status = self.hy_init(JSON.stringify(config));
          let initError = null;
          if (status !== 0) {
            try {
              initError = self.hy_last_error_json();
            } catch (err) {
              console.warn("[hyfae] hy_last_error_json unavailable:", err);
            }
          }
          postMessage({ t: "ready", status, newSealedKey: null, error: initError });
          if (status === 0) startEventPump();
          break;
        }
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
          // The demo slot's media, same tier rule: the shipped database's
          // media rows name blobfile keys, and the js twin's store lives
          // exactly as long as this runtime — every boot re-stages the
          // bytes, the same cadence replayModelIntoEngine keeps for the
          // model. The slots list answers mode:"demo" only for the seeded
          // showcase; real accounts never fetch.
          const openedSlot = (msg.slots || []).find(
            (s) => s && s.pubkey === msg.accountPubkey,
          );
          if (openedSlot && openedSlot.mode === "demo") {
            await restageDemoMedia(openedSlot.pubkey8, msg.base);
          }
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
        // The shipped artifact first (demoseed-ship): the scenario
        // replayed once on the build machine, gzipped beside the wasm.
        // Staging is fetch + gunzip + one OPFS write per file — seconds
        // of network instead of seconds of single-threaded replay, and
        // the reply arrives with no counters because nothing ran here.
        // Falls back to the in-wasm seeder when the artifact is absent
        // (a dev server without the packed files, a stale bridge): the
        // old path stays the contract for every tier that cannot fetch.
        let staged = false;
        let runCounters = null;
        try {
          staged = await stageShippedSeed(prepared.pubkey8, msg.base);
        } catch (err) {
          console.warn("[hyfae] demo artifact staging failed, seeding in-wasm:", err);
          staged = false;
        }
        const handles = await openOpfsHandles(dbName);
        // Before hy_demo_seed_run, never after: the VFS blocks its Open
        // on the initReady channel, and while Go parks on it the worker
        // thread waits for this call to return — run-then-init would
        // deadlock the single thread. When the artifact staged, the run
        // call only marks the store (the marker and stamp already rode
        // the staged files), so it stays the single authority on what
        // "seeded" means.
        self._opfs_init(handles);
        if (!staged) {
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
          runCounters = run.counters || null;
        }
        postMessage({
          t: "demoSeeded",
          ok: true,
          pubkey: prepared.pubkey,
          pubkey8: prepared.pubkey8,
          reseeded: !!prepared.reseeded,
          packet: prepared.packet,
          counters: runCounters,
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
        // Reply ALWAYS, even when the engine call throws: the bridge's
        // send() promise correlates on this id and has no timeout — a
        // swallowed reply hangs the caller's await forever, which is the
        // "loading infinitely" report from the WASM build (a thrown op
        // left the reply unposted and every later op queued behind it).
        let status = -1;
        let threw = null;
        try {
          status = self.hy_send_json(msg.json);
        } catch (err) {
          threw = String(err);
        }
        // Reply with the real status so the bridge's send() promise can
        // resolve it — parity with FfiHyfaeEngine.send, whose Dart side
        // gets hy_send_json's actual return. The {t:"error"} console
        // path stays for loudness; the caller-facing value travels here.
        postMessage({ t: "sent", id: msg.id, status: status, threw: threw });
        // A profile.set among the ops just answered fired the picker-cache
        // hook; the pump would catch it in 50ms, but the reply beat is
        // already here.
        flushSlotProfile();
        if (status !== 0 || threw !== null) {
          postMessage({ t: "error", message: "hy_send_json failed: " + (threw !== null ? threw : status) });
        }
        break;
      }
      case "cancel": {
        self.hy_cancel_request(msg.requestId);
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
      case "rtc": {
        rtcFromMain(msg);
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
      // The mirror's pagehide door (the narrow-pipe fix): the main
      // thread forwards pagehide/visibilitychange here; hy_checkpoint
      // flushes the in-memory live database into the OPFS snapshot
      // synchronously in this worker while the page still lives.
      // No-op on a native engine build (hy_checkpoint is a no-op there)
      // and on a stale hyfae.wasm predating the export.
      case "checkpoint": {
        if (typeof self.hy_checkpoint === "function") {
          self.hy_checkpoint();
        }
        break;
      }
    }
  } catch (err) {
    postMessage({ t: "error", message: (err && err.message) || String(err) });
  }
};
