package demoseed

// Determinism: two fresh seeds, run back to back, must agree on every
// counter. The scenario is the contract — pinned mnemonics, a fixed act
// list, day-stepped clocks — so any drift is a bug, not weather. What is
// compared is the counter table, never event IDs or raw row contents:
// the wall clock differs between runs (nostr.Now stamps, notification
// ids hashing payload-plus-time), and those differences are exactly the
// part determinism does not promise.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// seedInto runs one fresh Seed and returns its Result — the determinism
// runner's own boot, no reopen: the question is what Seed produced, not
// what a later boot reads.
func seedInto(t *testing.T) Result {
	t.Helper()
	root := t.TempDir()
	slotDir := filepath.Join(root, "slot")
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Seed(context.Background(), Options{SlotDir: slotDir, WorkDir: filepath.Join(root, "work")})
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	return res
}

func TestSeedCountersRepeatAcrossRuns(t *testing.T) {
	first := seedInto(t)
	second := seedInto(t)

	// The pubkey is the visible half of determinism: every device that
	// taps "Try the demo" derives the same account from the pinned
	// mnemonic, and the FFI layer's slot directory is named for it.
	if first.Pubkey != second.Pubkey {
		t.Fatalf("pubkey drifted across runs: %s != %s — the pinned mnemonic is the determinism contract",
			first.Pubkey, second.Pubkey)
	}
	if !reflect.DeepEqual(first.Counters, second.Counters) {
		t.Fatalf("counter table drifted across runs:\nfirst:  %v\nsecond: %v", first.Counters, second.Counters)
	}
}
