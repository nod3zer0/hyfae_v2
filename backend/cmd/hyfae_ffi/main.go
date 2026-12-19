//go:build !js && !nodedrv

package main

/*
#include <stdlib.h>

typedef void (*EventCallback)(const char* event_json);

static void call_event_callback(EventCallback cb, const char* json) {
	if (cb != NULL) {
		cb(json);
	}
}
*/
import "C"
import (
	"log"
	"os"
	"sync"
	"unsafe"
)

// callbackMu serializes event emission against shutdown's callback
// retirement - the FFI crash class where a late delivery calls into a
// bridge the Dart side already closed.
var callbackMu sync.Mutex

var globalCb C.EventCallback

//export hy_init
func hy_init(config_json *C.char) C.int {
	configStr := C.GoString(config_json)
	// Redacted, the way the wasm export has always done it: since user-testing
	// ticket 05 this config carries the sealing passphrase, and printing it raw
	// would put the thing that unlocks the account into logcat, into a bug
	// report, and into whatever the platform keeps of a process's stdout.
	log.Printf("Hyfae engine initializing (build %s) with config: %s", buildStamp, redactedConfigJSON(configStr))
	if err := InitEngine(configStr); err != nil {
		// Nonzero says a boot failed; hy_last_error_json says why. Getting
		// here at all is the point — InitEngine used to log.Fatalf, which
		// killed the process that merely called into this library, so a bad
		// data directory closed the window instead of showing a screen.
		return 1
	}
	return 0
}

//export hy_last_error_json
func hy_last_error_json() *C.char {
	// C.CString allocates with malloc, which is exactly what hy_free_string
	// releases; every other string this ABI hands out follows that pairing.
	return C.CString(LastInitErrorJSON())
}

//export hy_send_json
func hy_send_json(json *C.char) C.int {
	goStr := C.GoString(json)
	// Non-zero when the request was not accepted (engine shut down or
	// the request buffer is full) — the caller's send() future resolves
	// to this, so a dropped request surfaces as a failed send instead
	// of an unanswered one.
	if !EnqueueRequest(goStr) {
		return 1
	}
	return 0
}

//export hy_cancel_request
func hy_cancel_request(requestId C.int) {
	CancelRequest(int(requestId))
}

//export hy_set_event_callback
func hy_set_event_callback(cb C.EventCallback) C.int {
	globalCb = cb
	eventSink = emitEventCGo
	log.Println("Dart event callback registered")
	return 0
}

//export hy_free_string
func hy_free_string(ptr *C.char) {
	if ptr != nil {
		C.free(unsafe.Pointer(ptr))
	}
}

// hy_slots_json answers "which accounts does this device hold" for a
// locked boot: the account picker reads it before any engine exists,
// which is exactly why it is a free-standing function over a data dir
// rather than an engine op (multi-account ticket 02). The caller frees
// the answer with hy_free_string, like every other string this ABI
// hands out.
//
//export hy_slots_json
func hy_slots_json(dataDir *C.char) *C.char {
	return C.CString(slotsJSON(C.GoString(dataDir)))
}

// hy_demo_seed seeds the one-tap showcase account (demo-account ticket
// 03): same free-standing-over-a-data-dir shape as hy_slots_json for
// the same reason - it runs before any engine exists. The request is
// {"dataDir": "...", "force": false}; the answer carries the seeded
// pubkey, its slot key, whether an existing demo slot was re-seeded,
// and the seed's counter table. The caller frees the answer with
// hy_free_string, like every other string this ABI hands out.
//
//export hy_demo_seed
func hy_demo_seed(request_json *C.char) *C.char {
	return C.CString(demoSeedJSON(C.GoString(request_json)))
}

// hy_delete_account_json deletes one local account's slot storage:
// {"dataDir": "...", "pubkey": "<full 64-hex pubkey>"}, answered
// {"ok": true} or {"ok": false, "error": "..."}. Refuses while that
// account is open, and verifies the slot record's full pubkey before
// removing anything. The caller frees the answer with hy_free_string,
// like every other string this ABI hands out.
//
//export hy_delete_account_json
func hy_delete_account_json(request_json *C.char) *C.char {
	return C.CString(deleteAccountJSON(C.GoString(request_json)))
}

//export hy_shutdown
func hy_shutdown() C.int {
	log.Println("Hyfae engine shutting down")
	// Belt-and-suspenders beside the Dart-side ordering: the callback
	// is retired under the emission lock BEFORE the teardown runs, so
	// no goroutine can fire into a bridge the Dart side is closing.
	callbackMu.Lock()
	globalCb = nil
	callbackMu.Unlock()
	ShutdownEngine()
	return 0
}

func emitEventCGo(jsonBytes []byte) {
	// The emission lock serializes against hy_shutdown's callback
	// retirement: a delivery racing the shutdown either sees the live
	// callback (fires, and the bridge close waits for hy_shutdown to
	// return) or the nil (drops the event) - never a freed bridge.
	callbackMu.Lock()
	cb := globalCb
	callbackMu.Unlock()
	if cb == nil {
		return
	}
	cs := C.CString(string(jsonBytes))
	C.call_event_callback(cb, cs)
	// Do NOT free here! NativeCallable.listener is async.
	// Dart will call hy_free_string when it's done copying.
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--headless" {
		if err := runHyfaed(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	}
}
