package sql_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestRequestHistory_RoundTripAndBoundedRetention(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	history := store.RequestHistory()

	for i := 0; i < 5; i++ {
		entry := network.CompletedRequest{
			ID:          fmt.Sprintf("request-%d", i),
			Kind:        network.RequestKindID,
			RequestedAt: time.Unix(int64(1000+i), 0).UTC(),
			SatisfiedAt: time.Unix(int64(2000+i), 0).UTC(),
		}
		if err := history.RecordRequestSatisfaction(ctx, entry, 3); err != nil {
			t.Fatalf("RecordRequestSatisfaction(%d): %v", i, err)
		}
	}

	rows, err := history.ListRequestHistory(ctx, 10)
	if err != nil {
		t.Fatalf("ListRequestHistory: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows after retention, want 3: %+v", len(rows), rows)
	}
	for i, want := range []string{"request-4", "request-3", "request-2"} {
		if rows[i].ID != want {
			t.Errorf("row %d id = %q, want %q", i, rows[i].ID, want)
		}
	}
	if !rows[0].RequestedAt.Equal(time.Unix(1004, 0)) || !rows[0].SatisfiedAt.Equal(time.Unix(2004, 0)) {
		t.Fatalf("timestamp pair did not round-trip: %+v", rows[0])
	}

	// The read has its own bound even when a caller asks for more than retained.
	limited, err := history.ListRequestHistory(ctx, 1)
	if err != nil {
		t.Fatalf("ListRequestHistory(limit=1): %v", err)
	}
	if len(limited) != 1 || limited[0].ID != "request-4" {
		t.Fatalf("limited read = %+v, want only newest row", limited)
	}
}
