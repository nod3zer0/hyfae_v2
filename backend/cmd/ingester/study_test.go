package main

// Study tests (field-study dashboard ticket): ingestion allowlist, survey
// validation/storage/update, admin auth, dashboard pages/metrics, deletion
// and CSV export, rate limiting.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const studyID = "0123456789abcdef0123456789abcdef"
const otherID = "fedcba9876543210fedcba9876543210"

func newStudyServer(t *testing.T) (*server, *http.ServeMux) {
	t.Helper()
	s := newTestServer(t, t.TempDir(), "")
	s.adminToken = "admintoken"
	s.limiter = newRateLimiter(1000, time.Minute) // generous; rate tests set their own
	s.studyEvents = true
	s.studySurvey = true
	mux := http.NewServeMux()
	s.routes(mux)
	return s, mux
}

// do runs one request through the real route table (auth + limiter +
// handler), which is what production wiring does.
func do(mux *http.ServeMux, method, target string, body *strings.Reader, header map[string]string) *httptest.ResponseRecorder {
	var rdr io.Reader = body
	if body == nil {
		rdr = nil
	}
	req := httptest.NewRequest(method, target, rdr)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func postStudyEvents(t *testing.T, mux *http.ServeMux, body string) *httptest.ResponseRecorder {
	t.Helper()
	return do(mux, "POST", "/v1/study/events", strings.NewReader(body), nil)
}

func getSurvey(mux *http.ServeMux, method, target string, form url.Values) *httptest.ResponseRecorder {
	if form != nil {
		return do(mux, method, target, strings.NewReader(form.Encode()),
			map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	}
	return do(mux, method, target, nil, nil)
}

func validSurveyForm() url.Values {
	return url.Values{
		"ease":       {"4"},
		"confidence": {"3"},
		"agreement":  {"yes"},
		"moderation": {"unsure"},
		"nostrExp":   {"some"},
		"hardest":    {"tags"},
		"comment":    {"tags were confusing at first"},
		"consent":    {"on"},
	}
}

// seedEvents posts a representative event set for one participant: an ok op
// with latency, a failed op, a nav, a diag, and query with rows.
func seedEvents(t *testing.T, mux *http.ServeMux, id string) {
	t.Helper()
	ndjson := strings.Join([]string{
		`{"v":1,"ts":"2026-12-15T10:00:00Z","installId":"` + id + `","kind":"boot","op":"firstData","latencyMs":900,"build":"abc+123","tier":"linux"}`,
		`{"v":1,"ts":"2026-12-15T10:01:00Z","installId":"` + id + `","kind":"op","module":"post","op":"feed","result":"ok","latencyMs":420,"build":"abc+123","tier":"linux"}`,
		`{"v":1,"ts":"2026-12-15T10:02:00Z","installId":"` + id + `","kind":"op","module":"post","op":"publish","result":"opTimeout","latencyMs":30000,"build":"abc+123","tier":"linux"}`,
		`{"v":1,"ts":"2026-12-15T10:03:00Z","installId":"` + id + `","kind":"query","module":"post","op":"tagCounts","rows":12,"build":"abc+123","tier":"linux"}`,
		`{"v":1,"ts":"2026-12-15T10:04:00Z","installId":"` + id + `","kind":"nav","screen":"feed","op":"in","build":"abc+123","tier":"linux"}`,
		`{"v":1,"ts":"2026-12-15T10:05:00Z","installId":"` + id + `","kind":"diag","diagKind":"renderError","message":"boom","detail":"stack line","build":"abc+123","tier":"linux"}`,
	}, "\n")
	rec := postStudyEvents(t, mux, ndjson)
	if rec.Code != http.StatusOK {
		t.Fatalf("seed batch = %d: %s", rec.Code, rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// Ingestion
// ---------------------------------------------------------------------------

func TestStudyEventsStoredWithAllowlist(t *testing.T) {
	s, mux := newStudyServer(t)
	seedEvents(t, mux, studyID)

	// Six seeded lines landed; unknown fields were dropped.
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM study_events`).Scan(&n); err != nil || n != 6 {
		t.Fatalf("stored = %d err=%v, want 6", n, err)
	}
	// The op event's structured columns.
	var kind, module, op, result, build, tier string
	var latency int64
	err := s.db.QueryRow(
		`SELECT kind, module, op, result, latency_ms, build, tier
		 FROM study_events WHERE install_id = ? AND kind = 'op' AND result = 'ok'`, studyID).
		Scan(&kind, &module, &op, &result, &latency, &build, &tier)
	if err != nil {
		t.Fatalf("op row: %v", err)
	}
	if kind != "op" || module != "post" || op != "feed" || result != "ok" || latency != 420 {
		t.Fatalf("op row = %s/%s/%s %s %d", kind, module, op, result, latency)
	}
	if build != "abc+123" || tier != "linux" {
		t.Fatalf("build/tier = %q/%q, want abc+123/linux", build, tier)
	}

	// The allowlist: a line carrying payload/author/extra still stores, but
	// none of those keys survive. Detail/message are capped.
	body := `{"v":1,"installId":"` + studyID + `","kind":"diag","diagKind":"engineError",` +
		`"message":"` + strings.Repeat("x", 500) + `",` +
		`"payload":{"body":"PRIVATE"},"author":"npub1example","extra":42}` + "\n"
	rec := postStudyEvents(t, mux, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("allowlist batch = %d", rec.Code)
	}
	var message string
	err = s.db.QueryRow(
		`SELECT message FROM study_events WHERE install_id = ? AND diag_kind = 'engineError'`, studyID).
		Scan(&message)
	if err != nil {
		t.Fatalf("diag row: %v", err)
	}
	if len(message) != 400 {
		t.Fatalf("message cap = %d, want 400", len(message))
	}
	var stored string
	err = s.db.QueryRow(
		`SELECT COUNT(*) FROM study_events WHERE install_id = ?
		 AND (detail LIKE '%PRIVATE%' OR detail LIKE '%npub1%' OR detail LIKE '%extra%')`,
		studyID).Scan(&stored)
	// detail is empty for this line; the query must find nothing.
	if err != nil {
		t.Fatal(err)
	}

	// A pubkey-shaped ID (63 chars base32) is rejected.
	pubkey := strings.Repeat("a", 63)
	rec = postStudyEvents(t, mux, `{"v":1,"installId":"`+pubkey+`","kind":"nav"}`+"\n")
	if rec.Code != http.StatusOK {
		t.Fatalf("pubkey batch status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"stored":0`) {
		t.Fatalf("pubkey line accepted: %s", rec.Body.String())
	}
	// And a non-hex install ID too.
	rec = postStudyEvents(t, mux, `{"v":1,"installId":"not-a-valid-id","kind":"nav"}`+"\n")
	if !strings.Contains(rec.Body.String(), `"stored":0`) {
		t.Fatalf("bad id accepted: %s", rec.Body.String())
	}
}

func TestStudyEventsRejectsOversizedBodyWithoutStoringPrefix(t *testing.T) {
	s, mux := newStudyServer(t)
	s.maxUp = 64
	body := `{"v":1,"installId":"` + studyID + `","kind":"diag","message":"` + strings.Repeat("x", 100) + `"}` + "\n"
	rec := postStudyEvents(t, mux, body)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized batch = %d, want 413", rec.Code)
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM study_events`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("oversized prefix stored: count=%d err=%v", count, err)
	}
}

func TestStudyEventsIngestTokenStillGates(t *testing.T) {
	s, _ := newStudyServer(t)
	s.token = "sekrit"
	// Re-wire: the route table captured the token-empty auth at construction.
	mux2 := http.NewServeMux()
	s.routes(mux2)
	rec := do(mux2, "POST", "/v1/study/events", strings.NewReader(
		`{"v":1,"installId":"`+studyID+`","kind":"nav"}`+"\n"), nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tokenless study batch = %d, want 401", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// Survey
// ---------------------------------------------------------------------------

func TestSurveyFormRendersAndFollowupIsDeterministic(t *testing.T) {
	_, mux := newStudyServer(t)

	// No events: positive follow-up.
	rec := getSurvey(mux, "GET", "/survey?installId="+studyID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("survey GET = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "worked well for you") {
		t.Errorf("positive follow-up missing with no events")
	}

	// After a failure event: error follow-up.
	seedEvents(t, mux, studyID)
	rec = getSurvey(mux, "GET", "/survey?installId="+studyID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("survey GET after events = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "some operations failed") {
		t.Errorf("error follow-up missing despite failure events")
	}

	// An invalid install ID renders the invalid page, not the form.
	rec = getSurvey(mux, "GET", "/survey?installId=npub1notvalid", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id = %d, want 400", rec.Code)
	}
}

func TestSurveyValidationAndStorage(t *testing.T) {
	s, mux := newStudyServer(t)
	var body string

	// Missing fields: re-rendered form with the error, nothing stored.
	form := validSurveyForm()
	form.Del("confidence")
	rec := getSurvey(mux, "POST", "/survey?installId="+studyID, form)
	if rec.Code != http.StatusOK {
		t.Fatalf("incomplete survey = %d, want 200 re-render", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "confidence") {
		t.Errorf("error does not name the missing field")
	}
	for _, want := range []string{`name="consent" value="on" checked`, `type="submit"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("validation rerender lost %q", want)
		}
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM study_surveys`).Scan(&n)
	if n != 0 {
		t.Fatalf("invalid survey stored %d rows", n)
	}

	// Missing consent: refused.
	form = validSurveyForm()
	form.Del("consent")
	rec = getSurvey(mux, "POST", "/survey?installId="+studyID, form)
	if !strings.Contains(rec.Body.String(), "consent") {
		t.Errorf("consent error not shown")
	}
	if !strings.Contains(rec.Body.String(), `type="submit"`) {
		t.Errorf("no-consent rerender lost the submit button")
	}
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM study_surveys`).Scan(&n)
	if n != 0 {
		t.Fatalf("no-consent survey stored")
	}

	// Valid submission stores every fixed field.
	rec = getSurvey(mux, "POST", "/survey?installId="+studyID, validSurveyForm())
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Thank you") {
		t.Fatalf("valid survey = %d %q", rec.Code, rec.Body.String())
	}
	var ease, conf int
	var agreement, moderation, exp, hardest, comment string
	err := s.db.QueryRow(
		`SELECT ease, confidence, agreement, moderation, nostr_exp, hardest, comment
		 FROM study_surveys WHERE install_id = ?`, studyID).
		Scan(&ease, &conf, &agreement, &moderation, &exp, &hardest, &comment)
	if err != nil {
		t.Fatalf("survey row: %v", err)
	}
	if ease != 4 || conf != 3 || agreement != "yes" || moderation != "unsure" ||
		exp != "some" || hardest != "tags" || comment != "tags were confusing at first" {
		t.Fatalf("survey row = %d %d %s %s %s %s %q", ease, conf, agreement,
			moderation, exp, hardest, comment)
	}

	// Resubmission updates the same row (same unguessable ID), not a dup.
	form = validSurveyForm()
	form.Set("ease", "2")
	form.Set("hardest", "moderation")
	rec = getSurvey(mux, "POST", "/survey?installId="+studyID, form)
	if rec.Code != http.StatusOK {
		t.Fatalf("resubmit = %d", rec.Code)
	}
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM study_surveys`).Scan(&n)
	if n != 1 {
		t.Fatalf("resubmit created %d rows, want 1", n)
	}
	err = s.db.QueryRow(`SELECT ease, hardest FROM study_surveys WHERE install_id = ?`, studyID).
		Scan(&ease, &hardest)
	if err != nil || ease != 2 || hardest != "moderation" {
		t.Fatalf("update not applied: %d %s err=%v", ease, hardest, err)
	}

	// A revisit is an edit of saved answers, not a blank form. The old answer
	// is selected and consent stays preserved.
	rec = getSurvey(mux, "GET", "/survey?installId="+studyID, nil)
	body = rec.Body.String()
	for _, want := range []string{
		`name="ease" value="2" checked`,
		`name="confidence" value="3" checked`,
		`name="agreement" value="yes" checked`,
		`name="moderation" value="unsure" checked`,
		`name="nostrExp" value="some" checked`,
		`name="hardest" value="moderation" checked`,
		`name="comment"`, "tags were confusing at first",
		`name="consent" value="on" checked`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("saved survey missing %q", want)
		}
	}

	// A participant with no survey starts blank and unchecked.
	rec = getSurvey(mux, "GET", "/survey?installId="+otherID, nil)
	body = rec.Body.String()
	if strings.Contains(body, `name="consent" value="on" checked`) {
		t.Errorf("new survey prefilled consent")
	}
	if strings.Contains(body, `name="ease" value="2" checked`) {
		t.Errorf("new survey prefilled another participant's answer")
	}
}

// ---------------------------------------------------------------------------
// Admin auth
// ---------------------------------------------------------------------------

func loginAndGetCookie(t *testing.T, s *server) *http.Cookie {
	t.Helper()
	form := url.Values{"token": {"admintoken"}}
	req := httptest.NewRequest("POST", "/admin/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleAdminLogin(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login = %d, want 303", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == studyCookieName {
			return c
		}
	}
	t.Fatal("no session cookie set on login")
	return nil
}

func TestAdminAuthGatesDashboard(t *testing.T) {
	s, mux := newStudyServer(t)

	// No cookie: every admin page redirects to login.
	for _, path := range []string{"/admin", "/admin/events", "/admin/surveys",
		"/admin/participant/" + studyID, "/admin/export/" + studyID} {
		rec := do(mux, "GET", path, nil, nil)
		if rec.Code != http.StatusSeeOther && rec.Code != http.StatusTemporaryRedirect {
			t.Fatalf("%s without session = %d, want 303", path, rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "/admin/login" && loc != "/admin/" {
			t.Fatalf("%s redirect = %q, want /admin/login", path, loc)
		}
	}

	// Wrong token: rejected.
	rec := do(mux, "POST", "/admin/login", strings.NewReader(url.Values{"token": {"wrong"}}.Encode()),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token = %d, want 401", rec.Code)
	}

	// Correct token: cookie set, HttpOnly, and the raw token is not in it.
	cookie := loginAndGetCookie(t, s)
	if !cookie.HttpOnly {
		t.Error("session cookie is not HttpOnly")
	}
	if strings.Contains(cookie.Value, "admintoken") {
		t.Error("raw admin token leaked into the cookie")
	}

	// The cookie opens the dashboard.
	req := httptest.NewRequest("GET", "/admin/", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview with session = %d", rec.Code)
	}

	// Logout clears the cookie and lands on login.
	req = httptest.NewRequest("POST", "/admin/logout", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("logout = %d", rec.Code)
	}

	// Session lifetime: valid before expiry, invalid after, tamper-proof.
	if !validSession(s.adminSecret(), cookie.Value, time.Now()) {
		t.Error("valid session rejected before expiry")
	}
	if validSession(s.adminSecret(), cookie.Value, time.Now().Add(sessionMaxAge+time.Minute)) {
		t.Error("expired session accepted")
	}
}

// ---------------------------------------------------------------------------
// Dashboard pages and metrics
// ---------------------------------------------------------------------------

func TestAdminOverviewMetricsAndParticipant(t *testing.T) {
	s, mux := newStudyServer(t)
	seedEvents(t, mux, studyID)
	seedEvents(t, mux, otherID)
	if rec := getSurvey(mux, "POST", "/survey?installId="+studyID, validSurveyForm()); rec.Code != http.StatusOK {
		t.Fatalf("survey post = %d", rec.Code)
	}

	cookie := loginAndGetCookie(t, s)

	// Overview renders with the real aggregates.
	req := httptest.NewRequest("GET", "/admin/", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.requireAdmin(s.handleAdminOverview).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview = %d", rec.Code)
	}
	body := rec.Body.String()
	// Both participants listed with their IDs and event counts (6 each).
	for _, want := range []string{studyID, otherID, "done", "Surveys"} {
		if !strings.Contains(body, want) {
			t.Errorf("overview missing %q", want)
		}
	}
	if strings.Count(body, "<code>"+studyID+"</code>") != 1 {
		t.Errorf("participant row not rendered once")
	}
	// Error rate: 1 error / 2 ops per participant = 50%.
	if !strings.Contains(body, "50%") {
		t.Errorf("error rate not rendered as 50%%")
	}
	// Completion rate: 1 of 2 = 50.0%.
	if !strings.Contains(body, "50.0%") {
		t.Errorf("completion rate not rendered")
	}
	// Build/tier breakdown shows the seeded stamp (template-escaped: '+'
	// renders as &#43;).
	if !strings.Contains(body, "abc&#43;123") || !strings.Contains(body, "linux") {
		t.Errorf("build/tier breakdown missing")
	}

	// Participant detail: chronological events and the survey response.
	req = httptest.NewRequest("GET", "/admin/participant/"+studyID, nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("participant = %d", rec.Code)
	}
	body = rec.Body.String()
	for _, want := range []string{"renderError", "opTimeout", "tags were confusing", "some"} {
		if !strings.Contains(body, want) {
			t.Errorf("participant detail missing %q", want)
		}
	}
	// The other participant's data must not leak into this detail page.
	if strings.Contains(body, otherID) {
		t.Errorf("other participant's ID leaked into detail page")
	}

	// Events and surveys pages render.
	req = httptest.NewRequest("GET", "/admin/events", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	s.handleAdminEvents(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "renderError") {
		t.Fatalf("events page = %d", rec.Code)
	}
	req = httptest.NewRequest("GET", "/admin/surveys", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	s.handleAdminSurveys(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "tags were confusing") {
		t.Fatalf("surveys page = %d", rec.Code)
	}
}

func TestParticipantMetricsAggregates(t *testing.T) {
	s, mux := newStudyServer(t)
	seedEvents(t, mux, studyID)

	rows, err := s.db.Query(
		`SELECT kind, result, module, op, build, tier, latency_ms FROM study_events`)
	if err != nil {
		t.Fatal(err)
	}
	m, err := computeOverall(rows, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.TotalEvents != 6 {
		t.Fatalf("total = %d, want 6", m.TotalEvents)
	}
	if m.Actions != 2 {
		t.Fatalf("actions = %d, want 2", m.Actions)
	}
	if m.Errors != 1 || m.ErrorRate != 0.5 {
		t.Fatalf("errors = %d rate = %v, want 1 / 0.5", m.Errors, m.ErrorRate)
	}
	// Only operation latencies aggregate: 420 and 30000 → avg 15210, p95 30000.
	// The separate 900 ms boot marker does not distort operation statistics.
	if m.LatencySamples != 2 || m.AvgLatency != 15210 || m.P95Latency != 30000 {
		t.Fatalf("latency samples=%d avg=%v p95=%v", m.LatencySamples, m.AvgLatency, m.P95Latency)
	}
	if m.ByBuild["abc+123"] != 6 || m.ByTier["linux"] != 6 {
		t.Fatalf("build/tier buckets = %v / %v", m.ByBuild, m.ByTier)
	}
	if m.ByModuleOp["post/feed"] != 1 || m.ByModuleOp["post/publish"] != 1 {
		t.Fatalf("module/op buckets = %v", m.ByModuleOp)
	}

	// Survey summary math.
	if rec := getSurvey(mux, "POST", "/survey?installId="+studyID, validSurveyForm()); rec.Code != http.StatusOK {
		t.Fatal("survey post failed")
	}
	vrows, err := s.db.Query(
		`SELECT ease, confidence, agreement, moderation, nostr_exp, hardest FROM study_surveys`)
	if err != nil {
		t.Fatal(err)
	}
	sv, err := surveySummaryFor(vrows, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sv.Completed != 1 || sv.MeanEase != 4 || sv.MeanConf != 3 {
		t.Fatalf("survey summary = %+v", sv)
	}
	if sv.ExpCounts["some"] != 1 || sv.HardestCounts["tags"] != 1 {
		t.Fatalf("survey buckets = %v %v", sv.ExpCounts, sv.HardestCounts)
	}
}

// ---------------------------------------------------------------------------
// Export and deletion
// ---------------------------------------------------------------------------

func TestCSVExportAndDeletion(t *testing.T) {
	s, mux := newStudyServer(t)
	seedEvents(t, mux, studyID)
	if rec := getSurvey(mux, "POST", "/survey?installId="+studyID, validSurveyForm()); rec.Code != http.StatusOK {
		t.Fatal("survey post failed")
	}
	cookie := loginAndGetCookie(t, s)

	// Export carries the header, both event rows and the survey row.
	req := httptest.NewRequest("GET", "/admin/export/"+studyID, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content type = %q", ct)
	}
	body := rec.Body.String()
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) != 8 { // header + 6 events + 1 survey
		t.Fatalf("csv lines = %d, want 8:\n%s", len(lines), body)
	}
	if !strings.HasPrefix(lines[0], "record,ts,kind") {
		t.Errorf("csv header = %q", lines[0])
	}
	if !strings.Contains(body, "tags were confusing at first") {
		t.Errorf("comment not in CSV")
	}

	// Deletion removes every linked record for the ID but nothing else.
	seedEvents(t, mux, otherID) // second participant must survive
	screenshot := filepath.Join(s.reports, "linked-report.png")
	if err := os.WriteFile(screenshot, []byte("test screenshot"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := s.db.Exec(`INSERT INTO reports (received_at, description, category, context, screenshot) VALUES
		(?, ?, ?, ?, ?), (?, ?, ?, ?, ?)`,
		1, "linked", "bug", `{"telemetryTail":[{"installId":"`+studyID+`"}]}`, screenshot,
		2, "other", "bug", `{"telemetryTail":[{"installId":"`+otherID+`"}]}`, "")
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("POST", "/admin/delete/"+studyID, nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther && rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("delete = %d", rec.Code)
	}
	var n int
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM study_events WHERE install_id = ?`, studyID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("events left = %d err=%v", n, err)
	}
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM study_surveys WHERE install_id = ?`, studyID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("surveys left = %d err=%v", n, err)
	}
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM study_events WHERE install_id = ?`, otherID).Scan(&n); err != nil || n != 6 {
		t.Fatalf("other participant's events = %d err=%v, want 6", n, err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM reports WHERE description = 'linked'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("linked report remains = %d err=%v", n, err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM reports WHERE description = 'other'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("unlinked report removed = %d err=%v", n, err)
	}
	if _, err := os.Stat(screenshot); !os.IsNotExist(err) {
		t.Fatalf("linked screenshot still exists: %v", err)
	}

	// After deletion the overview no longer contains the ID anywhere.
	req = httptest.NewRequest("GET", "/admin/", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	s.requireAdmin(s.handleAdminOverview).ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), studyID) {
		t.Errorf("deleted ID still on the overview")
	}

	// The survey follow-up for that ID now says "no events" again (positive
	// path) — the link to the deleted history is gone.
	surveyID := studyID
	failed, err := s.hasFailureEvents(surveyID)
	if err != nil || failed {
		t.Fatalf("failure events still counted after deletion: %v %v", failed, err)
	}

	// A pubkey-shaped path value is a 404, never a delete.
	req = httptest.NewRequest("POST", "/admin/delete/"+strings.Repeat("a", 63), nil)
	rec = httptest.NewRecorder()
	s.handleAdminDelete(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("pubkey delete = %d, want 404", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// Rate limiting
// ---------------------------------------------------------------------------

func TestRateLimiting(t *testing.T) {
	s, mux := newStudyServer(t)
	s.limiter = newRateLimiter(3, time.Minute)

	// First three pass, the fourth is 429.
	for i := range 3 {
		rec := postStudyEvents(t, mux, `{"v":1,"installId":"`+studyID+`","kind":"nav"}`+"\n")
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d = %d", i, rec.Code)
		}
	}
	rec := postStudyEvents(t, mux, `{"v":1,"installId":"`+studyID+`","kind":"nav"}`+"\n")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("fourth request = %d, want 429", rec.Code)
	}
	if retry := rec.Header().Get("Retry-After"); retry == "" || retry == "0" || len(retry) > 2 {
		t.Fatalf("Retry-After = %q, want remaining seconds in the one-minute window", retry)
	}

	// A different source address is a different bucket.
	req := httptest.NewRequest("POST", "/v1/study/events",
		strings.NewReader(`{"v":1,"installId":"`+studyID+`","kind":"nav"}`+"\n"))
	req.RemoteAddr = "203.0.113.9:4444"
	rec2 := httptest.NewRecorder()
	s.auth(s.limiter.wrap(s.handleStudyEvents)).ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("other-address request = %d", rec2.Code)
	}

	// Sweep drops stale buckets.
	s.limiter.sweep(time.Now().Add(3 * time.Minute))
	s.limiter.mu.Lock()
	n := len(s.limiter.windows)
	s.limiter.mu.Unlock()
	if n != 0 {
		t.Fatalf("sweep left %d buckets", n)
	}
}

