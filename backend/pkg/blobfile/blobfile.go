// Package blobfile is the media plane's file primitive seam (ADR 0038
// Phase C step 0): every file the media module and the rtc fetch sink
// touch goes through this one pair of build-split implementations, so
// the browser tier can answer the same calls with the one storage a
// tab actually has.
//
// The seam exists because Go's js/wasm syscall layer refuses every fs
// operation in a browser (ENOSYS), and the media module was built
// before that mattered: handleGet verifies a fetched temp file by path,
// storeBlob writes the final blob by path, OpenServe reads it back by
// path — and under js those paths name nothing. That is why the walk
// has never resolved anything in a browser, WebRTC tier or not: the
// failure sits below every source, at the first CreateTemp.
//
// The native twin is a thin delegation to os with identical semantics
// (same *PathError errors, same os.ErrNotExist identities, same
// truncate-on-Create and exclusive-CreateTemp behavior), so the whole
// existing native test suite doubles as its specification. The js twin
// keeps bytes in a process-lifetime map keyed by the same path strings
// the native code would have written: store rows, GetResponse.Path and
// the CID filename discipline keep working unchanged, and only what an
// open() actually means differs.
//
// The js twin's honesty is bounded and deliberate: blobs live as long
// as the tab. SQLite rows survive in OPFS (driver_js), so after a
// reload a row names a dead key — and the module's existing
// corrupt-row posture (Open fails → drop row, re-fetch heals it)
// already treats exactly that as a miss, so the schema tells no lies.
// OPFS-backed blob files are the recorded follow-up for persistence.
//
// One test-infrastructure trap: under GOOS=js run on Node (the
// wasmtest runner), os is backed by the host's real filesystem —
// CreateTemp and friends SUCCEED there while they ENOSYS in a browser.
// The js twin must therefore never delegate to os even where Node
// makes that look workable, and no test may assert against a blob path
// through os, or the suite would grade Node's disk instead of the
// browser twin's contract.
package blobfile
