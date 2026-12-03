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
	"strings"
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
	Author string
	// Excerpt is the note's prose — postByExcerpt's key (network.Note
	// serializes Content under its Go field name, like ID).
	Excerpt        string
	RepostCount    int
	RepostedBySelf bool
	CommentCount   int
}

// feedOf runs the demo's own feed read and returns its rows in feed
// order — the same order the app renders.
func feedOf(t *testing.T, demo *persona) []feedPost {
	t.Helper()
	// The home union: the scenario's tag set (the unscoped feed is
	// gone; the demo follows the cast, and the two reads merge below —
	// the same shape readFeed uses).
	tags := ScenarioTags()
	payload, err := json.Marshal(map[string]any{"limit": 200, "tags": tags})
	if err != nil {
		t.Fatalf("marshal feed request: %v", err)
	}
	out, err := demo.eng.Handle(context.Background(), "post", "feed", payload)
	if err != nil {
		t.Fatalf("post.feed: %v", err)
	}
	var resp struct {
		Posts []struct {
			Note struct {
				ID      string
				Content string
				Tags    []string
				Author  struct {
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
			Excerpt:        p.Note.Content,
			RepostCount:    p.RepostCount,
			RepostedBySelf: p.RepostedBySelf,
			CommentCount:   p.CommentCount,
			Trust:          p.AuthorTrust,
		})
	}
	return rows
}

// historyItem is one rating.history row as the concern tests read it —
// RatingHistoryItem's wire shape (repository.go:1143) minus the fields
// no assertion touches. The Corrections tab and the WoT history screen
// both render from exactly this op, first-person only.
type historyItem struct {
	PostID    string  `json:"postId"`
	Author    string  `json:"authorPubkey"`
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
	// CreatedAt is unix seconds — the stamp the rating module clock
	// wrote, which is what ages under decay.
	CreatedAt int64  `json:"createdAt"`
	Excerpt   string `json:"excerpt"`
	// Source is the row's provenance: "compass" for a stated rating,
	// "repost" for a row the implicit-endorsement path derived.
	Source string `json:"source"`
}

// historyOf runs the demo's own rating history read, newest first.
func historyOf(t *testing.T, demo *persona) []historyItem {
	t.Helper()
	out, err := demo.eng.Handle(context.Background(), "rating", "history", []byte(`{}`))
	if err != nil {
		t.Fatalf("rating.history: %v", err)
	}
	var resp struct {
		Ratings []historyItem `json:"ratings"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read rating.history: %v", err)
	}
	return resp.Ratings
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

// postByExcerpt returns the feed row authored by the named cast
// member whose prose contains the given substring — the one lookup
// (author, tag) genuinely can't key, used for dee's two ticket-07
// photography posts (the reposted kingfisher find versus the
// follow-up at the hide).
func postByExcerpt(t *testing.T, rows []feedPost, name, snippet string) feedPost {
	t.Helper()
	pub := castPubkey(t, name)
	for _, r := range rows {
		if r.Author == pub && strings.Contains(r.Excerpt, snippet) {
			return r
		}
	}
	t.Fatalf("feed has no post by %q containing %q", name, snippet)
	return feedPost{}
}

// postByTag returns the feed row authored by the named cast member
// that carries the given tag — the stable lookup once ticket 07 gave
// dee, art, and demo a second post each (the trust-ordered feed
// promises nothing about which of an author's cards comes first; see
// the bake-post note in seed_clock_test.go). Uniqueness by
// (author, tag) is a scenario invariant the pins below lean on,
// EXCEPT dee's photography posts — those are keyed by excerpt
// instead (postByExcerpt), because the reposted kingfisher find must
// stay unrated while a second photography post takes the 0.55 rating.
func postByTag(t *testing.T, rows []feedPost, name, tag string) feedPost {
	t.Helper()
	pub := castPubkey(t, name)
	for _, r := range rows {
		if r.Author != pub {
			continue
		}
		for _, tg := range r.Tags {
			if tg == tag {
				return r
			}
		}
	}
	t.Fatalf("feed has no %q-tagged post by %q", tag, name)
	return feedPost{}
}

// breakdownTag reads rating.trustBreakdown for one person under one
// tag — the fan-in map's per-tag cell (own evidence plus discounted
// peer reports). Same wire shape trustBreakdown in demoseed_test.go
// reads; this one takes the tag because the clock test compares cells
// under two different tags.
func breakdownTag(t *testing.T, p *persona, person, tag string) map[string]any {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"person": person, "tags": []string{tag}})
	if err != nil {
		t.Fatalf("marshal trustBreakdown request: %v", err)
	}
	out, err := p.eng.Handle(context.Background(), "rating", "trustBreakdown", payload)
	if err != nil {
		t.Fatalf("rating.trustBreakdown: %v", err)
	}
	var resp struct {
		Tags map[string]struct {
			Explained bool             `json:"explained"`
			OwnR      float64          `json:"ownR"`
			OwnW      float64          `json:"ownW"`
			Peers     []map[string]any `json:"peers"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read trustBreakdown response: %v", err)
	}
	cell, ok := resp.Tags[tag]
	if !ok {
		t.Fatalf("no %q tag in trustBreakdown response: %s", tag, out)
	}
	return map[string]any{
		"explained": cell.Explained,
		"ownR":      cell.OwnR,
		"ownW":      cell.OwnW,
		"peers":     cell.Peers,
	}
}
