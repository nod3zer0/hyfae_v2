package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCohortViewMergesTwoParticipantIdentities(t *testing.T) {
	s := newTestServer(t, t.TempDir(), "")
	alice := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	bob := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	for i, row := range []struct {
		install, self, name, target string
	}{
		{"11111111111111111111111111111111", alice, "Alice Example", bob},
		{"22222222222222222222222222222222", bob, "Bob Example", alice},
	} {
		payload, err := json.Marshal(studyCohortSnapshot{
			Self:    studyCohortIdentity{Pubkey: row.self, Name: row.name},
			Follows: []studyCohortFollow{{From: row.self, To: row.target}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`INSERT INTO study_cohort_snapshots (ts, install_id, payload) VALUES (?, ?, ?)`, i+1, row.install, payload); err != nil {
			t.Fatal(err)
		}
	}
	data, err := s.cohortView(httptest.NewRequest(http.MethodGet, "/admin/cohort/data", nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.People) != 2 {
		t.Fatalf("people = %d: %#v", len(data.People), data.People)
	}
	for i, wantName := range []string{"Alice Example", "Bob Example"} {
		person := data.People[i]
		if person.Name != wantName {
			t.Errorf("person %d name = %q, want %q", i, person.Name, wantName)
		}
		if len(person.Following) != 1 || len(person.Followers) != 1 {
			t.Errorf("%s following=%v followers=%v", wantName, person.Following, person.Followers)
		}
	}
}
