//go:build js

// The NIP-07 extension identity's Signer (ADR 0027): every signature
// and encryption is a round trip from this wasm module, through the
// Worker's postMessage, to window.nostr on the main thread, and back.
//
// The bridge protocol the worker and main thread speak (see
// web/hyfae_worker.js and web/hyfae_bridge.js):
//
//	main -> worker: {t:"nip07res", id, ok, value}
//
// and the one rule this side owns (live-app-fixes ticket 09): a
// Promise resolver keeps ONLY its first argument, so the [ok, value]
// pair crosses as one array built here in settleRequest — the worker
// hands three values to the bridge, never the Promise directly.
//
// This file owns the Go half: a global JS object (hyfaeNip07Bridge)
// with two functions the external world calls — request(op, params),
// returning a Promise, and settleRequest(id, ok, value), which
// resolves it with the pair. The blocking conversion (Promise -> Go
// return) is the standard syscall/js pattern: a goroutine parks on a
// channel while the JS event loop — free, because engine requests run
// on their own goroutines — drives the round trip to the main thread.
package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"

	"syscall/js"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// extensionSigner implements identity.Signer over window.nostr. The
// pubkey is cached at construction (the bridge resolved
// window.nostr.getPublicKey() before init, because InitEngine is
// synchronous and the extension API is not); every other operation
// crosses realms.
type extensionSigner struct {
	pubkey string
}

var _ identity.Signer = (*extensionSigner)(nil)

func newExtensionSigner(pubkey string) (*extensionSigner, error) {
	if pubkey == "" {
		return nil, fmt.Errorf("extension identity: no pubkey in config (the bridge must resolve window.nostr.getPublicKey() before init)")
	}
	return &extensionSigner{pubkey: pubkey}, nil
}

func (s *extensionSigner) Pubkey() string { return s.pubkey }

// nip07Request calls the worker-installed JS bridge function and blocks
// until the reply lands. fn is the global's "request" method; params is
// JSON-marshaled op-specific state.
func nip07Request(op string, params map[string]string) (string, error) {
	bridge := js.Global().Get("hyfaeNip07Bridge")
	if bridge.IsUndefined() {
		return "", fmt.Errorf("extension identity: hyfaeNip07Bridge is not installed (worker bootstrap missing?)")
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return "", fmt.Errorf("extension identity: marshal params: %w", err)
	}
	promise := bridge.Call("request", js.ValueOf(op), js.ValueOf(string(raw)))

	resultCh := make(chan js.Value, 1)
	var settled bool
	var onResolve, onReject js.Func
	settleOnce := func(v js.Value) {
		// One ask, one answer: the worker resolves each id exactly
		// once, but a stray double-settle must not write a closed
		// channel or leak a second reader onto the parked goroutine.
		if settled {
			return
		}
		settled = true
		onResolve.Release()
		onReject.Release()
		resultCh <- v
	}
	onResolve = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			settleOnce(errorPair("empty settle reply"))
			return nil
		}
		// resolve(pair): the Promise's first argument IS the
		// settlement (the pair rule in the package header).
		settleOnce(args[0])
		return nil
	})
	onReject = js.FuncOf(func(_ js.Value, args []js.Value) any {
		// The bridge itself never rejects, so this fires only when a
		// promise rejection reached us from elsewhere — still the
		// ask's answer, failed loudly with what the rejection said.
		msg := ""
		if len(args) > 0 {
			msg = args[0].String()
		}
		settleOnce(errorPair("rejected: " + msg))
		return nil
	})
	promise.Call("then", onResolve, onReject)

	result := <-resultCh
	if !result.Index(0).Bool() {
		return "", fmt.Errorf("extension identity: %s: %s", op, result.Index(1).String())
	}
	return result.Index(1).String(), nil
}

// errorPair builds the [ok, value] settlement a failed ask reports
// through, so every unhappy path answers the parked caller instead of
// silently hanging it.
func errorPair(msg string) js.Value {
	return js.Global().Get("Array").New(js.ValueOf(false), js.ValueOf(msg))
}

