package hyfsim

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func snapshotFixture(t *testing.T, data string) snapshotFile {
	t.Helper()
	var snap snapshotFile
	if err := json.Unmarshal([]byte(data), &snap); err != nil {
		t.Fatalf("parse snapshot fixture: %v", err)
	}
	return snap
}

func TestBuildCheckReachMetricsUsesOnlyContemporaneousEvidence(t *testing.T) {
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	snaps := []snapshotFile{
		// Old-run shape: feedTopIds is readable, but supplies no evidence that
		// could credit either a claim/check sighting or a checked exposure.
		snapshotFixture(t, `{"turn":2,"time":"`+base.Format(time.RFC3339)+`","personas":[{"name":"alice","feedTopIds":["claim-post"]}]}`),
		snapshotFixture(t, `{"turn":4,"time":"`+base.Add(10*time.Second).Format(time.RFC3339)+`","personas":[
			{"name":"alice","feedTopIds":["claim-post"],"feedEntries":[{"postId":"claim-post","blurred":false,"moderation":{}}]},
			{"name":"bob","feedTopIds":["claim-post"],"feedEntries":[{"postId":"claim-post","blurred":false,"moderation":{}}]}
		]}`),
		snapshotFixture(t, `{"turn":6,"time":"`+base.Add(20*time.Second).Format(time.RFC3339)+`","personas":[
			{"name":"alice","feedTopIds":["claim-post"],"feedEntries":[{"postId":"claim-post","blurred":true,"attachedCheck":{"authorPubkey":"checker","dTag":"rebuttal","tier":"prominent"},"moderation":{}}]},
			{"name":"carol","feedTopIds":["claim-post"],"feedEntries":[{"postId":"claim-post","blurred":false,"attachedCheck":{"authorPubkey":"checker","dTag":"rebuttal","tier":"hidden"},"moderation":{}}]}
		]}`),
		snapshotFixture(t, `{"turn":8,"time":"`+base.Add(30*time.Second).Format(time.RFC3339)+`","personas":[
			{"name":"bob","feedTopIds":["claim-post","other"],"feedEntries":[{"postId":"claim-post","blurred":false,"attachedCheck":{"authorPubkey":"checker","dTag":"rebuttal","tier":"plain"},"moderation":{}},{"postId":"other","blurred":false,"moderation":{}}]}
		]}`),
	}
	curves := map[string]ReachCurve{"claim": {Posts: []string{"claim-post"}}}
	got := buildCheckReachMetrics(snaps, curves)["claim"]

	if got.Appearances != 5 || got.WithCheck != 2 || got.UnmeasuredAppearances != 1 {
		t.Fatalf("impression counts = appearances %d, checked %d, unmeasured %d; want 5, 2, 1",
			got.Appearances, got.WithCheck, got.UnmeasuredAppearances)
	}
	if got.UniqueClaimViewers != 3 || got.UniqueCheckViewers != 2 {
		t.Fatalf("distinct viewers = %d claim, %d checked; want 3, 2", got.UniqueClaimViewers, got.UniqueCheckViewers)
	}
	if got.CheckShare == nil || math.Abs(*got.CheckShare-0.4) > 1e-9 {
		t.Fatalf("impression check share = %v, want 0.4", got.CheckShare)
	}
	if got.UniqueViewerCheckShare == nil || math.Abs(*got.UniqueViewerCheckShare-2.0/3.0) > 1e-9 {
		t.Fatalf("viewer check share = %v, want 2/3", got.UniqueViewerCheckShare)
	}
	if got.FirstClaimSightingTurn == nil || *got.FirstClaimSightingTurn != 4 ||
		got.FirstCheckSightingTurn == nil || *got.FirstCheckSightingTurn != 6 {
		t.Fatalf("first sighting turns = claim %v, check %v; want 4, 6",
			got.FirstClaimSightingTurn, got.FirstCheckSightingTurn)
	}
	if got.TimeToFirstCheckedExposureSeconds == nil || *got.TimeToFirstCheckedExposureSeconds != 10 {
		t.Fatalf("time to checked exposure = %v, want 10 seconds", got.TimeToFirstCheckedExposureSeconds)
	}
	if got.ImpressionMeasurement.Status != "low-power" || got.ViewerMeasurement.Status != "low-power" {
		t.Fatalf("small samples not marked low-power: %+v %+v", got.ImpressionMeasurement, got.ViewerMeasurement)
	}
}

func TestBuildCheckReachMetricsEmptyDenominatorIsNull(t *testing.T) {
	got := buildCheckReachMetrics(nil, map[string]ReachCurve{"claim": {Posts: []string{"claim-post"}}})["claim"]
	if got.Appearances != 0 || got.UnmeasuredAppearances != 0 {
		t.Fatalf("empty fixture has appearances: %+v", got)
	}
	if got.CheckShare != nil || got.UniqueViewerCheckShare != nil || got.FirstClaimSightingTurn != nil ||
		got.FirstCheckSightingTurn != nil || got.TimeToFirstCheckedExposureSeconds != nil {
		t.Fatalf("empty denominators produced measured values: %+v", got)
	}
	if got.ImpressionMeasurement.Status != "unmeasured" || got.ViewerMeasurement.Status != "unmeasured" {
		t.Fatalf("empty denominators not marked unmeasured: %+v", got)
	}
	if zero := measuredRatio(0, 3); zero == nil || *zero != 0 {
		t.Fatalf("a real zero numerator with a valid denominator must remain measured: %v", zero)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"checkShare", "uniqueViewerCheckShare", "firstClaimSightingTurn",
		"firstCheckSightingTurn", "timeToFirstCheckedExposureSeconds"} {
		if value, ok := fields[key]; !ok || value != nil {
			t.Errorf("%s = %#v (present %v), want explicit JSON null", key, value, ok)
		}
	}
}

func TestSnapshotEvidenceRoundTripsBlurAndModeration(t *testing.T) {
	snap := snapshotFixture(t, `{"turn":1,"personas":[{"name":"alice","feedTopIds":["post"],"feedEntries":[{
		"postId":"post","blurred":true,"attachedCheck":{"authorPubkey":"checker","dTag":"article","tier":"plain"},
		"moderation":{"applied":[{"value":"cw:spam","tally":0.8}],"prompt":[{"value":"misleading","flagCount":2}],
		"trusted":[{"value":"cw:spam","labelerPubkey":"trusted","weight":0.7}],
		"untrusted":[{"value":"misleading","labelerPubkey":"other","weight":0.1}]}
	}]}]}`)
	entry := snap.Personas[0].FeedEntries[0]
	if !entry.Blurred || entry.AttachedCheck == nil || entry.AttachedCheck.DTag != "article" ||
		entry.Moderation == nil || len(entry.Moderation.Applied) != 1 || len(entry.Moderation.Prompt) != 1 ||
		len(entry.Moderation.Trusted) != 1 || len(entry.Moderation.Untrusted) != 1 {
		t.Fatalf("snapshot evidence did not round trip: %+v", entry)
	}
}