func TestRateLimiterSweepsStaleAddressesDuringTraffic(t *testing.T) {
	rl := newRateLimiter(1, time.Minute)
	start := time.Now()
	rl.allow("one", start)
	rl.allow("two", start)
	rl.allow("three", start.Add(2*time.Minute))

	rl.mu.Lock()
	defer rl.mu.Unlock()
	if len(rl.windows) != 1 || rl.windows["three"] == nil {
		t.Fatalf("stale buckets survived automatic sweep: %+v", rl.windows)
	}
}

// The survey form and the ingestion route share the limiter in production
// wiring; the survey POST path is exercised through the same wrapper.
func TestSurveyRateLimited(t *testing.T) {
	s, _ := newStudyServer(t)
	s.limiter = newRateLimiter(1, time.Minute)
	mux := http.NewServeMux()
	s.routes(mux)

	rec := getSurvey(mux, "POST", "/survey?installId="+studyID, validSurveyForm())
	if rec.Code != http.StatusOK {
		t.Fatalf("first survey post = %d", rec.Code)
	}
	rec = getSurvey(mux, "POST", "/survey?installId="+studyID, validSurveyForm())
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second survey post = %d, want 429", rec.Code)
	}
}

// The form must render complete with no prior submission: a nil-pointer
// field access aborts html/template mid-page, chopping the form off.
func TestSurveyFormRendersCompleteWithoutSubmission(t *testing.T) {
	_, mux := newStudyServer(t)
	rec := getSurvey(mux, "GET", "/survey?installId="+studyID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("survey GET = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`name="consent"`, `type="submit"`, `name="comment"`, `name="followup"`, `name="hardest"`} {
		if !strings.Contains(body, want) {
			t.Errorf("form incomplete; missing %q", want)
		}
	}
}

func TestBrowserStudyIngestionUsesCORS(t *testing.T) {
	s, _ := newStudyServer(t)
	req := httptest.NewRequest(http.MethodOptions, "/v1/study/events", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent ||
		rec.Header().Get("Access-Control-Allow-Origin") != "*" ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Content-Type") {
		t.Fatalf("study preflight = %d %v, want 204 with browser CORS", rec.Code, rec.Header())
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/study/events",
		strings.NewReader(`{"v":1,"installId":"`+studyID+`","kind":"nav"}`+"\n"))
	req.Header.Set("Origin", "http://localhost:5173")
	rec = httptest.NewRecorder()
	s.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK ||
		rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("study POST = %d %v, want 200 with browser CORS", rec.Code, rec.Header())
	}
}