func (s *extensionSigner) Sign(evt *nostr.Event) error {
	// The extension needs the event as a plain object; the signed
	// event comes back and overwrites ours in place.
	raw, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("extension identity: marshal event: %w", err)
	}
	signed, err := nip07Request("signEvent", map[string]string{"event": string(raw)})
	if err != nil {
		return err
	}
	var fresh nostr.Event
	if err := json.Unmarshal([]byte(signed), &fresh); err != nil {
		// Name what actually crossed: "invalid character '<'" alone
		// left the 2026-11-01 report un-diagnosable (live-app-fixes
		// ticket 09). A bounded prefix is an operator diagnostic, not
		// a secret — a signed event carries no secret material.
		return fmt.Errorf("extension identity: unmarshal signed event: %w: %q", err, payloadPreview(signed))
	}
	*evt = fresh
	return nil
}

// payloadPreview bounds a received payload for an error string —
// enough characters to name what crossed, never the whole wire blob.
func payloadPreview(s string) string {
	const max = 120
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}

func (s *extensionSigner) Encrypt(otherPub, plaintext string) (string, error) {
	return nip07Request("nip44Encrypt", map[string]string{"peer": otherPub, "text": plaintext})
}

func (s *extensionSigner) Decrypt(otherPub, ciphertext string) (string, error) {
	return nip07Request("nip44Decrypt", map[string]string{"peer": otherPub, "text": ciphertext})
}

// installNip07Bridge installs the global the worker talks to: request()
// returns a Promise the bridge resolves after the window.nostr round
// trip, and settleRequest() is where the reply lands. The shape is kept
// minimal: one pending map holding each request's Promise resolver,
// which settleRequest invokes once per request id.
//
// The mutex/atomic dance is deliberately simple: extension-identity
// sessions have at most one engine, but signing can be concurrent
// (modules signing in parallel goroutines), so requests carry ids and
// each reply resolves exactly its own promise.
func installNip07Bridge() {
	resolversMu := sync.Mutex{}
	resolvers := map[int64]js.Value{}

	var nextID atomic.Int64

	bridge := js.Global().Get("Object").New()
	bridge.Set("request", js.FuncOf(func(_ js.Value, args []js.Value) any {
		op := args[0].String()
		params := args[1].String()
		id := nextID.Add(1)

		handler := js.FuncOf(func(_ js.Value, hArgs []js.Value) any {
			// The Promise's executor captures resolve: the worker's
			// settleRequest(id, ok, value) funnels through it.
			resolveFn := hArgs[0]
			resolversMu.Lock()
			resolvers[id] = resolveFn
			resolversMu.Unlock()
			return nil
		})
		// A Promise whose resolve function is captured into the map; the
		// worker's settleRequest(id, ok, value) call invokes it.
		promise := js.Global().Get("Promise").New(handler)
		handler.Release()

		// The message the worker picks up: it owns postMessage.
		js.Global().Call("hyfaeNip07Out", js.ValueOf(id), js.ValueOf(op), js.ValueOf(params))
		return promise
	}))
	bridge.Set("settleRequest", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			return nil
		}
		// The pair rule from the package header: the Promise resolver
		// keeps only its first argument, so ok and value cross as ONE
		// array. Before ticket 09 this invoked resolve(ok, value),
		// quietly dropping the extension's answer and handing every
		// signEvent the string "true" — a malformed settle must fail
		// the ask loudly, never hang the parked goroutine.
		if len(args) < 3 {
			id := int64(args[0].Float())
			resolversMu.Lock()
			resolveFn, ok := resolvers[id]
			delete(resolvers, id)
			resolversMu.Unlock()
			if ok {
				resolveFn.Invoke(errorPair(fmt.Sprintf("settle reply carried %d arg(s), want id, ok, value", len(args))))
			}
			return nil
		}
		id := int64(args[0].Float())
		resolversMu.Lock()
		resolveFn, ok := resolvers[id]
		delete(resolvers, id)
		resolversMu.Unlock()
		if ok {
			pair := js.Global().Get("Array").New(args[1], args[2])
			resolveFn.Invoke(pair)
		}
		return nil
	}))
	js.Global().Set("hyfaeNip07Bridge", bridge)
	// hyfaeNip07Out is installed by the worker bootstrap (JS), not by
	// Go — asserted here so a missing install fails loudly at first
	// request, not silently at boot.
}

func init() {
	installNip07Bridge()
}
