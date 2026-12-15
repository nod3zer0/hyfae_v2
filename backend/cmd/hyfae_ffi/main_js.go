//go:build js

// This file is the browser tier's transport twin of main.go (the cgo
// build's C-ABI exports): the same hy_* operations exposed as JS
// globals via syscall/js, over the same package's InitEngine/
// EnqueueRequest/ShutdownEngine composition root. The wire contract is
// byte-identical — same EngineRequest/EngineEvent JSON envelopes — so
// the frontend's HyfaeEngine seam (FfiHyfaeEngine native,
// WasmHyfaeEngine browser) differs only in how a request reaches
// these functions, never in what crosses them.
//
// Notification events queue here and the host polls
// (hy_poll_event_json); RPC answers post directly to the worker's main-thread
// listener so queue overflow cannot lose them. The notification queue is
// bounded — a stuck or absent consumer must not grow the Worker heap forever.
package main

import (
	"encoding/json"
	"log"
	"sync"

	"syscall/js"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"
)

// eventQueue is the poll-side event buffer. Bounded: the frontend
// polls at a steady cadence, but a crashed consumer must not turn an
// unbounded queue into a leak; dropping with a loud log matches
// EnqueueRequest's own queue-full drop (which hy_send_json additionally
// surfaces as a non-zero status to the caller).
var (
	eventQueueMu       sync.Mutex
	eventQueue         []string
	ingestEventPending bool
)

const eventQueueMax = 1024

func postEventDirect(jsonStr string) {
	msg := js.Global().Get("Object").New()
	msg.Set("t", "event")
	msg.Set("json", jsonStr)
	js.Global().Call("postMessage", msg)
}

func enqueueEventJSON(jsonStr string) {
	var evt EngineEvent
	if json.Unmarshal([]byte(jsonStr), &evt) == nil {
		// RPC answers are not notifications: they must never be dropped by the
		// bounded, lossy push queue. The worker already understands this exact
		// postMessage envelope, so no execution-completion handshake is needed.
		if evt.RequestID != 0 && (evt.Type == "result" || evt.Type == "error" || evt.Type == "ack") {
			postEventDirect(jsonStr)
			return
		}
	}

	eventQueueMu.Lock()
	defer eventQueueMu.Unlock()
	isIngestSignal := evt.Type == "notification" && evt.Module == "post" && evt.Operation == "post.ingested"
	if isIngestSignal && ingestEventPending {
		return
	}
	if len(eventQueue) >= eventQueueMax {
		log.Println("Event queue full, dropping event")
		return
	}
	eventQueue = append(eventQueue, jsonStr)
	if isIngestSignal {
		ingestEventPending = true
	}
	// The wake primitive (perf-hardening ticket 06, deadlock fix from
	// the sweep): notify the worker's JS that events are ready. The
	// wake is DEFERRED to the event loop via setTimeout(0) — a
	// synchronous Invoke() would run the drain callback on THIS
	// goroutine while eventQueueMu is still held, and the drain's
	// hy_poll_event_json re-locks the same non-reentrant mutex,
	// deadlocking the wasm tab on the first event. Deferred, the drain
	// runs on a fresh tick after this function has returned and the
	// mutex is released.
	if cb := js.Global().Get("onEventsReady"); !cb.IsUndefined() && !cb.IsNull() {
		js.Global().Call("setTimeout", cb, 0)
	}
}

// drainEvents returns every queued event and empties the queue, as a
// single JSON array of strings — one poll returns everything that
// accumulated since the last one, instead of one event per poll.
func drainEvents() []string {
	eventQueueMu.Lock()
	defer eventQueueMu.Unlock()
	events := eventQueue
	eventQueue = nil
	ingestEventPending = false
	return events
}

