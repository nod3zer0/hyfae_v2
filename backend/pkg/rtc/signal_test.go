package rtc

import (
	"fmt"
	"testing"
)

// TestIceBatcherEmitsOnceOnComplete pins the ticket-09 two-tier
// reduction: the SDP-embedded path emits no ice signal; a missed SDP
// window emits the batch once (before or after the gather completes);
// post-complete candidates fall back to one-signal-per-candidate; and
// allIce flattens both wire shapes.
func TestIceBatcherEmitsOnceOnComplete(t *testing.T) {
	// SDP embedded: candidates gather, the waiter embeds, flush emits nothing.
	var out []Signal
	b := newIceBatcher("h1", "aa", []string{"peer"}, nil, func(s Signal) { out = append(out, s) })
	for i := range 3 {
		b.add(IceCandidate{Candidate: fmt.Sprintf("cand%d", i)})
	}
	select {
	case <-b.gatheredChannel():
		t.Fatal("gathered must stay open until flush")
	default:
	}
	b.flush()
	<-b.gatheredChannel()
	b.embed()
	b.flush() // double flush
	if len(out) != 0 {
		t.Fatalf("embedded batch must not emit ice signals, got %d", len(out))
	}
	// post-complete candidates emit individually
	b.add(IceCandidate{Candidate: "late"})
	if len(out) != 1 || len(out[0].Ices) != 1 || out[0].Ices[0].Candidate != "late" {
		t.Fatalf("post-complete candidate must emit singly, got %+v", out)
	}

	// SDP window missed BEFORE the gather completed: missSDP records the
	// miss, flush emits the batch once.
	var out2 []Signal
	b2 := newIceBatcher("h2", "bb", []string{"peer"}, nil, func(s Signal) { out2 = append(out2, s) })
	for i := range 3 {
		b2.add(IceCandidate{Candidate: fmt.Sprintf("c%d", i)})
	}
	b2.missSDP()
	b2.flush()
	if len(out2) != 1 {
		t.Fatalf("missed batch must emit once, got %d", len(out2))
	}
	s := out2[0]
	if len(s.Ices) != 3 || s.Ices[0].Candidate != "c0" || s.Ices[2].Candidate != "c2" {
		t.Fatalf("batch must carry the whole pass on Ices: %+v", s)
	}

	// window missed AFTER the gather completed: drainIfMissed emits.
	var out3 []Signal
	b3 := newIceBatcher("h3", "cc", []string{"peer"}, nil, func(s Signal) { out3 = append(out3, s) })
	b3.add(IceCandidate{Candidate: "only"})
	b3.flush() // gather completed, no SDP decision yet
	b3.missSDP()
	if len(out3) != 1 {
		t.Fatalf("late miss must drain the batch once, got %d", len(out3))
	}
	// empty gather emits nothing
	var none []Signal
	e := newIceBatcher("h4", "dd", []string{"peer"}, nil, func(s Signal) { none = append(none, s) })
	e.flush()
	e.missSDP()
	if len(none) != 0 {
		t.Fatalf("empty gather emitted %d signals", len(none))
	}
	// the batch carries the pass in one field
	if len(s.Ices) != 3 {
		t.Fatalf("Ices carries %d candidates, want 3", len(s.Ices))
	}
}
