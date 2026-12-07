package hyfsim_test

import (
	"context"
	"encoding/json"
	"testing"
)

// The sim-side integration of the pool repost signal: a repost flips
// the reposting viewer's own pool row count (the write side the
// rebuild stamps), so W2's reach chain starts from real acts.
func TestRepostPoolSignalIntegration(t *testing.T) {
	_, world, _, shutdown := bootComposedWorld(t)
	defer shutdown()
	alice := world.Persona("alice")
	ids := postIDsByContent(t, alice)
	if _, err := alice.Act(context.Background(), "post", "repost",
		json.RawMessage(`{"postId":"`+ids["go-post-1"]+`"}`)); err != nil {
		t.Fatalf("repost: %v", err)
	}
	rows, err := alice.Store().FeedPools().List(context.Background())
	if err != nil {
		t.Fatalf("pools: %v", err)
	}
	for _, r := range rows {
		if r.Note.ID == ids["go-post-1"] && r.Reposts != 1 {
			t.Fatalf("go-post-1 Reposts=%d, want 1", r.Reposts)
		}
	}
}
