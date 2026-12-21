package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	personA = "p_aaaaaaaaaaaa"
	personB = "p_bbbbbbbbbbbb"
	relayA  = "r_cccccccccccc"
)

func graphEvent(id, ts string, people int) string {
	rows := []string{`{"id":"` + personA + `","followed":true,"follower":true,"trust":0.8,"trustFound":true,"trustTags":{"garden":0.8},"agreement":0.2,"agreementFound":true,"following":1,"followers":1,"posts":3,"replies":2,"pubkey":"RAW-PUBKEY","name":"PRIVATE NAME","content":"PRIVATE BODY"}`}
	if people > 1 {
		rows = append(rows, `{"id":"`+personB+`","following":0,"followers":1,"posts":1,"replies":0,"trustTags":{}}`)
	}
	return `{"v":1,"ts":"` + ts + `","installId":"` + id + `","kind":"graph","build":"abc+123","tier":"web","graph":{"people":[` + strings.Join(rows, ",") + `],"follows":[{"from":"self","to":"` + personA + `"}],"relays":[{"id":"` + relayA + `","host":"relay.example","kind":"outbox","users":["` + personA + `"],"disabled":false,"self":false}],"extra":"DROP"}}` + "\n"
}

func TestStudyGraphIngestionStoresOnlyNormalizedAliases(t *testing.T) {
	s, mux := newStudyServer(t)
	rec := postStudyEvents(t, mux, graphEvent(studyID, "2026-12-16T10:00:00Z", 1))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"stored":1`) {
		t.Fatalf("graph ingest = %d %s", rec.Code, rec.Body.String())
	}
	var payload string
	if err := s.db.QueryRow(`SELECT payload FROM study_graph_snapshots WHERE install_id = ?`, studyID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"RAW-PUBKEY", "PRIVATE NAME", "PRIVATE BODY", "pubkey", "content", "extra"} {
		if strings.Contains(payload, forbidden) {
			t.Fatalf("stored graph contains %q: %s", forbidden, payload)
		}
	}
	var graph studyGraphSnapshot
	if err := json.Unmarshal([]byte(payload), &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.People) != 1 || graph.People[0].Posts != 3 || graph.People[0].TrustTags["garden"] != 0.8 {
		t.Fatalf("normalized graph = %+v", graph)
	}

	// Raw pubkeys cannot be smuggled through the alias field either.
	bad := strings.Replace(graphEvent(studyID, "2026-12-16T10:01:00Z", 1), personA, strings.Repeat("a", 64), -1)
	rec = postStudyEvents(t, mux, bad)
	if !strings.Contains(rec.Body.String(), `"stored":0`) {
		t.Fatalf("raw pubkey alias accepted: %s", rec.Body.String())
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM study_graph_snapshots`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("snapshot count = %d err=%v, want only the valid row", count, err)
	}
}

func TestAdminNetworkDataIncludesGrowthIssuesAndReports(t *testing.T) {
	s, mux := newStudyServer(t)
	seedEvents(t, mux, studyID)
	postStudyEvents(t, mux, graphEvent(studyID, "2026-12-16T10:00:00Z", 1))
	postStudyEvents(t, mux, graphEvent(studyID, "2026-12-16T10:05:00Z", 2))
	postStudyEvents(t, mux, `{"v":1,"ts":"2026-12-16T10:06:00Z","installId":"`+studyID+`","kind":"health","health":{"relays":[{"id":"`+relayA+`","host":"relay.example","self":true,"connected":true,"alive":true,"lastSuccessTs":1797806340,"lastPublishTs":1797806280}],"wantedIds":0,"inFlightFetches":0}}`+"\n")
	if _, err := s.db.Exec(`INSERT INTO reports (received_at, description, category, context)
		VALUES (?, ?, ?, ?)`, 1790000000, "map stopped updating", "bug", `{"screen":"network-map"}`); err != nil {
		t.Fatal(err)
	}
	cookie := loginAndGetCookie(t, s)
	req := httptest.NewRequest("GET", "/admin/network/data?installId="+studyID, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("network data = %d: %s", rec.Code, rec.Body.String())
	}
	var data studyNetworkData
	if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data.Selected != studyID || len(data.Participants) != 1 || len(data.History) != 2 {
		t.Fatalf("network selection/history = %+v", data)
	}
	if data.History[0].People != 1 || data.History[1].People != 2 {
		t.Fatalf("growth = %+v", data.History)
	}
	if len(data.Issues) != 2 {
		t.Fatalf("issues = %+v, want failed op and render diag", data.Issues)
	}
	if len(data.Reports) != 1 || data.Reports[0].Screen != "network-map" {
		t.Fatalf("reports = %+v", data.Reports)
	}
	if data.Reports[0].Screenshot != "" {
		t.Fatalf("text-only report exposed a screenshot = %q", data.Reports[0].Screenshot)
	}
	var graph studyGraphSnapshot
	if err := json.Unmarshal(data.Snapshot, &graph); err != nil || len(graph.People) != 2 {
		t.Fatalf("latest snapshot = %+v err=%v", graph, err)
	}
	var health studyNetworkHealth
	if err := json.Unmarshal(data.Health, &health); err != nil || len(health.Relays) != 1 || health.Relays[0].LastPublishTS == 0 {
		t.Fatalf("latest health = %+v err=%v", health, err)
	}
	if data.HealthTS == 0 || data.Participants[0].Connected != 1 || data.Participants[0].HealthTS == 0 {
		t.Fatalf("participant health summary = %+v", data.Participants[0])
	}

	req = httptest.NewRequest("GET", "/admin/network", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	for _, want := range []string{`id="graph"`, "Snapshot growth", "Network usability", "renderHealth", "Latest user reports", "setInterval"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("network page missing %q", want)
		}
	}

	if _, err := s.deleteParticipant(studyID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM study_graph_snapshots WHERE install_id = ?`, studyID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("snapshots remain after deletion: %d err=%v", count, err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM study_health_snapshots WHERE install_id = ?`, studyID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("health remains after deletion: %d err=%v", count, err)
	}
}

func TestStudyPreflightHasCORSWhenIngestionDisabled(t *testing.T) {
	s, _ := newStudyServer(t)
	s.studyEvents = false
	mux := http.NewServeMux()
	s.routes(mux)
	rec := do(mux, "OPTIONS", "/v1/study/events", nil, map[string]string{
		"Origin": "http://localhost:35903",
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("disabled study preflight = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("preflight Access-Control-Allow-Origin = %q, want *", got)
	}
	rec = do(mux, "POST", "/v1/study/events", strings.NewReader(`{"kind":"nav"}`), map[string]string{
		"Origin": "http://localhost:35903",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled study POST = %d, want 404 (enable -study)", rec.Code)
	}
	s.studySurvey = false
	rec = do(mux, "GET", "/survey?installId="+studyID, nil, nil)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "-survey") {
		t.Fatalf("disabled survey = %d %q, want 404 naming -survey", rec.Code, rec.Body.String())
	}
}

func TestAdminNetworkRequiresSession(t *testing.T) {
	_, mux := newStudyServer(t)
	for _, path := range []string{"/admin/network", "/admin/network/data"} {
		rec := do(mux, "GET", path, nil, nil)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("%s without session = %d, want 303", path, rec.Code)
		}
	}
}
