// Command relayhub stands ONE localrelay hub for the wasm e2e harness
// (wasm-e2e ticket 01): a thin main over pkg/localrelay — the same
// khatru wiring the hyfsim fabric uses — so the Dart driver gets its
// deterministic Nostr network as a subprocess instead of duplicating
// the Go side in Dart.
//
// Contract: bind 127.0.0.1:<port> (arg 1, or :0 for an ephemeral), print
// the hub's ws:// URL as the FIRST line on stdout ("HUB_URL ws://..."),
// then stay alive; SIGINT/SIGTERM shuts the hub down cleanly (Stop's
// 3s server.Shutdown). The harness reads one line, then talks
// websocket to it like any Nostr client — the browser page included
// (mixed-content rules allow ws://127.0.0.1 from an http://localhost
// page; the e2e serves over plain HTTP for exactly this reason).
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
)

func main() {
	addr := "127.0.0.1:0"
	if len(os.Args) > 1 {
		addr = os.Args[1]
	}
	lr, err := localrelay.Start(addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "relayhub: start on %s: %v\n", addr, err)
		os.Exit(1)
	}
	// The URL line is the subprocess contract: the harness parses it
	// and everything after is log noise.
	fmt.Printf("HUB_URL %s\n", lr.URL)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	if err := lr.Stop(); err != nil {
		fmt.Fprintf(os.Stderr, "relayhub: stop: %v\n", err)
		os.Exit(1)
	}
}
