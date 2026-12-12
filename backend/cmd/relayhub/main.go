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
//
// -seed N (the widen-saves fixture): after binding, self-seed N kind-1
// notes tagged t:bench through the relay's own add pipeline — real
// signed events from a fixed throwaway key, so any node's
// DeliverWireEvent id+sig gates pass and the widen's relay fetch can
// actually return rows. The e2e's hermetic network serves no content
// by construction, which is how a widen-path bug that only bites when
// the fetch RETURNS something shipped green through every flow that
// widened an empty tag. The seed tag is bench and the marker word is
// seedbenchmarker: nothing a user-facing flow collides with.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/keyer"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
)

// seedKey is the throwaway secp256k1 secret the seed events sign with.
// Test fixture, not custody: it seeds only this hub's bench-tagged
// notes and must never hold anything real.
const seedKey = "0000000000000000000000000000000000000000000000000000000000000001"

// seedTag is the tag the seeded notes carry — the widen flow's fixture
// tag. Deliberately outside every real vocabulary a flow or module
// reads.
const seedTag = "bench"

// seedMarker is the content word the flows assert on.
const seedMarker = "seedbenchmarker"

func seedEvents(n int, tag string) ([]*nostr.Event, error) {
	signer, err := keyer.NewPlainKeySigner(seedKey)
	if err != nil {
		return nil, fmt.Errorf("relayhub: seed signer: %w", err)
	}
	ctx := context.Background()
	events := make([]*nostr.Event, 0, n)
	for i := 0; i < n; i++ {
		// Distinct created_at per note keeps the feed's created_at
		// ordering and the slicestore's comparator honest (two events
		// sharing a second sort arbitrarily, which is fine for a hub
		// but noisy for a fixture asserting on order).
		evt := nostr.Event{
			Kind:      1,
			CreatedAt: nostr.Timestamp(time.Now().Unix() - int64(n-i)),
			Content:   fmt.Sprintf("%s post %d of %d", seedMarker, i+1, n),
			Tags:      nostr.Tags{{"t", tag}},
		}
		if err := signer.SignEvent(ctx, &evt); err != nil {
			return nil, fmt.Errorf("relayhub: sign seed %d: %w", i, err)
		}
		events = append(events, &evt)
	}
	return events, nil
}

func main() {
	addr := "127.0.0.1:0"
	seedN := flag.Int("seed", 0, "self-seed N bench-tagged kind-1 notes after binding")
	tag := flag.String("tag", seedTag, "topic tag for seeded notes")
	delay := flag.Duration("delay", 0, "delay each stored query response (e.g. 500ms)")
	flag.Parse()
	if flag.NArg() > 0 {
		addr = flag.Arg(0)
	}
	n, _ := strconv.Atoi(fmt.Sprintf("%d", *seedN))
	lr, err := localrelay.Start(addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "relayhub: start on %s: %v\n", addr, err)
		os.Exit(1)
	}
	// The URL line is the subprocess contract: the harness parses it
	// and everything after is log noise.
	fmt.Printf("HUB_URL %s\n", lr.URL)
	if n > 0 {
		events, err := seedEvents(n, *tag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "relayhub: seed: %v\n", err)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := lr.Seed(ctx, events...); err != nil {
			fmt.Fprintf(os.Stderr, "relayhub: seed store: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("SEEDED %d\n", n)
	}
	lr.SetQueryDelay(*delay)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	if err := lr.Stop(); err != nil {
		fmt.Fprintf(os.Stderr, "relayhub: stop: %v\n", err)
		os.Exit(1)
	}
}
