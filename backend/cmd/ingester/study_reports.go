package main

// The admin user-reports dashboard: one server-rendered page over the
// existing reports table (description, category, automatic context,
// screenshot). Owner questions it answers: what is broken (failed ops and
// diag entries from the report's telemetry tail) and what people dislike
// (the descriptions themselves). GET-only filters, no JS, no new schema.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// studyReportCategories is the closed category vocabulary the client sends.
var studyReportCategories = []string{"bug", "improvement", "ux", "performance", "other"}

// studyReportLimits are the only page sizes the dashboard offers; keeping
// the set closed bounds every query the page can issue.
var studyReportLimits = []string{"25", "50", "100", "200"}

const (
	// studyReportDefaultLimit applies when the query omits the size.
	studyReportDefaultLimit = "50"
	// studyReportMaxQuery caps the free-text search so one request cannot
	// grow the LIKE pattern without bound.
	studyReportMaxQuery = 200
	// studyReportMaxDiags caps the diagnostic lines rendered per report.
	studyReportMaxDiags = 5
	// studyReportMaxDiagText caps one diagnostic line's text.
	studyReportMaxDiagText = 200
)

// studyReportView is one report as the dashboard renders it: the stored row
// plus the pieces picked out of its automatic context.
type studyReportView struct {
	ID          int64
	Received    string // fmtTS of received_at, precomputed for the template
	Description string
	Category    string
	Screen      string
	AppVersion  string
	Build       string
	Tier        string
	// InstallID is the first well-formed install ID in the telemetry tail,
	// or empty when the tail names no install.
	InstallID       string
	ParticipantName string // cohort display name, empty when unnamed
	ScreenshotURL   string // empty when the report carried no screenshot
	Diagnostics     []string
	DiagnosticsMore int // tail entries beyond the rendered cap
}

// studyReportParticipant is one dropdown choice: a cohort-named install.
type studyReportParticipant struct {
	InstallID string
	ShortID   string // first 8 hex chars, for disambiguation
	Name      string
}

// studyReportTotal is the global count of one category, unfiltered.
type studyReportTotal struct {
	Category string
	Count    int
}

// studyReportsPage carries everything the template needs. Sort and Limit
// always hold a valid choice so the selects show the effective values.
type studyReportsPage struct {
	Query        string
	Category     string
	Participant  string
	Screenshot   string
	Sort         string
	Limit        string
	Categories   []string
	Limits       []string
	Participants []studyReportParticipant
	Totals       []studyReportTotal
	TotalReports int
	Matched      int
	Reports      []studyReportView
}

