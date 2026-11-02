package demoseed

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// Options carries the only inputs a seed run needs. The caller owns
// both directories: SlotDir must already exist (it is the account slot
// the FFI layer names <dataDir>/<pubkey8>); WorkDir is a scratch dir
// for the scripted personas, deleted by the caller — only the demo
// persona's store survives a seed.
type Options struct {
	SlotDir string
	WorkDir string
}

// Result reports the seeded account and a flat counter table — the
// contract the FFI response and the seed tests read, and deliberately
// numbers rather than blobs: a counter is what "the feature is
// populated" means, and it is what stays comparable across seeds.
type Result struct {
	// Pubkey is the demo account's full npub-hex, derived from the cast
	// mnemonic — identical on every device.
	Pubkey string
	// Counters, e.g. "peerShareSenders", "notifications", "feedRows" —
	// extended by ticket 02's counter table, never by speculation.
	Counters map[string]int
}

// castEntry orders the seeded personas: the demo account first (its
// dir is SlotDir), then the scripted personas (their dirs live under
// WorkDir/stores/<name>).
type castEntry struct {
	name     string
	mnemonic string // pinned — deterministic pubkeys across devices
}

// Seed boots the cast, replays scenario batches, drains the async
// legs, and shuts everything down, leaving SlotDir/hyfae_v3.db as the
// seeded demo account's store. Synchronous FakeNetwork delivery makes
// every non-share ingest complete when its act's Handle returns; the
// debounced kind-8803 trust-share broadcast is the one async leg and
// is drained by polling the demo store's peer matrix — a counter, per
// doctrine, never a sleep.
//
// Clock: the rating module clock is stepped by whole days between
// batches so trust evidence carries real age variety (wot decay floors
// to days), then restored. trust shares fire TrustShareDebounce after
// a rating burst, so the var is shrunk BEFORE any engine boots and
// likewise restored — hy_demo_seed runs inside the app process and the
// next hy_init must find both vars at production values.
func Seed(ctx context.Context, opts Options) (Result, error) {
	if opts.SlotDir == "" || opts.WorkDir == "" {
		return Result{}, fmt.Errorf("demoseed: SlotDir and WorkDir are required")
	}

	origNow := rating.Now
	origDebounce := rating.TrustShareDebounce
	defer func() {
		rating.Now = origNow
		rating.TrustShareDebounce = origDebounce
	}()
	rating.TrustShareDebounce = 20 * time.Millisecond
	anchor := time.Now()
	// The earliest batch day must be the clock BEFORE the first engine
	// constructs: Provision wires SetNow from the var at boot
	// (rating.go:198/:214).
	batches := scenario()
	setClockDay(anchor, batches[0].DayOffset)

	net := &enginetest.FakeNetwork{}
	// The boot barrier (fakenetwork.go ArmBootBuffer): engines boot
	// sequentially, an early engine's boot publish must still reach the
	// later ones — buffer until the last registers, then release.
	net.ArmBootBuffer()
	defer net.ReleaseBoot() // no-op after the explicit release; harmless if booting failed early

	cast := map[string]*persona{}
	var order []*persona
	for _, e := range castEntries() {
		dir := filepath.Join(opts.WorkDir, "stores", e.name)
		if e.name == demoName {
			dir = opts.SlotDir
		}
		p, err := bootPersona(e.name, e.mnemonic, dir, net)
		if err != nil {
			for _, q := range order {
				q.close(ctx)
			}
			return Result{}, err
		}
		cast[e.name] = p
		order = append(order, p)
		net.Register(p.eng)
	}
	defer func() {
		// Reverse-order shutdown, engine before store per Persona.close.
		for i := len(order) - 1; i >= 0; i-- {
			order[i].close(ctx)
		}
	}()
	net.ReleaseBoot()

	reg := &registry{posts: map[string][]string{}}
	for _, b := range batches {
		setClockDay(anchor, b.DayOffset)
		if err := runBatch(ctx, cast, reg, b); err != nil {
			return Result{}, err
		}
	}
	// Reads during the drain and every read the app later performs
	// compute against real now — the same "decay to read-now" rule the
	// live engine applies (rating.go:496 area).
	setClockDay(anchor, 0)

	demo := cast[demoName]
	if err := drainTrustShares(ctx, demo, expectShareSenders(cast)); err != nil {
		return Result{}, err
	}

	counters, err := collectCounters(ctx, cast, demo)
	if err != nil {
		return Result{}, err
	}
	return Result{Pubkey: demo.pubkey(), Counters: counters}, nil
}

// drainTrustShares waits until the demo store's peer matrix holds rows
// from every persona the scenario expects to have shared, bounded by a
// hard deadline: the broadcast fires on a (now short) timer after each
// rating burst, so the wait is genuine but must never hang a seed.
func drainTrustShares(ctx context.Context, demo *persona, senders []string) error {
	want := map[string]bool{}
	for _, s := range senders {
		want[s] = true
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		matrix, err := demo.store.WoT().LoadPeerMatrix(ctx)
		if err != nil {
			return fmt.Errorf("demoseed: drain: read peer matrix: %w", err)
		}
		got := map[string]bool{}
		for _, bySender := range matrix {
			for sender := range bySender {
				got[sender] = true
			}
		}
		missing := []string{}
		for s := range want {
			if !got[s] {
				missing = append(missing, s)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("demoseed: trust shares never arrived from: %s", strings.Join(missing, ", "))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// collectCounters reads the seeded demo store (through its own
// repository handles — the same source the app's reads will hit after
// boot) and turns "populated" into numbers.
func collectCounters(ctx context.Context, cast map[string]*persona, demo *persona) (map[string]int, error) {
	matrix, err := demo.store.WoT().LoadPeerMatrix(ctx)
	if err != nil {
		return nil, fmt.Errorf("demoseed: counters: read peer matrix: %w", err)
	}
	senders := map[string]bool{}
	for _, bySender := range matrix {
		for sender := range bySender {
			senders[sender] = true
		}
	}

	nots, err := demo.store.Notifications().List(ctx, demo.pubkey(), false, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("demoseed: counters: list notifications: %w", err)
	}

	return map[string]int{
		"peerShareSenders": len(senders),
		"notifications":    len(nots),
	}, nil
}

// workdirEmpty is used by tests to assert Seed leaves no state outside
// the two directories it was handed.
func workdirStores(workDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(workDir, "stores"))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}