func init() {
	// On js the sink is wired at startup: notifications use polling and RPC
	// answers post directly to the main thread.
	eventSink = func(jsonBytes []byte) {
		enqueueEventJSON(string(jsonBytes))
	}

	global := js.Global()
	global.Set("hy_init", js.FuncOf(func(_ js.Value, args []js.Value) any {
		configStr := ""
		if len(args) > 0 {
			configStr = args[0].String()
		}
		log.Printf("Hyfae engine initializing (build %s) with config: %s", buildStamp, redactedConfigJSON(configStr))
		// Nonzero + hy_last_error_json, the cgo export's contract: the
		// worker's {t:"ready"} message carries both to the bridge, so a
		// failed boot reaches Dart as a message instead of a dead Worker.
		if err := InitEngine(configStr); err != nil {
			return 1
		}
		return 0
	}))
	// hy_prepare_account (multi-account ticket 03) is the account half of an
	// init, callable ahead of it: the OPFS database file's name carries the
	// account's slot key, and the sync access handles the VFS needs must be
	// opened before hy_init — but which key an unlock opens is only knowable
	// by opening the envelope. So the worker prepares first (returns the slot
	// identity as JSON, stashes the answer for the hy_init that follows),
	// opens the per-account handles, and then boots. Failure is reported
	// exactly like hy_init's: nonzero, with hy_last_error_json carrying the
	// reason — a refused account never reaches the store stage at all.
	global.Set("hy_prepare_account", js.FuncOf(func(_ js.Value, args []js.Value) any {
		configStr := ""
		if len(args) > 0 {
			configStr = args[0].String()
		}
		log.Printf("Hyfae account prepare with config: %s", redactedConfigJSON(configStr))
		out, err := prepareAccountJSON(configStr)
		if err != nil {
			return 1
		}
		return out
	}))
	global.Set("hy_last_error_json", js.FuncOf(func(_ js.Value, _ []js.Value) any {
		// A JS string, not a malloc'd pointer: GC owns it, which is why
		// hy_free_string below is a no-op on this build.
		return LastInitErrorJSON()
	}))
	global.Set("hy_send_json", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			return 1
		}
		// Non-zero when not accepted (engine down / buffer full), the
		// same contract the cgo export returns.
		if !EnqueueRequest(args[0].String()) {
			return 1
		}
		return 0
	}))
	global.Set("hy_cancel_request", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 {
			CancelRequest(args[0].Int())
		}
		return nil
	}))
	global.Set("hy_set_event_callback", js.FuncOf(func(_ js.Value, _ []js.Value) any {
		// Kept for ABI symmetry with the cgo build. The browser tier
		// delivers events by polling hy_poll_event_json; a callback set
		// from the main thread cannot run in this Worker anyway
		// (postMessage is the only channel across realms).
		return 0
	}))
	global.Set("hy_poll_event_json", js.FuncOf(func(_ js.Value, _ []js.Value) any {
		events := drainEvents()
		if len(events) == 0 {
			return js.Null()
		}
		arr := js.Global().Get("Array").New(len(events))
		for i, e := range events {
			arr.SetIndex(i, js.ValueOf(e))
		}
		return arr
	}))
	global.Set("hy_free_string", js.FuncOf(func(_ js.Value, _ []js.Value) any {
		// GC owns strings on this build; kept for ABI symmetry.
		return nil
	}))
	// hy_demo_seed_version answers the seed content version this build
	// seeds with (demoseed.SeedVersion) — the shipped artifact's own
	// stamp is compared against it before staging, so a cached stale
	// .gz falls back to the in-wasm seeder instead of booting outdated
	// demo content with a current engine.
	global.Set("hy_demo_seed_version", js.FuncOf(func(_ js.Value, _ []js.Value) any {
		return js.ValueOf(demoseed.SeedVersion)
	}))
	global.Set("hy_shutdown", js.FuncOf(func(_ js.Value, _ []js.Value) any {
		log.Println("Hyfae engine shutting down")
		ShutdownEngine()
		return 0
	}))
	// hy_read_blob is the render path's byte door, and deliberately not
	// an EngineRequest: a media.get answer carries a path (store rows,
	// IPC payloads, logs — it has to stay a string), while a browser
	// "path" names a key in the blobfile twin's memory, and the only
	// way to put those bytes in front of Image.memory is a direct read.
	// A miss (never written, dropped by eviction, dead key after a
	// reload) answers null — the same "not held" the native file plane
	// answers with a failed open, and the Dart side's placeholder arm.
	global.Set("hy_read_blob", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			return js.Null()
		}
		b, err := blobfile.ReadFile(args[0].String())
		if err != nil {
			return js.Null()
		}
		u8 := js.Global().Get("Uint8Array").New(len(b))
		js.CopyBytesToJS(u8, b)
		return u8
	}))
	// hy_stage_blob is the staging door (demoseed-ship's consumer): the
	// shippable demo artifact's media bytes land in the blobfile twin's
	// in-RAM store under the paths the shipped database's rows name, so
	// the seeded posts' attachments resolve the same boot they render.
	// The mirror of hy_read_blob — a path plus bytes in, an ok bool out
	// — and the ONLY writer the JS side gets: blobfile's store is Go
	// state, and a staged byte set must land through the same seam the
	// seeder itself used to be the sole writer of.
	global.Set("hy_stage_blob", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 2 {
			return js.ValueOf(false)
		}
		path := args[0].String()
		length := args[1].Get("length").Int()
		bytes := make([]byte, length)
		js.CopyBytesToGo(bytes, args[1])
		if err := blobfile.WriteFile(path, bytes); err != nil {
			return js.ValueOf(false)
		}
		return js.ValueOf(true)
	}))
}

func main() {
	// Keep the Go runtime alive: wasm_exec.js returns from run() as
	// soon as main returns, after which the exported functions' shared
	// runtime state is gone. The exports are installed in init()
	// above; main blocks forever and the Worker's lifetime is the
	// process lifetime.
	select {}
}

func init() {
	// hy_checkpoint (the mirror's pagehide door): the worker calls it on
	// pagehide/visibilitychange — the beat's emergency flush before the
	// runtime dies. No args, no result; failure logs on the Go side.
	js.Global().Set("hy_checkpoint", js.FuncOf(func(_ js.Value, _ []js.Value) any {
		hyCheckpoint()
		return nil
	}))
}
