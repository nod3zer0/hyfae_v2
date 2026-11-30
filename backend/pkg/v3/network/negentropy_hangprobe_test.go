package network

import (
	"fmt"
	"runtime/debug"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr/nip77/negentropy"
	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip77/negentropy/storage/vector"
)

// TestNegentropyReconcileHangProbe reproduces the measurement's session hang
// at the library boundary: a requester holding a five-item vector against a
// responder holding five hundred, the exact shape the negentropy verification
// run's exchange reached before its requester-side Reconcile stopped
// returning. The watchdog dumps the stacks if the second Reconcile hangs.
func TestNegentropyReconcileHangProbe(t *testing.T) {
	mkVec := func(n int, prefix string) *vector.Vector {
		v := vector.New()
		for i := range n {
			id := prefix
			for len(id) < 64 {
				id += "0123456789abcdef"
			}
			id = id[:64]
			v.Insert(nostr.Timestamp(1700000000+i), id)
				}
		return v
	}

	reqNeg := negentropy.New(mkVec(5, "req"), 4096)
	respNeg := negentropy.New(mkVec(500, "resp"), 4096)

	start := reqNeg.Start()
	respOut, err := respNeg.Reconcile(start)
	if err != nil {
		t.Fatalf("responder reconcile: %v", err)
	}
	t.Logf("responder output hex len: %d", len(respOut))

	done := make(chan string, 1)
	go func() {
		out, err := reqNeg.Reconcile(respOut)
		if err != nil {
			done <- "err: " + err.Error()
			return
		}
		done <- "ok len=" + fmt.Sprint(len(out))
	}()
	select {
	case got := <-done:
		t.Logf("requester reconcile returned: %s", got)
	case <-time.After(5 * time.Second):
		debug.PrintStack()
		t.Fatal("the requester's Reconcile hung for 5s on the responder's frame")
	}
}
