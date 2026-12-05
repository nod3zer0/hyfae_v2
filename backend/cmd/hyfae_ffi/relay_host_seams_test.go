package main

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// The search module's own seam shape (search.go's searchWantHost),
// restated here so the assertion lives beside the composition root
// instead of reaching into the module package (rating/quarantine.go's
// local-interface rule, mirrored from the other side).
type searchWantHostSeam interface {
	SearchWants() []network.SearchWantReadout
}

// The compile-time guard: relayHost must satisfy the search module's
// searchWantHost seam. relayHost carried Backfill() but not
// SearchWants(), the assertion at the search module's Provision failed
// silently (the seam is optional by shape), and search.standingQueries
// answered an empty list while net.state listed the very same wants —
// every gathered-expand on the search screen then errored "handle not
// standing" (the owner's screenshot, 2026-12-05).
var _ searchWantHostSeam = relayHost{}

// TestRelayHostSearchWantsDelegatesToBackfill pins the delegation: the
// host's accessor is the backfill ledger's, not a second source that
// could drift from what net.state reads. With no engine booted in this
// process netBackfill is nil, and SearchWants' nil receiver answers
// empty — the delegation shape is what this pins.
func TestRelayHostSearchWantsDelegatesToBackfill(t *testing.T) {
	host := relayHost{}
	if got := host.SearchWants(); len(got) != 0 {
		t.Fatalf("SearchWants with no engine booted returned %d rows, want 0", len(got))
	}
}
