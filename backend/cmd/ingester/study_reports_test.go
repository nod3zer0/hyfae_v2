package main

// Focused tests for the admin user-reports dashboard: filter combination,
// rendered evidence (participant names, diagnostics, screenshots), the
// always-visible global totals, and honest handling of bad input and empty
// results. The handler is called directly because route wiring lives in
// main.go, which this change does not touch.

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// seedReport inserts one report row with a full context payload, like the
// client's report flow sends it.
func seedReport(t *testing.T, s *server, receivedAt int64, description, category, contextJSON, screenshot string) int64 {
	t.Helper()
	res, err := s.db.Exec(`INSERT INTO reports (received_at, description, category, context, screenshot)
		VALUES (?, ?, ?, ?, ?)`, receivedAt, description, category, contextJSON, screenshot)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// reportContext builds a context JSON the client shape: app version, screen,
// telemetry tail carrying the install ID, build/tier stamp, and events.
func reportContext(installID, screen, appVersion, build, tier string, tail ...string) string {
	entries := make([]string, 0, len(tail))
	if installID != "" {
		entries = append(entries, fmt.Sprintf(`{"v":1,"installId":%q,"kind":"nav","screen":%q,"build":%q,"tier":%q}`, installID, screen, build, tier))
	}
	entries = append(entries, tail...)
	return fmt.Sprintf(`{"appVersion":%q,"screen":%q,"telemetryTail":[%s]}`, appVersion, screen, strings.Join(entries, ","))
}

func getReportsPage(t *testing.T, s *server, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	s.handleAdminReports(rec, req)
	return rec
}

func TestAdminReportsFiltersAndRendering(t *testing.T) {
	s, _ := newStudyServer(t)

	// Alice's cohort snapshot names her install; Bob stays unnamed.
	alicePayload := fmt.Sprintf(`{"self":{"pubkey":%q,"name":"Alice Example"}}`, strings.Repeat("a", 64))
	if _, err := s.db.Exec(`INSERT INTO study_cohort_snapshots (ts, install_id, payload) VALUES (?, ?, ?)`,
		1, studyID, alicePayload); err != nil {
		t.Fatal(err)
	}

	screenshot := filepath.Join(s.reports, "report-shot.png")
	if err := os.WriteFile(screenshot, []byte("png bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	seedReport(t, s, 100, "Feed freezes when I follow someone", "bug",
		reportContext(studyID, "feed", "0.9.1", "abc+123", "linux",
			`{"v":1,"installId":"`+studyID+`","kind":"op","module":"post","op":"follow","result":"opTimeout"}`,
			`{"v":1,"kind":"diag","diagKind":"engineError","message":"sql: database is locked"}`),
		screenshot)
	seedReport(t, s, 200, "Please add dark mode", "improvement",
		reportContext(otherID, "settings", "0.9.1", "", ""), "")
	seedReport(t, s, 300, "Too slow on cold start", "performance",
		reportContext("", "", "0.9.0", "", ""), "")
	seedReport(t, s, 400, "Search finds nothing for ę discourse", "bug",
		reportContext(studyID, "search", "0.9.2", "", ""), "")
	seedReport(t, s, 500, "CPU pegged at 100% then crash", "bug",
		reportContext("", "", "0.9.2", "", ""), "")

	// Unfiltered: newest first, global totals cover every stored report.
	rec := getReportsPage(t, s, "/admin/reports")
	if rec.Code != http.StatusOK {
		t.Fatalf("unfiltered = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if got := strings.Count(body, "<tr>"); got != 6 { // header + 5 reports
		t.Fatalf("rows = %d, want 6 (header + 5)\n%s", got, body)
	}
	for _, want := range []string{
		"Feed freezes when I follow someone", "Alice Example",
		"post/follow → opTimeout", "engineError: sql: database is locked",
		"Too slow on cold start",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if !strings.Contains(body, "/admin/reports/1") {
		t.Errorf("screenshot link for report 1 missing")
	}
	if !strings.Contains(body, "Please add dark mode") || !strings.Contains(body, "All categories") {
		t.Errorf("improvement report or filter dropdown missing")
	}
	// "Search finds nothing" (received 400) must precede "Too slow" (300).
	first, second := strings.Index(body, "Too slow on cold start"), strings.Index(body, "Search finds nothing")
	if first < second {
		t.Errorf("unfiltered page not newest first")
	}

	// Combined filters: participant + category + screenshot + sort.
	rec = getReportsPage(t, s,
		"/admin/reports?q=follow&category=bug&installId="+studyID+"&screenshot=yes&sort=oldest&limit=25")
	if rec.Code != http.StatusOK {
		t.Fatalf("combined = %d: %s", rec.Code, rec.Body.String())
	}
	body = rec.Body.String()
	if !strings.Contains(body, "Feed freezes when I follow someone") {
		t.Errorf("combined filter dropped the matching report\n%s", body)
	}
	if strings.Contains(body, "Too slow on cold start") || strings.Contains(body, "Search finds nothing") {
		t.Errorf("combined filter kept non-matching reports\n%s", body)
	}
	// Global totals stay visible and unfiltered on a filtered page.
	for _, total := range []string{"<strong>5</strong> total", "<strong>3</strong> bug"} {
		if !strings.Contains(body, total) {
			t.Errorf("filtered page missing global total %q", total)
		}
	}

	// Free text is matched literally: % stays a percent, not a wildcard.
	rec = getReportsPage(t, s, "/admin/reports?q="+url.QueryEscape("100%"))
	if rec.Code != http.StatusOK {
		t.Fatalf("wildcard query = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "CPU pegged at 100%") {
		t.Errorf("literal %% search did not find the percent report\n%s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Too slow on cold start") {
		t.Errorf("%% in search acted as a LIKE wildcard\n%s", rec.Body.String())
	}

	// Screenshot=no and participant=bob select exactly the dark-mode row.
	rec = getReportsPage(t, s, "/admin/reports?screenshot=no&installId="+otherID)
	body = rec.Body.String()
	if !strings.Contains(body, "Please add dark mode") || strings.Contains(body, "Feed freezes") {
		t.Errorf("screenshot=no + participant filter wrong\n%s", body)
	}

	// Unknown install ID in the URL is rejected, not silently ignored.
	if rec := getReportsPage(t, s, "/admin/reports?installId=zzzz"); rec.Code != http.StatusBadRequest {
		t.Errorf("invalid install id = %d, want 400", rec.Code)
	}
	for _, bad := range []string{"category=hax", "sort=sideways", "limit=7", "screenshot=maybe"} {
		if rec := getReportsPage(t, s, "/admin/reports?"+bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", bad, rec.Code)
		}
	}

	// Empty result set says so honestly instead of rendering an empty table.
	rec = getReportsPage(t, s, "/admin/reports?q=zzz-nothing-matches")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No reports match the current filters") {
		t.Errorf("empty state = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAdminReportsTailWithoutInstallStaysLinked(t *testing.T) {
	s, _ := newStudyServer(t)

	// The only install mention lives on a later diag entry, not the first
	// line: the dashboard must still resolve the participant name.
	seedReport(t, s, 10, "crash on follow", "bug",
		`{"appVersion":"0.9","screen":"feed","telemetryTail":[`+
			`{"v":1,"kind":"diag","diagKind":"engineError","message":"boom"},`+
			`{"v":1,"installId":"`+studyID+`","kind":"op","module":"post","op":"follow","result":"opRefused"}]}`,
		"")
	seedReport(t, s, 20, "unrelated", "other",
		reportContext(otherID, "feed", "0.9", "", ""), "")

	rec := getReportsPage(t, s, "/admin/reports")
	if rec.Code != http.StatusOK {
		t.Fatalf("page = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "/admin/participant/"+studyID) {
		t.Errorf("install ID from a later tail entry not linked\n%s", body)
	}

	// Participant filter uses the same linkage shape as deletion.
	rec = getReportsPage(t, s, "/admin/reports?installId="+studyID)
	if n := strings.Count(rec.Body.String(), "crash on follow"); n != 1 {
		t.Errorf("tail-linked report not selectable, count = %d\n%s", n, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "unrelated") {
		t.Errorf("participant filter kept another participant's report\n%s", rec.Body.String())
	}
}

func TestAdminReportsDiagnosticsCappedAndHonest(t *testing.T) {
	s, _ := newStudyServer(t)

	tail := `{"v":1,"kind":"diag","diagKind":"opTimeout","message":"` + strings.Repeat("x", 300) + `"},`
	opN := 0
	for range 7 { // diag + five ops render, two ops overflow
		tail += fmt.Sprintf(`{"v":1,"installId":"%s","kind":"op","module":"post","op":"op%d","result":"opError"},`, studyID, opN)
		opN++
	}
	tail = strings.TrimSuffix(tail, ",")
	seedReport(t, s, 5, "many failures", "bug", reportContext(studyID, "feed", "0.9", "", ""), "")

	// Overwrite the seeded context with the raw tail (reportContext adds a
	// nav entry; this test wants exactly the diag plus seven failed ops).
	if _, err := s.db.Exec(`UPDATE reports SET context = ?`, `{"appVersion":"0.9","screen":"feed","telemetryTail":[`+tail+`]}`); err != nil {
		t.Fatal(err)
	}

	rec := getReportsPage(t, s, "/admin/reports")
	if rec.Code != http.StatusOK {
		t.Fatalf("page = %d", rec.Code)
	}
	body := rec.Body.String()
	if got := strings.Count(body, "<li>"); got != 5 {
		t.Errorf("rendered diagnostics = %d, want cap 5\n%s", got, body)
	}
	if !strings.Contains(body, "+3 more") {
		t.Errorf("overflow count missing\n%s", body)
	}
	if !strings.Contains(body, strings.Repeat("x", 200)+"…") {
		t.Errorf("diag message not clipped at the 200-rune cap with ellipsis")
	}
	if strings.Contains(body, strings.Repeat("x", 250)) {
		t.Errorf("diag text beyond the cap rendered")
	}

	// A report whose context is not JSON still renders its description.
	seedReport(t, s, 6, "broken context report", "other", `not json{`, "")
	rec = getReportsPage(t, s, "/admin/reports")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "broken context report") {
		t.Errorf("non-JSON context broke the page: %d", rec.Code)
	}

	// A report with no failures at all says "none recorded", not blank.
	seedReport(t, s, 7, "praise only", "other", reportContext(studyID, "feed", "0.9", "", ""), "")
	rec = getReportsPage(t, s, "/admin/reports?limit=25")
	if !strings.Contains(rec.Body.String(), "none recorded") {
		t.Errorf("no-diagnostic report missing its honest marker\n%s", rec.Body.String())
	}
}

func TestAdminReportsParticipantDropdownListsCohortNames(t *testing.T) {
	s, _ := newStudyServer(t)
	alicePayload := fmt.Sprintf(`{"self":{"pubkey":%q,"name":"Alice Example"}}`, strings.Repeat("a", 64))
	bobPayload := fmt.Sprintf(`{"self":{"pubkey":%q,"name":"Bob Example"}}`, strings.Repeat("b", 64))
	for i, seed := range []struct{ id, payload string }{
		{studyID, alicePayload}, {otherID, bobPayload},
	} {
		if _, err := s.db.Exec(`INSERT INTO study_cohort_snapshots (ts, install_id, payload) VALUES (?, ?, ?)`,
			i+1, seed.id, seed.payload); err != nil {
			t.Fatal(err)
		}
	}
	unnamedID := strings.Repeat("c", 32)
	if _, err := s.db.Exec(`INSERT INTO study_events (ts, install_id, kind) VALUES (1, ?, 'nav')`, unnamedID); err != nil {
		t.Fatal(err)
	}
	seedReport(t, s, 1, "a bug", "bug", reportContext(studyID, "feed", "0.9", "", ""), "")

	rec := getReportsPage(t, s, "/admin/reports")
	body := rec.Body.String()
	for _, want := range []string{"Alice Example (" + studyID[:8] + ")", "Bob Example (" + otherID[:8] + ")", "Unnamed (" + unnamedID[:8] + ")"} {
		if !strings.Contains(body, want) {
			t.Errorf("dropdown missing %q\n%s", want, body)
		}
	}
	// Bob appears in the dropdown even though only Alice sent a report:
	// the dropdown is the participant roster, not the report list.
	if strings.Count(body, "a bug") != 1 {
		t.Errorf("report row rendered wrong count")
	}
}
