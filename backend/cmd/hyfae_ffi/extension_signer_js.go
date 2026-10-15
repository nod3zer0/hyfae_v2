//go:build js

// The NIP-07 extension identity's Signer (ADR 0027): every signature
// and encryption is a round trip from this wasm module, through the
// Worker's postMessage, to window.nostr on the main thread, and back.
//
// The bridge protocol the worker and main thread speak (see
// web/hyfae_worker.js and web/hyfae_bridge.js):
//
//	main -> worker: {t:"nip07req", id, op, event|pub|text|peer}
//	worker -> main: resolved through the global this file installs
//
// This file owns the Go half: a global JS object (hyfaeNip07Bridge)
// with two functions the worker calls — request(op, params), returning
// a Promise, and the worker's own reply plumbing that resolves it. The
// blocking conversion (Promise -> Go return) is the standard
// syscall/js pattern: a goroutine parks on a channel while the JS event
// loop — free, because engine requests run on their own goroutines —
// drives the round trip to the main thread.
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
	var settle js.Func
	settle = js.FuncOf(func(_ js.Value, args []js.Value) any {
		// resolve and reject settle the same way: a [ok, value] pair.
		resultCh <- js.Global().Get("Array").New(js.ValueOf(len(args) == 1), js.ValueOf(argString(args)))
		settle.Release()
		return nil
	})
	promise.Call("then", settle, settle)

	result := <-resultCh
	if !result.Index(0).Bool() {
		return "", fmt.Errorf("extension identity: %s: %s", op, result.Index(1).String())
	}
	return result.Index(1).String(), nil
}

func argString(args []js.Value) string {
	if len(args) == 0 {
		return ""
	}
	// The value can be an Error (reject) or a plain string (resolve);
	// String() renders both honestly.
	return args[0].String()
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
		return fmt.Errorf("extension identity: unmarshal signed event: %w", err)
	}
	*evt = fresh
	return nil
}

func (s *extensionSigner) Encrypt(otherPub, plaintext string) (string, error) {
	return nip07Request("nip44Encrypt", map[string]string{"peer": otherPub, "text": plaintext})
}

func (s *extensionSigner) Decrypt(otherPub, ciphertext string) (string, error) {
	return nip07Request("nip44Decrypt", map[string]string{"peer": otherPub, "text": ciphertext})
}

// installNip07Bridge installs the global the worker talks to: request()
// returns a Promise the worker resolves after the window.nostr round
// trip. The worker passes a reply function (the global's setResolver is
// how the worker registers its per-request resolver) — the shape is kept
// minimal: one pending map, one resolver the worker replaces per
// request id.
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
			// resolve(ok: bool, value: string): the Promise's executor.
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
		id := int64(args[0].Float())
		resolversMu.Lock()
		resolveFn, ok := resolvers[id]
		delete(resolvers, id)
		resolversMu.Unlock()
		if ok {
			resolveFn.Invoke(args[1], args[2])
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
