// Command ingester is the server-side receiver for the product-insights
// pipeline (the sweep's grilling 2026-11-20, ticket 01+02): telemetry
// batches the client aggregates daily, and user reports (screenshot +
// description + category + automatic context). It is deliberately NOT
// part of the node's engine — this is owner-side infrastructure,
// deployed wherever the TELEMETRY_URL / report endpoint the client
// builds with is reachable.
//
// Endpoints:
//
//	POST /v1/telemetry  — a JSON batch of events:
//	    {"events": [{"ts": unix, "metric": "...", "value": n,
//	                 "attrs": {...}}]}
//	POST /v1/report     — multipart/form-data:
//	    description (text), category (text), context (JSON text),
//	    screenshot (PNG bytes, optional)
//	GET  /v1/reports    — the stored reports, newest first (the
//	                      owner's review read; bearer-gated)
//
// Storage is one SQLite file (the same driver the node uses). Every
// write endpoint accepts an optional bearer token — when INGEST_TOKEN
// is set, requests must carry `Authorization: Bearer <token>` or they
// are rejected with 401. The token is deployment configuration, not a
// user-facing secret: the client builds that ship a URL ship the
// matching token in the same dart-define posture the telemetry URL
// already uses.
//
// The service keeps no user identity. The client is trusted to have
// aggregated locally and stripped content; the ingester stores what
// arrives as received (its trust posture is the owner's own review
// surface, not a public API).
package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type config struct {
	addr      string
	dbPath    string
	token     string
	reports   string
	maxUpload int64
	rateLimit int
	// Field-study dashboard (see docs/user-study-dashboard.md): a separate
	// admin token for the dashboard, and switches for which public study
	// endpoints this deployment serves.
	adminToken string
	withStudy  bool
	withSurvey bool
}

// reportRow is one stored user report: the description, category,
// automatic context, and the screenshot's on-disk path (or empty when
// the report carried none).
type reportRow struct {
	id          int64
	receivedAt  int64
	description string
	category    string
	context     string
	screenshot  string
}

// telemetryRow is one stored event: the aggregated counter or raw
// event exactly as the client's batch carried it.
type telemetryRow struct {
	id     int64
	ts     int64
	metric string
	value  float64
	attrs  string
}

type server struct {
	db      *sql.DB
	token   string
	reports string // the directory screenshots land in
	maxUp   int64
	// Study (field-study dashboard ticket):
	adminToken  string // ADMIN_TOKEN; empty disables the dashboard
	limiter     *rateLimiter
	studyEvents bool // serve POST /v1/study/events
	studySurvey bool // serve GET/POST /survey
}

// adminSecret derives the session-signing secret from the admin token.
func (s *server) adminSecret() []byte {
	return adminSecretFromToken(s.adminToken)
}

// routes wires every endpoint onto the mux, gated by the deployment flags:
// telemetry/report are always on, the study endpoints and the admin
// dashboard only when configured. This is the exact wiring tests exercise.
func (s *server) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/telemetry", func(w http.ResponseWriter, r *http.Request) {
		s.withCORS(s.auth(s.limiter.wrap(s.handleTelemetry))).ServeHTTP(w, r)
	})
	mux.HandleFunc("OPTIONS /v1/telemetry", s.withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})))
	mux.HandleFunc("POST /v1/report", func(w http.ResponseWriter, r *http.Request) {
		s.withCORS(s.auth(s.limiter.wrap(s.handleReport))).ServeHTTP(w, r)
	})
	mux.HandleFunc("OPTIONS /v1/report", s.withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})))
	mux.HandleFunc("GET /v1/reports", func(w http.ResponseWriter, r *http.Request) {
		s.auth(http.HandlerFunc(s.handleListReports)).ServeHTTP(w, r)
	})
	mux.HandleFunc("OPTIONS /v1/study/events", s.withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})))
	mux.HandleFunc("POST /v1/study/events", func(w http.ResponseWriter, r *http.Request) {
		if !s.studyEvents {
			s.withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "study ingestion disabled (start ingester with -study)", http.StatusNotFound)
			})).ServeHTTP(w, r)
			return
		}
		s.withCORS(s.auth(s.limiter.wrap(s.handleStudyEvents))).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /survey", func(w http.ResponseWriter, r *http.Request) {
		if !s.studySurvey {
			http.Error(w, "survey disabled (start ingester with -survey)", http.StatusNotFound)
			return
		}
		s.limiter.wrap(s.handleSurvey).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /survey", func(w http.ResponseWriter, r *http.Request) {
		if !s.studySurvey {
			http.Error(w, "survey disabled (start ingester with -survey)", http.StatusNotFound)
			return
		}
		s.limiter.wrap(s.handleSurvey).ServeHTTP(w, r)
	})
	if s.adminToken != "" {
		mux.HandleFunc("GET /admin/login", s.handleAdminLogin)
		mux.HandleFunc("POST /admin/login", s.handleAdminLogin)
		mux.HandleFunc("POST /admin/logout", s.handleAdminLogout)
		mux.HandleFunc("GET /admin/{$}", s.requireAdmin(s.handleAdminOverview))
		mux.HandleFunc("GET /admin/events", s.requireAdmin(s.handleAdminEvents))
		mux.HandleFunc("GET /admin/network", s.requireAdmin(s.handleAdminNetwork))
		mux.HandleFunc("GET /admin/network/data", s.requireAdmin(s.handleAdminNetworkData))
		mux.HandleFunc("GET /admin/cohort", s.requireAdmin(s.handleAdminCohort))
		mux.HandleFunc("GET /admin/cohort/data", s.requireAdmin(s.handleAdminCohortData))
		mux.HandleFunc("GET /admin/content", s.requireAdmin(s.handleAdminContent))
		mux.HandleFunc("GET /admin/content/data", s.requireAdmin(s.handleAdminContentData))
		mux.HandleFunc("GET /admin/reports", s.requireAdmin(s.handleAdminReports))
		mux.HandleFunc("GET /admin/surveys", s.requireAdmin(s.handleAdminSurveys))
		mux.HandleFunc("GET /admin/participant/{id}", s.requireAdmin(s.handleAdminParticipant))
		mux.HandleFunc("GET /admin/export/{id}", s.requireAdmin(s.handleAdminExport))
		mux.HandleFunc("GET /admin/reports/{id}", s.requireAdmin(s.handleAdminReportImage))
		mux.HandleFunc("POST /admin/delete/{id}", s.requireAdmin(s.handleAdminDelete))
	}
}