// escapeLikePattern makes free text literal inside a LIKE pattern: the
// wildcard characters and the escape character itself lose their meaning.
func escapeLikePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// shortInstallID renders the disambiguating prefix of a minted install ID.
func shortInstallID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// handleAdminReports renders the user-reports dashboard. Every filter is a
// GET parameter; unknown values are rejected rather than silently ignored,
// so a mistyped URL cannot look like an empty dashboard.
func (s *server) handleAdminReports(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	query := strings.TrimSpace(q.Get("q"))
	if runes := []rune(query); len(runes) > studyReportMaxQuery {
		query = string(runes[:studyReportMaxQuery])
	}
	category := q.Get("category")
	if category != "" && !slices.Contains(studyReportCategories, category) {
		http.Error(w, "invalid category", http.StatusBadRequest)
		return
	}
	participant := q.Get("installId")
	if participant != "" && !validInstallID.MatchString(participant) {
		http.Error(w, "invalid install id", http.StatusBadRequest)
		return
	}
	screenshot := q.Get("screenshot")
	if screenshot != "" && screenshot != "yes" && screenshot != "no" {
		http.Error(w, "invalid screenshot filter", http.StatusBadRequest)
		return
	}
	sortOrder := q.Get("sort")
	if sortOrder == "" {
		sortOrder = "newest"
	}
	if sortOrder != "newest" && sortOrder != "oldest" {
		http.Error(w, "invalid sort", http.StatusBadRequest)
		return
	}
	limit := q.Get("limit")
	if limit == "" {
		limit = studyReportDefaultLimit
	}
	if !slices.Contains(studyReportLimits, limit) {
		http.Error(w, "invalid limit", http.StatusBadRequest)
		return
	}

	names, err := s.cohortParticipantNames(r.Context())
	if err != nil {
		http.Error(w, "participant names", http.StatusInternalServerError)
		return
	}

	// Participant choices cover the whole study roster, not only people who
	// already shared a named cohort snapshot. Names are enrichment; the short
	// install ID keeps unnamed and duplicate-named installs distinguishable.
	ids := make(map[string]struct{}, len(names))
	for id := range names {
		ids[id] = struct{}{}
	}
	participantRows, err := s.db.QueryContext(r.Context(), `SELECT DISTINCT install_id FROM study_events`)
	if err != nil {
		http.Error(w, "participants", http.StatusInternalServerError)
		return
	}
	for participantRows.Next() {
		var id string
		if err := participantRows.Scan(&id); err != nil {
			participantRows.Close()
			http.Error(w, "participants", http.StatusInternalServerError)
			return
		}
		ids[id] = struct{}{}
	}
	if err := participantRows.Close(); err != nil {
		http.Error(w, "participants", http.StatusInternalServerError)
		return
	}
	participants := make([]studyReportParticipant, 0, len(ids))
	for id := range ids {
		name := names[id]
		if name == "" {
			name = "Unnamed"
		}
		participants = append(participants, studyReportParticipant{
			InstallID: id,
			ShortID:   shortInstallID(id),
			Name:      name,
		})
	}
	sortParticipantsByName(participants)

	// Global category totals are always computed without filters so the
	// owner keeps the full picture next to the narrowed list.
	totals, totalReports, err := s.reportCategoryTotals(r)
	if err != nil {
		http.Error(w, "totals", http.StatusInternalServerError)
		return
	}

	where := []string{"1=1"}
	args := []any{}
	if query != "" {
		where = append(where, `description LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLikePattern(query)+"%")
	}
	if category != "" {
		where = append(where, `category = ?`)
		args = append(args, category)
	}
	// Same tail-linkage shape participant deletion uses: the report's
	// context JSON names the install somewhere in its telemetry tail.
	if participant != "" {
		where = append(where, `context LIKE ?`)
		args = append(args, `%"installId":"`+participant+`"%`)
	}
	switch screenshot {
	case "yes":
		where = append(where, `screenshot != ''`)
	case "no":
		where = append(where, `screenshot = ''`)
	}
	order := "DESC"
	if sortOrder == "oldest" {
		order = "ASC"
	}
	filter := strings.Join(where, " AND ")

	var matched int
	if err := s.db.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM reports WHERE `+filter, args...).Scan(&matched); err != nil {
		http.Error(w, "count", http.StatusInternalServerError)
		return
	}

	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, received_at, description, category, context, screenshot
		 FROM reports WHERE `+filter+`
		 ORDER BY received_at `+order+`, id `+order+` LIMIT ?`,
		append(args, limit)...)
	if err != nil {
		http.Error(w, "query", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	reports := []studyReportView{}
	for rows.Next() {
		var (
			id, receivedAt int64
			description    string
			category       string
			contextJSON    string
			screenshot     string
		)
		if err := rows.Scan(&id, &receivedAt, &description, &category, &contextJSON, &screenshot); err != nil {
			http.Error(w, "scan", http.StatusInternalServerError)
			return
		}
		view := studyReportView{
			ID:          id,
			Received:    fmtTS(receivedAt),
			Description: description,
			Category:    category,
		}
		view.applyReportContext(contextJSON)
		if name := names[view.InstallID]; name != "" {
			view.ParticipantName = name
		}
		if screenshot != "" {
			view.ScreenshotURL = fmt.Sprintf("/admin/reports/%d", id)
		}
		reports = append(reports, view)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "scan", http.StatusInternalServerError)
		return
	}

	render(w, http.StatusOK, "admin_reports.html", studyReportsPage{
		Query:        query,
		Category:     category,
		Participant:  participant,
		Screenshot:   screenshot,
		Sort:         sortOrder,
		Limit:        limit,
		Categories:   studyReportCategories,
		Limits:       studyReportLimits,
		Participants: participants,
		Totals:       totals,
		TotalReports: totalReports,
		Matched:      matched,
		Reports:      reports,
	})
}

// sortParticipantsByName orders the dropdown by display name, then ID, so
// the page does not depend on map iteration order.
func sortParticipantsByName(p []studyReportParticipant) {
	for i := 1; i < len(p); i++ {
		for j := i; j > 0; j-- {
			if p[j-1].Name < p[j].Name ||
				(p[j-1].Name == p[j].Name && p[j-1].InstallID < p[j].InstallID) {
				p[j-1], p[j] = p[j], p[j-1]
				continue
			}
			break
		}
	}
}

// reportCategoryTotals counts every stored report per category, unfiltered.
// All five categories are listed, zero counts included, so the totals line
// reads the same whether or not a category has reports yet.
func (s *server) reportCategoryTotals(r *http.Request) ([]studyReportTotal, int, error) {
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT category, COUNT(*) FROM reports GROUP BY category`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var category string
		var n int
		if err := rows.Scan(&category, &n); err != nil {
			return nil, 0, err
		}
		counts[category] = n
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	totals := make([]studyReportTotal, 0, len(studyReportCategories))
	total := 0
	for _, category := range studyReportCategories {
		n := counts[category]
		total += n
		totals = append(totals, studyReportTotal{Category: category, Count: n})
	}
	return totals, total, nil
}

// applyReportContext picks the dashboard's fields out of a report's
// automatic context JSON: the screen and app version it was sent from, the
// first well-formed install ID in the telemetry tail, the build/tier stamp
// the tail lines carry, and a concise capped list of what failed before the
// report was written. Anything unexpected in the JSON is skipped, never
// fatal: a report must render even with a truncated or foreign tail.
func (v *studyReportView) applyReportContext(contextJSON string) {
	var context struct {
		AppVersion    string           `json:"appVersion"`
		Screen        string           `json:"screen"`
		TelemetryTail []map[string]any `json:"telemetryTail"`
	}
	if json.Unmarshal([]byte(contextJSON), &context) != nil {
		return
	}
	v.Screen = context.Screen
	v.AppVersion = context.AppVersion
	for _, entry := range context.TelemetryTail {
		if v.InstallID == "" {
			if id, ok := entry["installId"].(string); ok && validInstallID.MatchString(id) {
				v.InstallID = id
			}
		}
		if v.Build == "" {
			if build, ok := entry["build"].(string); ok {
				v.Build = build
			}
		}
		if v.Tier == "" {
			if tier, ok := entry["tier"].(string); ok {
				v.Tier = tier
			}
		}
		if line, failed := studyReportDiagnosticLine(entry); failed {
			if len(v.Diagnostics) < studyReportMaxDiags {
				v.Diagnostics = append(v.Diagnostics, line)
			} else {
				v.DiagnosticsMore++
			}
		}
	}
}

// studyReportDiagnosticLine renders one tail entry as a short failure line:
// failed ops as "module/op → result", diag entries as "diagKind: text". The
// second return reports whether the entry is a failure at all.
func studyReportDiagnosticLine(entry map[string]any) (string, bool) {
	kind := studyContextString(entry, "kind")
	diagKind := studyContextString(entry, "diagKind")
	result := studyContextString(entry, "result")
	switch {
	case diagKind != "":
		text := studyContextString(entry, "message")
		if text == "" {
			text = studyContextString(entry, "detail")
		}
		if text != "" {
			return diagKind + ": " + studyReportClip(text), true
		}
		return diagKind, true
	case kind == "op" && result != "" && result != "ok":
		op := studyContextString(entry, "op")
		module := studyContextString(entry, "module")
		if module != "" {
			return module + "/" + op + " → " + result, true
		}
		return op + " → " + result, true
	}
	return "", false
}

// studyContextString reads one string field from a tail entry, tolerating
// absent or non-string values.
func studyContextString(entry map[string]any, key string) string {
	s, _ := entry[key].(string)
	return s
}

// studyReportClip caps one diagnostic line's text, keeping whole runes.
func studyReportClip(s string) string {
	runes := []rune(s)
	if len(runes) <= studyReportMaxDiagText {
		return s
	}
	return string(runes[:studyReportMaxDiagText]) + "…"
}