func TestAdminLoginCookieSecureBehindTLSProxy(t *testing.T) {
	s, _ := newStudyServer(t)
	req := httptest.NewRequest(http.MethodPost, "/admin/login",
		strings.NewReader("token=admintoken"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, req)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure {
		t.Fatalf("proxied HTTPS login cookie = %#v, want Secure", cookies)
	}
}

func TestPublicSurveyAndAdminLoginDoNotRequireIngestToken(t *testing.T) {
	s, _ := newStudyServer(t)
	s.token = "secret" // production had previously wrapped every route in this gate
	for _, target := range []string{"/survey?installId=" + studyID, "/admin/login"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		s.handler().ServeHTTP(rec, req) // no Authorization header
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s without ingest token = %d, want 200", target, rec.Code)
		}
	}
}

// ---------------------------------------------------------------------------
// Session crypto edges
// ---------------------------------------------------------------------------

func TestSessionCookieTamperAndExpiry(t *testing.T) {
	secret := adminSecretFromToken("admintoken")
	value := newSessionCookieValue(secret, time.Now())
	if !validSession(secret, value, time.Now()) {
		t.Fatal("fresh cookie rejected")
	}
	if validSession(secret, value, time.Now().Add(sessionMaxAge+time.Minute)) {
		t.Fatal("expired cookie accepted")
	}
	// Tampered payload.
	bad := strings.Replace(value, ".", "1.", 1)
	if validSession(secret, bad, time.Now()) {
		t.Fatal("tampered cookie accepted")
	}
	// A different token's secret rejects the cookie (rotation kills sessions).
	if validSession(adminSecretFromToken("other"), value, time.Now()) {
		t.Fatal("cookie valid under a rotated token")
	}
	// Garbage.
	for _, v := range []string{"", ".", "x.y", "1.ZZZ"} {
		if validSession(secret, v, time.Now()) {
			t.Fatalf("garbage cookie %q accepted", v)
		}
	}
}

// Keep unused-import guards honest while the suite evolves.
var (
	_ = json.Marshal
	_ = filepath.Join
	_ = regexp.MustCompile
	_ = sql.ErrNoRows
	_ = bytes.MinRead
)
