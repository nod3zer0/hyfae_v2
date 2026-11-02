package demoseed

// Shared fixtures for the seed_* concern tests: one seeder, one feed
// reader, one cast-pubkey derivation. Each concern file re-runs Seed
// (doctrine: one concern per file, no cross-file coupling through
// shared mutable state).

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// seedAndBoot runs a full seed into a fresh temp slot and reopens it
// as a fresh engine — every seed_* test starts from the app's boot
// path, never the seed run's in-memory engine. The seeded Result
// rides along for the tests that read the counter table.
func seedAndBoot(t *testing.T) (*persona, Result) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	slotDir := filepath.Join(root, "slot")
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Seed(ctx, Options{SlotDir: slotDir, WorkDir: workDir})
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	return bootDemo(t, slotDir), res
}

// castPubkey derives a cast member's pubkey straight from the pinned
// mnemonic — no engine boot, no store.
func castPubkey(t *testing.T, name string) string {
	t.Helper()
	for _, e := range castEntries() {
		if e.name != name {
			continue
		}
		id, err := identity.RestoreMnemonic(e.mnemonic)
		if err != nil {
			t.Fatalf("restore %s identity: %v", name, err)
		}
		return id.Signer.Pubkey()
	}
	t.Fatalf("cast has no %q", name)
	return ""
}

// feedPost is one post.feed row as the concern tests read it —
// PostWithEngagement's wire shape (post.go:632) minus the fields no
// assertion touches.
type feedPost struct {
	ID    string
	Tags  []string
	Trust map[string]float64
	// Author is the row author's pubkey.
	Author         string
	RepostCount    int
	RepostedBySelf bool
	CommentCount   int
}

// feedOf runs the demo's own feed read and returns its rows in feed
// order — the same order the app renders.
func feedOf(t *testing.T, demo *persona) []feedPost {
	t.Helper()
	out, err := demo.eng.Handle(context.Background(), "post", "feed", []byte(`{"limit":200}`))
	if err != nil {
		t.Fatalf("post.feed: %v", err)
	}
	var resp struct {
		Posts []struct {
			Note struct {
				ID     string
				Tags   []string
				Author struct {
					Node struct {
						Pubkey string
					}
				}
			}
			RepostCount    int                `json:"repostCount"`
			RepostedBySelf bool               `json:"repostedBySelf"`
			CommentCount   int                `json:"commentCount"`
			AuthorTrust    map[string]float64 `json:"authorTrust"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read post.feed: %v", err)
	}
	rows := make([]feedPost, 0, len(resp.Posts))
	for _, p := range resp.Posts {
		rows = append(rows, feedPost{
			ID:             p.Note.ID,
			Tags:           p.Note.Tags,
			Author:         p.Note.Author.Node.Pubkey,
			RepostCount:    p.RepostCount,
			RepostedBySelf: p.RepostedBySelf,
			CommentCount:   p.CommentCount,
			Trust:          p.AuthorTrust,
		})
	}
	return rows
}

// postBy returns the feed row authored by the named cast member.
func postBy(t *testing.T, rows []feedPost, name string) feedPost {
	t.Helper()
	pub := castPubkey(t, name)
	for _, r := range rows {
		if r.Author == pub {
			return r
		}
	}
	t.Fatalf("feed has no post by %q", name)
	return feedPost{}
}

// indexOf returns the row's feed position.
func indexOf(t *testing.T, rows []feedPost, name string) int {
	t.Helper()
	pub := castPubkey(t, name)
	for i, r := range rows {
		if r.Author == pub {
			return i
		}
	}
	t.Fatalf("feed has no post by %q", name)
	return -1
}
