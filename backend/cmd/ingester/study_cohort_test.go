package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
