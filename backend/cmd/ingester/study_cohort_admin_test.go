package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestLatestCohortNameAppearsInOverviewAndLiveNetwork(t *testing.T) {
	s, mux := newStudyServer(t)
	seedEvents(t, mux, studyID)
	for id, name := range []string{"Alice Old", "Alice Latest"} {
		payload, err := json.Marshal(studyCohortSnapshot{
			Self: studyCohortIdentity{Pubkey: strings.Repeat("a", 64), Name: name},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`INSERT INTO study_cohort_snapshots (ts, install_id, payload) VALUES (?, ?, ?)`, id+1, studyID, payload); err != nil {
			t.Fatal(err)
		}
	}
	cookie := loginAndGetCookie(t, s)

	req := httptest.NewRequest(http.MethodGet, "/admin/network/data?installId="+studyID, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("network data = %d: %s", rec.Code, rec.Body.String())
	}
	var network studyNetworkData
	if err := json.Unmarshal(rec.Body.Bytes(), &network); err != nil {
		t.Fatal(err)
	}
	if len(network.Participants) != 1 || network.Participants[0].Name != "Alice Latest" {
		t.Fatalf("network participant name = %+v", network.Participants)
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<strong>Alice Latest</strong>") {
		t.Fatalf("overview name = %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Alice Old") {
		t.Fatal("overview rendered a superseded cohort name")
	}
}
