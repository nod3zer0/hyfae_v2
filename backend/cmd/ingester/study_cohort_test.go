package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStudyCohortStoredAndAggregated(t *testing.T) {
	s := newTestServer(t, t.TempDir(), "")
	alice := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	bob := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	postID := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	event := map[string]any{
		"ts": "2023-11-14T22:13:20Z", "installId": "0123456789abcdef0123456789abcdef", "kind": "cohort",
		"cohort": map[string]any{
			"self":       map[string]any{"pubkey": alice, "name": "Alice Test"},
			"follows":    []any{map[string]any{"from": alice, "to": bob}},
			"relays":     []any{map[string]any{"url": "wss://relay.example", "kind": "both", "users": []any{alice}}},
			"postCounts": map[string]any{"1": 1},
			"posts": []any{map[string]any{
				"id": postID, "author": alice, "kind": 1, "tags": []any{"hyfae", "garden"},
				"text": "Hello named cohort", "createdAt": 1700000001,
				"seenOn": []any{"wss://relay.example"},
			}},
		},
	}
	line, _ := json.Marshal(event)
	req := httptest.NewRequest(http.MethodPost, "/v1/study/events", bytes.NewBuffer(append(line, '\n')))
	w := httptest.NewRecorder()
	s.handleStudyEvents(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ingest status %d: %s", w.Code, w.Body.String())
	}
	var response map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &response)
	if response["stored"] != float64(1) {
		t.Fatalf("stored response: %#v", response)
	}

	data, err := s.cohortView(httptest.NewRequest(http.MethodGet, "/admin/cohort/data", nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.People) != 2 {
		t.Fatalf("people = %d, want Alice and Bob", len(data.People))
	}
	if data.People[0].Name != "Alice Test" {
		t.Fatalf("first person = %#v", data.People[0])
	}
	if len(data.People[0].Following) != 1 || data.People[0].Following[0] != bob {
		t.Fatalf("following = %#v", data.People[0].Following)
	}
	if len(data.Posts) != 1 || data.Posts[0].Text != "Hello named cohort" {
		t.Fatalf("posts = %#v", data.Posts)
	}
	if len(data.Posts[0].SeenOn) != 1 || data.Posts[0].SeenOn[0] != "wss://relay.example" {
		t.Fatalf("relay provenance = %#v", data.Posts[0].SeenOn)
	}
	if len(data.Tags) != 2 || data.Tags[0].Count != 1 {
		t.Fatalf("tags = %#v", data.Tags)
	}
}

func TestStudyCohortNormalizesPostsCommentsEventsAndReposts(t *testing.T) {
	alice := strings.Repeat("a", 64)
	bob := strings.Repeat("b", 64)
	posts := make([]studyCohortPost, 0, 6)
	for i, kind := range []int{1, 1111, 6, 16, 31923, 7} {
		posts = append(posts, studyCohortPost{
			ID: strings.Repeat(string(rune('c'+i)), 64), Author: alice, Kind: kind,
			Text: "authored", Title: "Relay event", Location: "Prague", Start: 100, End: 200,
			TargetID: bob, TargetAuthor: bob, TargetKind: 1,
			Tags: []string{"hyfae-study"}, SeenOn: []string{"wss://relay.example"},
		})
	}
	out, err := normalizeStudyCohort(&studyCohortSnapshot{
		Self:       studyCohortIdentity{Pubkey: alice, Name: "Alice"},
		PostCounts: map[string]int{"1": 1, "1111": 1, "6": 1, "16": 1, "31923": 1, "7": 1},
		Posts:      posts,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Posts) != 5 || len(out.PostCounts) != 5 {
		t.Fatalf("normalized content = %d rows, counts %v", len(out.Posts), out.PostCounts)
	}
	if out.Posts[2].TargetID != bob || out.Posts[2].TargetAuthor != bob {
		t.Fatalf("repost target = %+v", out.Posts[2])
	}
	if out.Posts[4].Title != "Relay event" || out.Posts[4].Location != "Prague" || out.Posts[4].Start != 100 || out.Posts[4].End != 200 {
		t.Fatalf("calendar metadata = %+v", out.Posts[4])
	}
}

func TestStudyCohortInvalidKeyRejected(t *testing.T) {
	in := &studyCohortSnapshot{Self: studyCohortIdentity{Pubkey: "not-a-key", Name: "bad"}}
	if _, err := normalizeStudyCohort(in); err == nil {
		t.Fatal("expected invalid public key rejection")
	}
}

func TestStudyCohortDeleteRemovesSnapshot(t *testing.T) {
	s := newTestServer(t, t.TempDir(), "")
	if _, err := s.db.Exec(`INSERT INTO study_cohort_snapshots (ts, install_id, payload) VALUES (1, 'delete-me', '{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.deleteParticipant("delete-me"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM study_cohort_snapshots WHERE install_id = 'delete-me'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("remaining cohort snapshots = %d", count)
	}
}
