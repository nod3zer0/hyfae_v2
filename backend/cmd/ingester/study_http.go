package main

// The study HTTP surface (field-study dashboard ticket): public survey
// pages, ingestion endpoint, admin dashboard, CSV export, per-ID deletion.
// Server-rendered html/template; SQLite via the existing handle; boring on
// purpose.

import (
	"bytes"
	"database/sql"
	"embed"
	"encoding/json"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/*.html
var templateFS embed.FS

var pageTemplates = template.Must(template.New("").Funcs(template.FuncMap{
	// pct renders a 0..1 ratio as a percentage number for printf.
	"pct": func(f float64) float64 { return f * 100 },
}).ParseFS(templateFS, "templates/*.html"))

// installIDFromRequest extracts and validates the study ID from the query
// string or form. Only the exact client shape (32 lowercase hex) passes;
// a pubkey is 63 base32 chars and can never match.
func installIDFromRequest(vals url.Values) string {
	id := strings.TrimSpace(vals.Get("installId"))
	if !validInstallID.MatchString(id) {
		return ""
	}
	return id
}

// ---------------------------------------------------------------------------
// Study ingestion
// ---------------------------------------------------------------------------

// handleStudyEvents accepts one NDJSON batch of study events. It is a
// sibling of handleTelemetry with the study allowlist: unknown fields are
// dropped server-side before anything is stored, the install ID must match
// the exact minted shape, and dynamic text is capped. One bad line never
// rejects the batch; the reply counts stored/rejected.
func (s *server) handleStudyEvents(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, s.maxUp+1))
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	if int64(len(body)) > s.maxUp {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	lines := bytes.Split(bytes.TrimRight(body, "\n"), []byte("\n"))
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "begin", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(r.Context(),
		`INSERT INTO study_events
		   (ts, install_id, kind, screen, module, op, result, latency_ms, rows,
		    diag_kind, message, detail, build, tier)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		http.Error(w, "prepare", http.StatusInternalServerError)
		return
	}
	defer stmt.Close()
	stored, rejected := 0, 0
	for _, line := range lines {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var evt studyEventLine
		if err := json.Unmarshal(line, &evt); err != nil {
			rejected++
			continue
		}
		if !validInstallID.MatchString(evt.InstallID) {
			rejected++
			continue
		}
		ts, tsErr := time.Parse(time.RFC3339, evt.Ts)
		var tsVal int64
		if tsErr != nil {
			tsVal = time.Now().Unix()
		} else {
			tsVal = ts.Unix()
		}
		var latency, rows sql.NullInt64
		if evt.LatencyMs != nil && *evt.LatencyMs >= 0 {
			latency = sql.NullInt64{Int64: *evt.LatencyMs, Valid: true}
		}
		if evt.Rows != nil && *evt.Rows >= 0 {
			rows = sql.NullInt64{Int64: *evt.Rows, Valid: true}
		}
		var graph *studyGraphSnapshot
		if evt.Kind == "graph" {
			graph, err = normalizeStudyGraph(evt.Graph)
			if err != nil {
				rejected++
				continue
			}
		}
		var health *studyNetworkHealth
		if evt.Kind == "health" {
			health, err = normalizeStudyNetworkHealth(evt.Health)
			if err != nil {
				rejected++
				continue
			}
		}
		var cohort *studyCohortSnapshot
		if evt.Kind == "cohort" {
			cohort, err = normalizeStudyCohort(evt.Cohort)
			if err != nil {
				rejected++
				continue
			}
		}
		if _, err := stmt.ExecContext(r.Context(),
			tsVal, evt.InstallID,
			sanitizeToken(evt.Kind), sanitizeToken(evt.Screen),
			sanitizeToken(evt.Module), sanitizeToken(evt.Op),
			sanitizeToken(evt.Result), latency, rows,
			sanitizeToken(evt.DiagKind), capText(evt.Message), capText(evt.Detail),
			sanitizeToken(evt.Build), sanitizeTier(evt.Tier),
		); err != nil {
			rejected++
			continue
		}
		if graph != nil {
			if err := storeStudyGraph(r.Context(), tx, evt.InstallID, tsVal, graph); err != nil {
				http.Error(w, "store graph", http.StatusInternalServerError)
				return
			}
		}
		if health != nil {
			if err := storeStudyNetworkHealth(r.Context(), tx, evt.InstallID, tsVal, health); err != nil {
				http.Error(w, "store health", http.StatusInternalServerError)
				return
			}
		}
		if cohort != nil {
			if err := storeStudyCohort(r.Context(), tx, evt.InstallID, tsVal, cohort); err != nil {
				http.Error(w, "store cohort", http.StatusInternalServerError)
				return
			}
		}
		stored++
		if stored+rejected > maxEventsBatch {
			break
		}
	}
	if stored == 0 {
		if err := tx.Commit(); err != nil {
			http.Error(w, "commit", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int{"stored": 0, "rejected": rejected})
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "commit", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int{"stored": stored, "rejected": rejected})
}

// ---------------------------------------------------------------------------
// Public survey
// ---------------------------------------------------------------------------

// handleSurvey renders the form (GET) or stores the submission (POST). The
// install ID in the query string is the only identity: the participant
// reaches the page through the link Diagnostics builds. When the same ID
// already has a stored survey, the form shows an update page instead, and a
// POST updates the existing row rather than duplicating it.
func (s *server) handleSurvey(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.surveyForm(w, r, nil, "")
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		s.surveySubmit(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *server) surveyForm(w http.ResponseWriter, r *http.Request, sub *surveySubmission, errMsg string) {
	id := installIDFromRequest(r.URL.Query())
	if id == "" {
		render(w, http.StatusBadRequest, "survey_invalid.html", nil)
		return
	}
	// On a fresh GET, show the participant's prior answers so an update is an
	// edit of what they said, not a blank questionnaire. Validation errors
	// already carry their partially submitted answers and win.
	if sub == nil {
		sub = s.savedSurvey(id)
	}
	// The form shows a deterministic follow-up chosen from this ID's event
	// history: error/failure events ask the error question, otherwise the
	// positive one. The spec forbids a generated questionnaire; these are the
	// exactly two fixed follow-ups.
	hadFailure, err := s.hasFailureEvents(id)
	if err != nil {
		http.Error(w, "query", http.StatusInternalServerError)
		return
	}
	data := map[string]any{
		"InstallID":   id,
		"HadFailure":  hadFailure,
		"Error":       errMsg,
		"Submitted":   sub,
		"EaseChoices": easeChoices,
		"YNChoices":   ynuChoices,
		"ExpChoices":  expChoices,
		"HardChoices": hardChoices,
	}
	render(w, http.StatusOK, "survey_form.html", data)
}

func (s *server) surveySubmit(w http.ResponseWriter, r *http.Request) {
	id := installIDFromRequest(r.URL.Query())
	if id == "" {
		render(w, http.StatusBadRequest, "survey_invalid.html", nil)
		return
	}
	sub, missing := parseSurvey(r.PostForm)
	if missing != "" {
		s.surveyForm(w, r, &sub, "Missing or invalid field: "+missing)
		return
	}
	// Same unguessable ID links survey to telemetry: an existing row is an
	// update, not a duplicate.
	_, err := s.db.Exec(
		`INSERT INTO study_surveys
		   (install_id, submitted_at, ease, confidence, agreement, moderation,
		    nostr_exp, hardest, comment, followup)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(install_id) DO UPDATE SET
		   submitted_at = excluded.submitted_at,
		   ease = excluded.ease,
		   confidence = excluded.confidence,
		   agreement = excluded.agreement,
		   moderation = excluded.moderation,
		   nostr_exp = excluded.nostr_exp,
		   hardest = excluded.hardest,
		   comment = excluded.comment,
		   followup = excluded.followup`,
		id, time.Now().Unix(), sub.Ease, sub.Confidence,
		sub.Agreement, sub.Moderation, sub.NostrExp, sub.Hardest, sub.Comment,
		sub.Followup)
	if err != nil {
		http.Error(w, "store", http.StatusInternalServerError)
		return
	}
	render(w, http.StatusOK, "survey_thanks.html", map[string]any{"InstallID": id})
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return host
}

// ---------------------------------------------------------------------------
// Admin: login/logout and session gating
// ---------------------------------------------------------------------------

// requestIsTLS reports whether the participant reached the app over HTTPS,
// either directly or through a trusted TLS-terminating reverse proxy.
func requestIsTLS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// requireAdmin wraps admin handlers with the signed-cookie check. A request
// without a valid session is bounced to the login page; the raw token is
// only ever accepted on the POST /admin/login form.
func (s *server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.adminToken == "" {
			http.Error(w, "admin dashboard disabled (no ADMIN_TOKEN)", http.StatusServiceUnavailable)
			return
		}
		c, err := r.Cookie(studyCookieName)
		if err != nil || !validSession(s.adminSecret(), c.Value, time.Now()) {
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

// handleAdminLogin renders the login form and consumes one ADMIN_TOKEN
// presentation. On success it sets the signed HttpOnly session cookie; the
// token itself is never stored in the cookie or echoed back.
func (s *server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		render(w, http.StatusOK, "admin_login.html", nil)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if !checkAdminToken(r.PostForm.Get("token"), s.adminToken) {
		render(w, http.StatusUnauthorized, "admin_login.html",
			map[string]any{"Error": "invalid token"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     studyCookieName,
		Value:    newSessionCookieValue(s.adminSecret(), time.Now()),
		Path:     "/admin",
		HttpOnly: true,
		Secure:   requestIsTLS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionMaxAge.Seconds()),
	})
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

// handleAdminLogout clears the session cookie and lands on the login page.
func (s *server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     studyCookieName,
		Value:    "",
		Path:     "/admin",
		HttpOnly: true,
		Secure:   requestIsTLS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// ---------------------------------------------------------------------------
// Admin pages
// ---------------------------------------------------------------------------

// handleAdminOverview renders participants, aggregate metrics, and survey
// summary on one page.
func (s *server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	data, err := s.overviewData(r)
	if err != nil {
		http.Error(w, "query", http.StatusInternalServerError)
		return
	}
	render(w, http.StatusOK, "admin_overview.html", data)
}

func (s *server) overviewData(r *http.Request) (map[string]any, error) {
	data := map[string]any{}

	// Participants: distinct install IDs with first/last activity, event
	// count, survey status, and per-participant error rate and latency.
	prows, err := s.db.Query(
		`SELECT install_id,
		        COUNT(*)            AS events,
		        MIN(ts)             AS first_ts,
		        MAX(ts)             AS last_ts,
		        SUM(CASE WHEN kind = 'op' AND result != '' AND result != 'ok'
		                 THEN 1 ELSE 0 END) AS err_events,
		        SUM(CASE WHEN kind = 'op' THEN 1 ELSE 0 END)   AS op_events,
		        AVG(CASE WHEN kind = 'op' AND latency_ms IS NOT NULL THEN latency_ms END) AS avg_lat,
		        MAX(build)          AS build,
		        MAX(tier)           AS tier
		 FROM study_events
		 GROUP BY install_id
		 ORDER BY last_ts DESC`)
	if err != nil {
		return nil, err
	}
	type partRow struct {
		InstallID   string
		Name        string
		Events      int64
		FirstTS     string
		LastTS      string
		SurveyDone  bool
		ErrorCount  int64
		ErrorRate   float64
		AvgLatency  float64
		Build, Tier string
	}
	var parts []partRow
	surveyed := map[string]bool{}
	srows, err := s.db.Query(`SELECT install_id FROM study_surveys`)
	if err != nil {
		prows.Close()
		return nil, err
	}
	for srows.Next() {
		var id string
		if err := srows.Scan(&id); err != nil {
			srows.Close()
			prows.Close()
			return nil, err
		}
		surveyed[id] = true
	}
	srows.Close()
	for prows.Next() {
		var p partRow
		var first, last, opEvents int64
		var avgLat sql.NullFloat64
		var build, tier string
		if err := prows.Scan(&p.InstallID, &p.Events, &first, &last,
			&p.ErrorCount, &opEvents, &avgLat, &build, &tier); err != nil {
			prows.Close()
			return nil, err
		}
		p.FirstTS = fmtTS(first)
		p.LastTS = fmtTS(last)
		p.ErrorRate = ratio(p.ErrorCount, opEvents)
		p.AvgLatency = avgLat.Float64
		p.Build = buildOrNone(build)
		p.Tier = tierOrNone(tier)
		if surveyed[p.InstallID] {
			p.SurveyDone = true
		}
		parts = append(parts, p)
	}
	err = prows.Err()
	prows.Close()
	if err != nil {
		return nil, err
	}
	names, err := s.cohortParticipantNames(r.Context())
	if err != nil {
		return nil, err
	}
	for i := range parts {
		parts[i].Name = names[parts[i].InstallID]
	}
	data["Participants"] = parts

	// Aggregate metrics over all events.
	mrows, err := s.db.Query(
		`SELECT kind, result, module, op, build, tier, latency_ms FROM study_events`)
	if err != nil {
		return nil, err
	}
	metrics, err := computeOverall(mrows, nil)
	if err != nil {
		return nil, err
	}
	data["Metrics"] = metrics
	data["SortedKinds"] = sortedKeys(metrics.ByKind)
	data["SortedResults"] = sortedKeys(metrics.ByResult)
	data["SortedModuleOps"] = sortedKeys(metrics.ByModuleOp)
	data["SortedBuilds"] = sortedKeys(metrics.ByBuild)
	data["SortedTiers"] = sortedKeys(metrics.ByTier)

	// Surveys.
	vrows, err := s.db.Query(
		`SELECT ease, confidence, agreement, moderation, nostr_exp, hardest
		 FROM study_surveys`)
	if err != nil {
		return nil, err
	}
	sv, err := surveySummaryFor(vrows, nil)
	if err != nil {
		return nil, err
	}
	data["Survey"] = sv
	data["SortedAgree"] = sortedKeys(sv.AgreeCounts)
	data["SortedMod"] = sortedKeys(sv.ModCounts)
	data["SortedExp"] = sortedKeys(sv.ExpCounts)
	data["SortedHardest"] = sortedKeys(sv.HardestCounts)

	// Completion rate: survey completions over participants with events.
	var withEvents int64
	if err := s.db.QueryRow(`SELECT COUNT(DISTINCT install_id) FROM study_events`).
		Scan(&withEvents); err != nil {
		return nil, err
	}
	data["ParticipantsWithEvents"] = withEvents
	data["CompletionRate"] = ratio(sv.Completed, withEvents)
	return data, nil
}

// handleAdminParticipant renders one participant's chronological events and
// survey response.
func (s *server) handleAdminParticipant(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validInstallID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	erows, err := s.db.Query(
		`SELECT ts, kind, screen, module, op, result, latency_ms, rows,
		        diag_kind, message, detail, build, tier
		 FROM study_events WHERE install_id = ? ORDER BY ts, id`, id)
	if err != nil {
		http.Error(w, "query", http.StatusInternalServerError)
		return
	}
	defer erows.Close()
	type evRow struct {
		TS       string
		Kind     string
		Screen   string
		Module   string
		Op       string
		Result   string
		Latency  sql.NullInt64
		Rows     sql.NullInt64
		DiagKind string
		Message  string
		Detail   string
		Build    string
		Tier     string
	}
	var events []evRow
	for erows.Next() {
		var e evRow
		var ts int64
		if err := erows.Scan(&ts, &e.Kind, &e.Screen, &e.Module, &e.Op, &e.Result,
			&e.Latency, &e.Rows, &e.DiagKind, &e.Message, &e.Detail, &e.Build, &e.Tier); err != nil {
			http.Error(w, "scan", http.StatusInternalServerError)
			return
		}
		e.TS = fmtTS(ts)
		events = append(events, e)
	}
	if err := erows.Err(); err != nil {
		http.Error(w, "scan", http.StatusInternalServerError)
		return
	}

	var sv surveyRow
	var surveyOK bool
	var svAt int64
	err = s.db.QueryRow(
		`SELECT submitted_at, ease, confidence, agreement, moderation,
		        nostr_exp, hardest, comment, followup
		 FROM study_surveys WHERE install_id = ?`, id).
		Scan(&svAt, &sv.Ease, &sv.Confidence, &sv.Agreement, &sv.Moderation,
			&sv.NostrExp, &sv.Hardest, &sv.Comment, &sv.Followup)
	switch {
	case err == sql.ErrNoRows:
		surveyOK = false
	case err != nil:
		http.Error(w, "query", http.StatusInternalServerError)
		return
	default:
		surveyOK = true
		sv.SubmittedAt = fmtTS(svAt)
	}

	render(w, http.StatusOK, "admin_participant.html", map[string]any{
		"InstallID": id,
		"Events":    events,
		"Survey":    sv,
		"HasSurvey": surveyOK,
	})
}

// surveyRow is one stored survey rendered in the admin detail page.
type surveyRow struct {
	SubmittedAt string
	Ease        int
	Confidence  int
	Agreement   string
	Moderation  string
	NostrExp    string
	Hardest     string
	Comment     string
	Followup    string
}

// handleAdminEvents renders the recent events page (capped, newest first).
func (s *server) handleAdminEvents(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1000 {
			limit = n
		}
	}
	rows, err := s.db.Query(
		`SELECT ts, install_id, kind, screen, module, op, result, latency_ms, rows,
		        diag_kind, message, detail, build, tier
		 FROM study_events ORDER BY ts DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		http.Error(w, "query", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type evRow struct {
		TS        string
		InstallID string
		Kind      string
		Screen    string
		Module    string
		Op        string
		Result    string
		Latency   sql.NullInt64
		Rows      sql.NullInt64
		DiagKind  string
		Message   string
		Detail    string
		Build     string
		Tier      string
	}
	var events []evRow
	for rows.Next() {
		var e evRow
		var ts int64
		if err := rows.Scan(&ts, &e.InstallID, &e.Kind, &e.Screen, &e.Module, &e.Op,
			&e.Result, &e.Latency, &e.Rows, &e.DiagKind, &e.Message, &e.Detail,
			&e.Build, &e.Tier); err != nil {
			http.Error(w, "scan", http.StatusInternalServerError)
			return
		}
		e.TS = fmtTS(ts)
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "scan", http.StatusInternalServerError)
		return
	}
	render(w, http.StatusOK, "admin_events.html", map[string]any{
		"Events": events,
		"Limit":  limit,
	})
}

// handleAdminReportImage streams a report screenshot to the authenticated
// dashboard. It resolves only a stored report's file and refuses paths that
// escape the reports directory; it never serves arbitrary report context.
func (s *server) handleAdminReportImage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	var screenshot string
	if err := s.db.QueryRow(
		`SELECT screenshot FROM reports WHERE id = ?`, id,
	).Scan(&screenshot); err != nil {
		if err == sql.ErrNoRows || screenshot == "" {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "query", http.StatusInternalServerError)
		return
	}
	// The stored value is owned by the collector, but report filenames are
	// client-supplied. Contain both beneath the configured reports directory.
	root, err := filepath.Abs(s.reports)
	if err != nil {
		http.Error(w, "report path", http.StatusInternalServerError)
		return
	}
	target, err := filepath.Abs(screenshot)
	if err != nil || (!strings.HasPrefix(target, root+string(filepath.Separator)) && target != root) || target == root {
		http.Error(w, "report image unavailable", http.StatusNotFound)
		return
	}
	file, err := os.Open(target)
	if err != nil {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "open", http.StatusInternalServerError)
		return
	}
	defer file.Close()
	// The client only uploads PNGs; mime sniffing stays local and safe.
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(target), time.Time{}, file)
}

// handleAdminSurveys renders every stored survey answer.
func (s *server) handleAdminSurveys(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(
		`SELECT submitted_at, install_id, ease, confidence, agreement, moderation,
		        nostr_exp, hardest, comment
		 FROM study_surveys ORDER BY submitted_at DESC`)
	if err != nil {
		http.Error(w, "query", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type surveyRow struct {
		SubmittedAt string
		InstallID   string
		Ease        int
		Confidence  int
		Agreement   string
		Moderation  string
		NostrExp    string
		Hardest     string
		Comment     string
	}
	var out []surveyRow
	for rows.Next() {
		var sr surveyRow
		var at int64
		if err := rows.Scan(&at, &sr.InstallID, &sr.Ease, &sr.Confidence,
			&sr.Agreement, &sr.Moderation, &sr.NostrExp, &sr.Hardest, &sr.Comment); err != nil {
			http.Error(w, "scan", http.StatusInternalServerError)
			return
		}
		sr.SubmittedAt = fmtTS(at)
		out = append(out, sr)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "scan", http.StatusInternalServerError)
		return
	}
	render(w, http.StatusOK, "admin_surveys.html", map[string]any{"Surveys": out})
}

// ---------------------------------------------------------------------------
// Export and deletion
// ---------------------------------------------------------------------------

// handleAdminExport writes one participant's linked records as CSV: events
// then survey, RFC 4180 quoting. The CSV is the owner's analysis surface.
func (s *server) handleAdminExport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validInstallID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		`attachment; filename="study-`+id+`.csv"`)
	if err := s.writeParticipantCSV(w, id); err != nil {
		// Headers are already sent; log nothing that could carry an ID
		// beyond what this response already contains.
		http.Error(w, "export failed", http.StatusInternalServerError)
	}
}

// csvHeader is the export's column order; the survey rows share it with
// empty event columns and vice versa.
var csvHeader = []string{
	"record", "ts", "kind", "screen", "module", "op", "result", "latencyMs",
	"rows", "diagKind", "message", "detail", "build", "tier",
	"survey_submitted_at", "ease", "confidence", "agreement", "moderation",
	"nostr_exp", "hardest", "comment", "followup",
}

func (s *server) writeParticipantCSV(w io.Writer, id string) error {
	var buf bytes.Buffer
	csvWrite := func(fields []string) {
		for i, f := range fields {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.WriteString(csvQuote(f))
		}
		buf.WriteByte('\n')
	}
	csvWrite(csvHeader)

	rows, err := s.db.Query(
		`SELECT ts, kind, screen, module, op, result, latency_ms, rows,
		        diag_kind, message, detail, build, tier
		 FROM study_events WHERE install_id = ? ORDER BY ts, id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ts int64
		var kind, screen, module, op, result, diagKind, message, detail, build, tier string
		var latency, rowsN sql.NullInt64
		if err := rows.Scan(&ts, &kind, &screen, &module, &op, &result, &latency,
			&rowsN, &diagKind, &message, &detail, &build, &tier); err != nil {
			return err
		}
		csvWrite([]string{
			"event", fmtTS(ts), kind, screen, module, op, result,
			nullStr(latency), nullStr(rowsN), diagKind, message, detail, build, tier,
			"", "", "", "", "", "", "", "", "",
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	var sv surveyRow
	err = s.db.QueryRow(
		`SELECT submitted_at, ease, confidence, agreement, moderation,
		        nostr_exp, hardest, comment, followup
		 FROM study_surveys WHERE install_id = ?`, id).
		Scan(&sv.SubmittedAt, &sv.Ease, &sv.Confidence, &sv.Agreement,
			&sv.Moderation, &sv.NostrExp, &sv.Hardest, &sv.Comment, &sv.Followup)
	switch {
	case err == sql.ErrNoRows:
		// no survey row; export still valid
	case err != nil:
		return err
	default:
		csvWrite([]string{
			"survey", "", "", "", "", "", "", "", "", "", "", "", "", "",
			sv.SubmittedAt, strconv.Itoa(sv.Ease), strconv.Itoa(sv.Confidence),
			sv.Agreement, sv.Moderation, sv.NostrExp, sv.Hardest, sv.Comment,
			sv.Followup,
		})
	}
	_, err = w.Write(buf.Bytes())
	return err
}

func nullStr(n sql.NullInt64) string {
	if !n.Valid {
		return ""
	}
	return strconv.FormatInt(n.Int64, 10)
}

// csvQuote applies RFC 4180 quoting: wrap and double any embedded quotes.
func csvQuote(s string) string {
	if strings.ContainsAny(s, ",\"\n\r") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

// handleAdminDelete removes every linked record for one install ID, leaving
// only the aggregate counts computed from what remains. It is POST-only and
// requires the admin session.
func (s *server) handleAdminDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validInstallID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	if _, err := s.deleteParticipant(id); err != nil {
		http.Error(w, "delete failed", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

// ---------------------------------------------------------------------------
// Template rendering
// ---------------------------------------------------------------------------

func render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := pageTemplates.ExecuteTemplate(w, name, data); err != nil {
		// Headers already sent; nothing user-actionable to do. The template
		// set is compiled at startup, so this is a bug, not input.
		_ = err
	}
}
