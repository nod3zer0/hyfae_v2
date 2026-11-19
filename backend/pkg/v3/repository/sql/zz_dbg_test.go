package sql

import (
	"context"
	"os"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestZZDebugRecency(t *testing.T) {
	store := participationStore(t)
	ctx := context.Background()
	q := store.participation.q
	today := repository.ParticipationDay(nowForDebug())
	for i := 0; i < 5; i++ {
		peer := string(rune('a' + i))
		if err := q.UpsertParticipationBucket(ctx, dbgParams(peer, today)); err != nil {
			t.Fatalf("upsert: %v", err)
		}
	}
	recents, err := q.ListParticipationPeerRecency(ctx)
	f, _ := os.Create("/tmp/zzdbg.txt")
	defer f.Close()
	if err != nil {
		f.WriteString("recents error: " + err.Error() + "\n")
		return
	}
	for _, r := range recents {
		f.WriteString("peer=" + r.Peer + "\n")
	}
	// Also exercise the prune path directly.
	store.participation.prune(ctx)
	after, _ := q.ListParticipationPeerRecency(ctx)
	f.WriteString("after prune: " + itoa(len(after)) + "\n")
}
