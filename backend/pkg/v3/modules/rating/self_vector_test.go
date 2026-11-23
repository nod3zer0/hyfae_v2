package rating_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// The selfVector op is the write-side read: what the viewer set through
// setTrust comes back as the projected score P + evidence mass (the
// evidence alone cannot recover a mass-parameterized lean, so the
// projection is the honest scalar), and a 0 (stated-absence) write
// removes the cell. The trust-thresholds screen renders from this and
// edits through setTrust, so round-tripping through the op is the
// contract being tested.
func TestSelfVectorRoundTripsSetTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	fay := newUser(t, net)

	var resp rating.SelfVectorResponse
	self.handle(t, "rating", "selfVector", rating.SelfVectorRequest{}, &resp)
	if len(resp.Entries) != 0 {
		t.Fatalf("fresh node self vector = %d entries, want 0", len(resp.Entries))
	}

	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: fay.pubkey(), Score: 0.8}, nil)
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: fay.pubkey(), Score: 0.3}, nil)

	self.handle(t, "rating", "selfVector", rating.SelfVectorRequest{}, &resp)
	if len(resp.Entries) != 2 {
		t.Fatalf("self vector = %d entries, want 2 (one tagged, one overall)", len(resp.Entries))
	}
	// Sorted by tag then person: the empty-tag overall row first.
	if resp.Entries[0].Tag != "" || resp.Entries[0].Person != fay.pubkey() {
		t.Fatalf("first entry = %+v, want overall axis for fay", resp.Entries[0])
	}
	// A stated 0.3 sits below neutral: W = (1-2*0.3)*4 = 1.6 projects
	// to P = (0 + ½·2)/(1.6+2) = 1/3.6.
	if !approxEq(resp.Entries[0].Score, 1.0/3.6) || resp.Entries[0].Mass <= 0 {
		t.Errorf("overall score = %v mass = %v, want 1/3.6 with mass", resp.Entries[0].Score, resp.Entries[0].Mass)
	}
	if resp.Entries[1].Tag != "golang" {
		t.Fatalf("second entry tag = %q, want golang", resp.Entries[1].Tag)
	}
	// R = (2*0.8-1)*4 = 2.4 projects to P = 17/22 (the disagreement
	// suite's own arithmetic for the same write).
	if !approxEq(resp.Entries[1].Score, 17.0/22.0) {
		t.Errorf("golang score = %v, want 17/22", resp.Entries[1].Score)
	}

	// setTrust 0 is stated absence: the cell leaves the vector.
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: fay.pubkey(), Score: 0}, nil)
	self.handle(t, "rating", "selfVector", rating.SelfVectorRequest{}, &resp)
	if len(resp.Entries) != 1 {
		t.Fatalf("after zero write = %d entries, want 1", len(resp.Entries))
	}
}
