package inspect

import (
	"testing"
	"time"
)

func TestFormatFeedTable(t *testing.T) {
	items := []FeedItem{
		{
			EventID:   "event123",
			Content:   "This is a test post about Nostr development",
			Author:    "Alice",
			AuthorPub: "npub1alice...",
			WoTScore:  4.5,
			Timestamp: time.Now(),
			Replies:   3,
			Likes:     10,
			Reposts:   2,
		},
		{
			EventID:   "event456",
			Content:   "Another post with some interesting content that might be long",
			Author:    "Bob",
			AuthorPub: "npub1bob...",
			WoTScore:  3.2,
			Timestamp: time.Now().Add(-1 * time.Hour),
			Replies:   0,
			Likes:     5,
			Reposts:   1,
		},
	}

	result := FormatFeedTable(items)
	if result == "" {
		t.Error("Expected non-empty feed table")
	}
	if len(result) < 100 {
		t.Error("Feed table seems too short")
	}

	t.Logf("Feed table output:\n%s", result)
}

func TestFormatFeedTableEmpty(t *testing.T) {
	items := []FeedItem{}
	result := FormatFeedTable(items)
	if result != "No posts in feed" {
		t.Errorf("Expected 'No posts in feed', got %q", result)
	}
}

func TestFormatTrustGraph(t *testing.T) {
	graph := &TrustGraph{
		Nodes: []TrustNode{
			{Pubkey: "pubkey1abc", Nickname: "Alice", Kind: "self"},
			{Pubkey: "pubkey2def", Nickname: "Bob", Kind: "friend"},
			{Pubkey: "pubkey3ghi", Nickname: "Charlie", Kind: "extended"},
		},
		Edges: []TrustEdge{
			{From: "pubkey1abc", To: "pubkey2def", Weight: 0.8, Tag: "tech"},
			{From: "pubkey1abc", To: "pubkey3ghi", Weight: 0.6, Tag: "general"},
		},
	}

	result := FormatTrustGraph(graph)
	if result == "" {
		t.Error("Expected non-empty trust graph")
	}
	if len(result) < 50 {
		t.Error("Trust graph seems too short")
	}

	t.Logf("Trust graph output:\n%s", result)
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		input    string
		maxLen   int
		expected string
	}{
		{"short", 10, "short"},
		{"this is a very long string", 10, "this is..."},
		{"exact", 5, "exact"},
		{"toolong", 5, "to..."},
	}

	for _, tt := range tests {
		result := truncate(tt.input, tt.maxLen)
		if result != tt.expected {
			t.Errorf("truncate(%q, %d) = %q, want %q", tt.input, tt.maxLen, result, tt.expected)
		}
	}
}

func TestFindNodeNickname(t *testing.T) {
	nodes := []TrustNode{
		{Pubkey: "pubkey1", Nickname: "Alice"},
		{Pubkey: "pubkey2", Nickname: "Bob"},
	}

	result := findNodeNickname(nodes, "pubkey1")
	if result != "Alice" {
		t.Errorf("Expected 'Alice', got %q", result)
	}

	result = findNodeNickname(nodes, "pubkey3unknown")
	if result != "pubkey3u" {
		t.Errorf("Expected truncated pubkey 'pubkey3u', got %q", result)
	}
}