// withCORS lets browser study builds POST from another local origin. The
// allowlisted response carries no credentials or content worth reading, so
// `*` remains safe as in hyfcollect. Preflight happens before bearer auth so
// an unauthenticated browser can learn only that the endpoint exists.
func (s *server) withCORS(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") == "" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Add("Vary", "Origin")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	}
}

// handler builds the production route table without a global bearer gate.
// Ingestion/report endpoints apply s.auth individually in routes; the public
// survey and admin session login must remain reachable without INGEST_TOKEN.
func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	return mux
}

func main() {
	cfg := config{}
	flag.StringVar(&cfg.addr, "addr", ":8787", "listen address")
	flag.StringVar(&cfg.dbPath, "db", "ingest.db", "sqlite database path")
	flag.StringVar(&cfg.token, "token", "", "bearer token; empty disables auth")
	flag.StringVar(&cfg.reports, "reports", "reports", "screenshot storage directory")
	flag.Int64Var(&cfg.maxUpload, "max-upload", 8<<20, "max request body bytes (8 MiB default)")
	flag.IntVar(&cfg.rateLimit, "rate-limit", 60, "requests per source address per minute (positive integer)")
	// Field-study dashboard (docs/user-study-dashboard.md).
	flag.StringVar(&cfg.adminToken, "admin-token", os.Getenv("ADMIN_TOKEN"),
		"admin dashboard token (or ADMIN_TOKEN); empty disables the dashboard")
	flag.BoolVar(&cfg.withStudy, "study", os.Getenv("STUDY_EVENTS") != "",
		"serve the study ingestion endpoint POST /v1/study/events")
	flag.BoolVar(&cfg.withSurvey, "survey", os.Getenv("STUDY_SURVEY") != "",
		"serve the public survey page /survey")
	flag.Parse()
	if cfg.rateLimit < 1 {
		log.Fatal("ingester: -rate-limit must be positive")
	}

	if err := os.MkdirAll(cfg.reports, 0o755); err != nil {
		log.Fatalf("ingester: report dir: %v", err)
	}
	db, err := sql.Open("sqlite3", cfg.dbPath)
	if err != nil {
		log.Fatalf("ingester: open db: %v", err)
	}
	if _, err := db.Exec(schema); err != nil {
		log.Fatalf("ingester: schema: %v", err)
	}
	if _, err := db.Exec(studySchema); err != nil {
		log.Fatalf("ingester: study schema: %v", err)
	}
	limiter := newRateLimiter(cfg.rateLimit, time.Minute)
	s := &server{
		db: db, token: cfg.token, reports: cfg.reports, maxUp: cfg.maxUpload,
		adminToken: cfg.adminToken, limiter: limiter,
		studyEvents: cfg.withStudy, studySurvey: cfg.withSurvey,
	}

	mux := http.NewServeMux()
	s.routes(mux)

	srv := &http.Server{
		Addr:              cfg.addr,
		Handler:           s.handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("ingester listening on %s (db %s, token %s)",
		cfg.addr, cfg.dbPath, map[bool]string{true: "required", false: "disabled"}[cfg.token != ""])
	log.Fatal(srv.ListenAndServe())
}

const schema = `
CREATE TABLE IF NOT EXISTS telemetry_events (
	id     INTEGER PRIMARY KEY AUTOINCREMENT,
	ts     INTEGER NOT NULL,
	metric TEXT NOT NULL,
	value  REAL NOT NULL,
	attrs  TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_telemetry_metric_ts
	ON telemetry_events(metric, ts DESC);
CREATE TABLE IF NOT EXISTS reports (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	received_at INTEGER NOT NULL,
	description TEXT NOT NULL,
	category    TEXT NOT NULL,
	context     TEXT NOT NULL DEFAULT '{}',
	screenshot  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_reports_received
	ON reports(received_at DESC);
`

// auth wraps every handler with the optional bearer check.
func (s *server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.token != "" && r.Header.Get("Authorization") != "Bearer "+s.token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleTelemetry appends one NDJSON batch: one JSON object per line,
// the client's own TelemetryEvent wire shape (v, ts, installId, kind,
// module, op, result, latencyMs, rows, diagKind, message, detail).
// The server normalizes each line into (ts, metric, value, attrs):
// metric names the event (kind, or kind.module.op when the kind
// carries a module), value is its latency or row count or 1, attrs
// keeps the whole line verbatim. No server-side interpretation beyond
// that naming.
func (s *server) handleTelemetry(w http.ResponseWriter, r *http.Request) {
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
	stmt, err := tx.Prepare(
		`INSERT INTO telemetry_events (ts, metric, value, attrs) VALUES (?, ?, ?, ?)`)
	if err != nil {
		http.Error(w, "prepare", http.StatusInternalServerError)
		return
	}
	defer stmt.Close()
	stored := 0
	for _, line := range lines {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var evt struct {
			Ts        string `json:"ts"`
			InstallID string `json:"installId"`
			Kind      string `json:"kind"`
			Module    string `json:"module"`
			Op        string `json:"op"`
			Result    string `json:"result"`
			LatencyMs *int64 `json:"latencyMs"`
			Rows      *int64 `json:"rows"`
			DiagKind  string `json:"diagKind"`
		}
		if err := json.Unmarshal(line, &evt); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		ts, tsErr := time.Parse(time.RFC3339, evt.Ts)
		var tsVal int64
		if tsErr != nil {
			tsVal = time.Now().Unix()
		} else {
			tsVal = ts.Unix()
		}
		metric := evt.Kind
		if metric == "" {
			metric = "unknown"
		}
		if evt.Module != "" {
			metric += "." + evt.Module
		}
		if evt.Op != "" {
			metric += "." + evt.Op
		}
		value := float64(1)
		switch {
		case evt.LatencyMs != nil:
			value = float64(*evt.LatencyMs)
		case evt.Rows != nil:
			value = float64(*evt.Rows)
		}
		if _, err := stmt.ExecContext(r.Context(), tsVal, metric, value, string(line)); err != nil {
			http.Error(w, "insert", http.StatusInternalServerError)
			return
		}
		stored++
	}
	if stored == 0 {
		http.Error(w, "empty batch", http.StatusBadRequest)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "commit", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int{"stored": stored})
}

// handleReport stores one user report. Multipart: description,
// category, context (JSON text), screenshot (optional PNG). The
// screenshot lands on disk under the reports directory; the row
// carries its path. The description is required — an empty report
// tells the owner nothing.
func (s *server) handleReport(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(s.maxUp); err != nil {
		http.Error(w, "bad multipart", http.StatusBadRequest)
		return
	}
	description := r.FormValue("description")
	category := r.FormValue("category")
	context := r.FormValue("context")
	if description == "" {
		http.Error(w, "description required", http.StatusBadRequest)
		return
	}
	if category == "" {
		category = "other"
	}
	if context == "" {
		context = "{}"
	}
	screenshot := ""
	if file, header, err := r.FormFile("screenshot"); err == nil {
		defer file.Close()
		stored := fmt.Sprintf("%s/%d-%s", s.reports, time.Now().Unix(), header.Filename)
		out, err := os.Create(stored)
		if err != nil {
			http.Error(w, "store screenshot", http.StatusInternalServerError)
			return
		}
		defer out.Close()
		if _, err := io.Copy(out, io.LimitReader(file, s.maxUp)); err != nil {
			os.Remove(stored)
			http.Error(w, "save screenshot", http.StatusInternalServerError)
			return
		}
		screenshot = stored
	}
	res, err := s.db.ExecContext(r.Context(),
		`INSERT INTO reports (received_at, description, category, context, screenshot)
		 VALUES (?, ?, ?, ?, ?)`,
		time.Now().Unix(), description, category, context, screenshot)
	if err != nil {
		http.Error(w, "insert", http.StatusInternalServerError)
		return
	}
	id, _ := res.LastInsertId()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": id})
}

// handleListReports returns the stored reports, newest first — the
// owner's review read.
func (s *server) handleListReports(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, received_at, description, category, context, screenshot
		 FROM reports ORDER BY received_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		http.Error(w, "query", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := []reportRow{}
	for rows.Next() {
		var row reportRow
		if err := rows.Scan(&row.id, &row.receivedAt, &row.description,
			&row.category, &row.context, &row.screenshot); err != nil {
			http.Error(w, "scan", http.StatusInternalServerError)
			return
		}
		out = append(out, row)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// keep the sql import referenced when only the schema string needs it.
var _ = sql.Open
