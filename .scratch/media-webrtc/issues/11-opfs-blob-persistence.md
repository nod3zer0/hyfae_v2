# 11: Browser blob store is tab memory — post-reload the node re-fetches what it itself uploaded

Type: design gap
Status: open

## The behavior

`blobfile`'s js twin (`pkg/blobfile/blobfile_js.go`) holds every blob
in tab memory — "a blob lives exactly as long as the tab", by design,
because a browser gives Go no filesystem. The media store's rows
persist (OPFS-backed sqlite), so after a reload every row's DataPath
names bytes that no longer exist; `handleGet`'s corrupt-row self-heal
drops the row and the fetch walks the network ladder — the node asks
its peers for blobs it itself uploaded and served an hour ago.

Live 2026-11-22: the wasm client posted images (57b30df191fd,
bf0039e3bbe8), reloaded, then asked the peer for them; the peer asked
back; neither held the bytes and `hasURL=false` left no HTTP rung —
the orphan-blob half of the ticket-10 signaling storm. The ticket-10
cooldown dams the loop; only persistence actually fixes it.

## Why the uploader cannot serve its own upload after a reload

- Native: blobfile writes real files; the store row and the bytes both
  survive restarts. `handlePut` pins, so re-upload is never needed.
- Browser: bytes vanish at tab close. Serving requires holding bytes;
  after a reload the uploader holds none.

## Fix shape

Persist blob bytes in OPFS from the engine Worker (which already owns
OPFS handles for the DB):

- `blobfile`'s js twin gains an OPFS-backed mode for the media store
  subtree (`dataDir/media/*`): write-through to OPFS on Close, read
  from OPFS on Open, temp files stay in-memory.
- The worker's existing OPFS plumbing (`openOpfsHandles` for the DB)
  generalizes to a media directory handle; the store path strings are
  already worker-safe.
- Retention interacts: eviction (`evictOverBudget`) must removeEntry in
  OPFS too; the cache-budget admission check stays byte-based.
- Cost: OPFS sync handles block the worker thread on I/O — chunk-sized
  copies (storeBlob is already a streaming pass) keep each write
  bounded; large blobs write once at fetch time, never re-read into
  memory whole (Open/Read from the sync handle streams).

Alternative considered and rejected: re-request from the network
every reload (today's posture). It works only while some online peer
holds the bytes — and with browser peers themselves losing bytes on
reload, a small swarm forgets content collectively within one reload
cycle of every member. The HTTP/Blossom rung covers only posts that
carry URLs.

## Acceptance

Upload an image in the browser tier, reload the tab, go offline, and
the image still renders (bytes come from the local OPFS store, source
"local"); the uploader answers who-has for its own upload without a
re-fetch.
