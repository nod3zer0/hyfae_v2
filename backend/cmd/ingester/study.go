package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Study schema (the field-study dashboard ticket). Separate tables: the
// pre-existing telemetry_events/reports shape stays untouched, and the study
// carries its own allowlisted columns so the attrs blob never becomes the
// query surface.
// ---------------------------------------------------------------------------

const studySchema = `
CREATE TABLE IF NOT EXISTS study_events (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	ts        INTEGER NOT NULL,
	install_id TEXT NOT NULL,
	kind      TEXT NOT NULL DEFAULT '',
	screen    TEXT NOT NULL DEFAULT '',
	module    TEXT NOT NULL DEFAULT '',
	op        TEXT NOT NULL DEFAULT '',
	result    TEXT NOT NULL DEFAULT '',
	latency_ms INTEGER,
	rows      INTEGER,
	diag_kind TEXT NOT NULL DEFAULT '',
	message   TEXT NOT NULL DEFAULT '',
	detail    TEXT NOT NULL DEFAULT '',
	build     TEXT NOT NULL DEFAULT '',
	tier      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_study_events_install_ts
	ON study_events(install_id, ts);
CREATE INDEX IF NOT EXISTS idx_study_events_ts
	ON study_events(ts);
CREATE INDEX IF NOT EXISTS idx_study_events_kind_result
	ON study_events(kind, result);

CREATE TABLE IF NOT EXISTS study_surveys (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	install_id  TEXT NOT NULL UNIQUE,
	submitted_at INTEGER NOT NULL,
	ease        INTEGER NOT NULL,
	confidence  INTEGER NOT NULL,
	agreement   TEXT NOT NULL,
	moderation  TEXT NOT NULL,
	nostr_exp   TEXT NOT NULL,
	hardest     TEXT NOT NULL,
	comment     TEXT NOT NULL DEFAULT '',
	followup    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_study_surveys_submitted
	ON study_surveys(submitted_at);

CREATE TABLE IF NOT EXISTS study_graph_snapshots (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	ts          INTEGER NOT NULL,
	install_id  TEXT NOT NULL,
	payload     TEXT NOT NULL,
	people_count INTEGER NOT NULL,
	relay_count INTEGER NOT NULL,
	follow_count INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_study_graph_install_id
	ON study_graph_snapshots(install_id, id);
CREATE INDEX IF NOT EXISTS idx_study_graph_ts
	ON study_graph_snapshots(ts);

CREATE TABLE IF NOT EXISTS study_health_snapshots (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	ts          INTEGER NOT NULL,
	install_id  TEXT NOT NULL,
	payload     TEXT NOT NULL,
	relay_count INTEGER NOT NULL,
	connected_count INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_study_health_install_id
	ON study_health_snapshots(install_id, id);
CREATE INDEX IF NOT EXISTS idx_study_health_ts
	ON study_health_snapshots(ts);

CREATE TABLE IF NOT EXISTS study_cohort_snapshots (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	ts          INTEGER NOT NULL,
	install_id  TEXT NOT NULL,
	payload     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_study_cohort_install_id
	ON study_cohort_snapshots(install_id, id);
CREATE INDEX IF NOT EXISTS idx_study_cohort_ts
	ON study_cohort_snapshots(ts);
`

// studyEventLine is the server allowlist of one telemetry line. Unknown
// fields are dropped here before anything reaches SQLite, mirroring
// hyfcollect's knownFields - the ingester's DB is the study's storage of
// record, so it applies the same posture as the write-ahead log collector.
type studyEventLine struct {
	Ts        string               `json:"ts"`
	InstallID string               `json:"installId"`
	Kind      string               `json:"kind"`
	Screen    string               `json:"screen"`
	Module    string               `json:"module"`
	Op        string               `json:"op"`
	Result    string               `json:"result"`
	LatencyMs *int64               `json:"latencyMs"`
	Rows      *int64               `json:"rows"`
	DiagKind  string               `json:"diagKind"`
	Message   string               `json:"message"`
	Detail    string               `json:"detail"`
	Build     string               `json:"build"`
	Tier      string               `json:"tier"`
	Graph     *studyGraphSnapshot  `json:"graph"`
	Health    *studyNetworkHealth  `json:"health"`
	Cohort    *studyCohortSnapshot `json:"cohort"`
}

// ---------------------------------------------------------------------------
// Limits and vocabularies
// ---------------------------------------------------------------------------

const (
	textCap = 400 // same cap as the client's diag message/detail cap

	maxInstallIDLen = 64
	maxTierLen      = 16
	maxBuildLen     = 64

	maxEventsBatch = 2000  // events per POST /v1/study/events batch
	maxSurveyBody  = 16384 // bytes for one survey POST

	studyCookieName = "hyfae_study_admin"
	sessionMaxAge   = 12 * time.Hour
)

// survey vocabularies - the spec's fixed field sets.
var (
	easeChoices = []string{"1", "2", "3", "4", "5"}
	confChoices = easeChoices
	ynuChoices  = []string{"yes", "no", "unsure"}
	expChoices  = []string{"none", "some", "regular", "developer"}
	hardChoices = []string{"none", "onboarding", "tags", "posting", "rating",
		"moderation", "media", "settings", "other"}
)

// validInstallID is the exact shape the client mints: 32 lowercase hex chars
// (16 random bytes). A pubkey is 63 chars of base32 - never matches, so the
// study ID can never be a pubkey by construction.
var validInstallID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// tierChoices is the closed set the dashboard breaks down by; anything else
// is stored as "other" so a curious client cannot spray arbitrary strings
// into the aggregate tables.
var tierChoices = map[string]bool{
	"web": true, "android": true, "ios": true,
	"linux": true, "macos": true, "windows": true, "fuchsia": true,
}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

// capText clamps a dynamic string to the fixed cap and strips control
// characters (which would otherwise smuggle newlines into CSV cells).
func capText(s string) string {
	if len(s) > textCap {
		s = s[:textCap]
	}
	if strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 }) {
		s = strings.Map(func(r rune) rune {
			if r < 0x20 {
				return -1
			}
			return r
		}, s)
	}
	return s
}

// sanitizeToken trims and caps an allowlisted word-shaped field (kind,
// module, op, result, screen, diagKind). A broken client cannot turn these
// into injection surface in the dashboard: they are bounded, and templates
// escape them on render.
func sanitizeToken(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

// sanitizeTier clamps to the closed tier vocabulary; unknown values fall to
// "other" rather than being stored verbatim.
func sanitizeTier(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if tierChoices[s] {
		return s
	}
	return "other"
}

// ---------------------------------------------------------------------------
// Survey validation
// ---------------------------------------------------------------------------

// savedSurvey returns the participant's prior answers for the public update
// form. A missing row answers nil so a first-time visit starts blank.
func (s *server) savedSurvey(installID string) *surveySubmission {
	var sub surveySubmission
	err := s.db.QueryRow(
		`SELECT ease, confidence, agreement, moderation, nostr_exp, hardest,
		        comment, followup
		 FROM study_surveys WHERE install_id = ?`, installID).
		Scan(&sub.Ease, &sub.Confidence, &sub.Agreement, &sub.Moderation,
			&sub.NostrExp, &sub.Hardest, &sub.Comment, &sub.Followup)
	if err != nil {
		return nil
	}
	sub.Consent = true
	return &sub
}

// surveySubmission is one parsed survey form. The fixed fields are required;
// the comment is optional; the follow-up is chosen deterministically from
// the participant's event history, not from anything the form says.
type surveySubmission struct {
	InstallID  string
	Ease       int
	Confidence int
	Agreement  string
	Moderation string
	NostrExp   string
	Hardest    string
	Comment    string
	Followup   string
	Consent    bool
}

// parseSurvey validates a form-encoded survey against the spec's fixed
// vocabulary. It returns the parsed values plus the first missing/invalid
// field name for the re-rendered form error.
func parseSurvey(form url.Values) (surveySubmission, string) {
	sub := surveySubmission{}
	missing := ""

	need := func(name, value string, choices []string) string {
		if missing != "" {
			return ""
		}
		if value == "" {
			return name
		}
		for _, c := range choices {
			if c == value {
				return ""
			}
		}
		return name
	}

	easeStr := strings.TrimSpace(form.Get("ease"))
	missing = need("ease", easeStr, easeChoices)
	confStr := strings.TrimSpace(form.Get("confidence"))
	missing = firstNonEmpty(missing, need("confidence", confStr, confChoices))
	agreeStr := strings.TrimSpace(form.Get("agreement"))
	missing = firstNonEmpty(missing, need("agreement", agreeStr, ynuChoices))
	modStr := strings.TrimSpace(form.Get("moderation"))
	missing = firstNonEmpty(missing, need("moderation", modStr, ynuChoices))
	expStr := strings.TrimSpace(form.Get("nostrExp"))
	missing = firstNonEmpty(missing, need("nostrExp", expStr, expChoices))
	hardStr := strings.TrimSpace(form.Get("hardest"))
	missing = firstNonEmpty(missing, need("hardest", hardStr, hardChoices))

	// Consent is a checkbox: present means checked. Without it the survey is
	// not stored - linking answers to the study ID is the whole point of the
	// page, and the spec makes it required.
	if form.Get("consent") != "on" && form.Get("consent") != "true" {
		missing = firstNonEmpty(missing, "consent")
	}

	ease, _ := strconv.Atoi(easeStr)
	conf, _ := strconv.Atoi(confStr)

	sub.Ease = ease
	sub.Confidence = conf
	sub.Agreement = agreeStr
	sub.Moderation = modStr
	sub.NostrExp = expStr
	sub.Hardest = hardStr
	sub.Comment = capText(strings.TrimSpace(form.Get("comment")))
	sub.Followup = capText(strings.TrimSpace(form.Get("followup")))
	sub.Consent = form.Get("consent") == "on" || form.Get("consent") == "true"
	return sub, missing
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ---------------------------------------------------------------------------
// Metrics
// ---------------------------------------------------------------------------

// participantRow is one row of the participants table on the overview.
type participantRow struct {
	InstallID    string
	Events       int64
	FirstTS      int64
	LastTS       int64
	SurveyDone   bool
	SurveyAt     int64
	ErrorCount   int64
	ErrorRate    float64
	AvgLatency   float64
	P95Latency   float64
	TopBuild     string
	TopTier      string
	ErrorEvents  int64
	LatencyCount int64
}

// surveySummary aggregates the survey answers for the dashboard's survey
// section.
type surveySummary struct {
	Completed     int64
	MeanEase      float64
	MeanConf      float64
	AgreeCounts   map[string]int64
	ModCounts     map[string]int64
	ExpCounts     map[string]int64
	HardestCounts map[string]int64
}

// overallMetrics is the dashboard overview's action-level aggregate.
type overallMetrics struct {
	TotalEvents    int64
	TotalSurveys   int64
	Participants   int64
	Actions        int64
	Errors         int64
	ErrorRate      float64
	AvgLatency     float64
	P95Latency     float64
	ByKind         map[string]int64
	ByResult       map[string]int64
	ByModuleOp     map[string]int64
	ByBuild        map[string]int64
	ByTier         map[string]int64
	LatencySamples int64
}

// computeOverall aggregates every action event into the overview's counts.
// Error rate is over op events only (nav events cannot fail).
func computeOverall(rows *sql.Rows, err error) (overallMetrics, error) {
	m := overallMetrics{
		ByKind:     map[string]int64{},
		ByResult:   map[string]int64{},
		ByModuleOp: map[string]int64{},
		ByBuild:    map[string]int64{},
		ByTier:     map[string]int64{},
	}
	if err != nil {
		return m, err
	}
	defer rows.Close()
	var latencies []float64
	for rows.Next() {
		var kind, result, module, op, build, tier string
		var latency sql.NullInt64
		if err := rows.Scan(&kind, &result, &module, &op, &build, &tier, &latency); err != nil {
			return m, err
		}
		m.TotalEvents++
		if kind == "" {
			kind = "(none)"
		}
		m.ByKind[kind]++
		m.ByResult[result]++
		m.ByBuild[buildOrNone(build)]++
		m.ByTier[tierOrNone(tier)]++
		if kind == "op" {
			m.Actions++
			if result != "" && result != "ok" {
				m.Errors++
			}
			key := module + "/" + op
			if module == "" {
				key = "(none)/" + op
			}
			if op == "" {
				key = module + "/(none)"
			}
			m.ByModuleOp[key]++
		}
		if kind == "op" && latency.Valid {
			m.LatencySamples++
			latencies = append(latencies, float64(latency.Int64))
		}
	}
	m.ErrorRate = ratio(m.Errors, m.Actions)
	m.AvgLatency = mean(latencies)
	m.P95Latency = percentile(latencies, 0.95)
	return m, rows.Err()
}

// buildOrNone renders an empty build stamp as "(none)" for display buckets.
func buildOrNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

// tierOrNone renders an empty tier as "(none)".
func tierOrNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

// surveySummaryFor aggregates all stored surveys (or one participant's) into
// the summary the dashboard renders.
func surveySummaryFor(rows *sql.Rows, err error) (surveySummary, error) {
	s := surveySummary{
		AgreeCounts:   map[string]int64{},
		ModCounts:     map[string]int64{},
		ExpCounts:     map[string]int64{},
		HardestCounts: map[string]int64{},
	}
	if err != nil {
		return s, err
	}
	defer rows.Close()
	var eases, confs []float64
	for rows.Next() {
		var ease, conf int
		var agreement, moderation, exp, hardest string
		if err := rows.Scan(&ease, &conf, &agreement, &moderation, &exp, &hardest); err != nil {
			return s, err
		}
		s.Completed++
		eases = append(eases, float64(ease))
		confs = append(confs, float64(conf))
		s.AgreeCounts[agreement]++
		s.ModCounts[moderation]++
		s.ExpCounts[exp]++
		s.HardestCounts[hardest]++
	}
	s.MeanEase = mean(eases)
	s.MeanConf = mean(confs)
	return s, rows.Err()
}

// sortedKeys gives map rendering a stable order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func ratio(n, d int64) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	sort.Float64s(sorted)
	// Nearest-rank: the smallest value covering at least p of the samples.
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	return sorted[idx]
}

// ---------------------------------------------------------------------------
// Admin session cookie (expiring HMAC-signed; raw token never stored)
// ---------------------------------------------------------------------------

// newSessionCookie mints a signed, expiring cookie value:
//
//	base64(expiry) + "." + base64(HMAC(secret, expiry))
//
// The secret is derived from ADMIN_TOKEN, so the cookie is useless without
// it, and the raw token never appears in the cookie.
func newSessionCookieValue(secret []byte, now time.Time) string {
	expiry := now.Add(sessionMaxAge).Unix()
	payload := strconv.FormatInt(expiry, 10)
	mac := hmacSHA256(secret, payload)
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac)
}

// validSession checks the signature and expiry of a cookie value against
// the admin-derived secret.
func validSession(secret []byte, value string, now time.Time) bool {
	payload, sig, ok := strings.Cut(value, ".")
	if !ok {
		return false
	}
	mac, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return false
	}
	want := hmacSHA256(secret, payload)
	if !hmac.Equal(mac, want) {
		return false
	}
	expiry, err := strconv.ParseInt(payload, 10, 64)
	if err != nil {
		return false
	}
	return now.Unix() <= expiry
}

// adminSecretFromToken derives the signing secret from the admin token: the
// token itself never sits in a cookie, and rotating the token invalidates
// sessions.
func adminSecretFromToken(token string) []byte {
	sum := sha256.Sum256([]byte("hyfae-study-admin-session:" + token))
	return sum[:]
}

func hmacSHA256(key []byte, msg string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(msg))
	return mac.Sum(nil)
}

// checkAdminToken is a constant-time comparison for the login form.
func checkAdminToken(presented, real string) bool {
	return subtle.ConstantTimeCompare([]byte(presented), []byte(real)) == 1
}

// ---------------------------------------------------------------------------
// Follow-up question (deterministic per event history)
// ---------------------------------------------------------------------------

// hasFailureEvents answers: did this participant log at least one op event
// with a non-ok result, or any diag event? That is the spec's trigger for
// the error follow-up; otherwise the positive follow-up shows.
func (s *server) hasFailureEvents(installID string) (bool, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM study_events
		 WHERE install_id = ?
		   AND ((kind = 'op' AND result != '' AND result != 'ok')
		        OR kind = 'diag')`,
		installID).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ---------------------------------------------------------------------------
// Deletion
// ---------------------------------------------------------------------------

// deleteParticipant removes every linked record for one install ID inside
// one transaction. Aggregate counts computed afterwards no longer contain
// the ID: the rows are gone, not anonymized, per the spec's "leaves only
// aggregate counts without the ID".
func (s *server) deleteParticipant(installID string) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// Issue reports carry a raw telemetry tail. When that tail names the
	// install, its report and screenshot are linked records too, not an
	// anonymized aggregate that may outlive the deletion request.
	linked := `%"installId":"` + installID + `"%`
	reportRows, err := tx.Query(`SELECT screenshot FROM reports WHERE context LIKE ?`, linked)
	if err != nil {
		return 0, err
	}
	var screenshots []string
	for reportRows.Next() {
		var screenshot string
		if err := reportRows.Scan(&screenshot); err != nil {
			reportRows.Close()
			return 0, err
		}
		if screenshot != "" {
			screenshots = append(screenshots, screenshot)
		}
	}
	if err := reportRows.Close(); err != nil {
		return 0, err
	}

	res, err := tx.Exec(`DELETE FROM study_events WHERE install_id = ?`, installID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if _, err := tx.Exec(`DELETE FROM study_surveys WHERE install_id = ?`, installID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM study_graph_snapshots WHERE install_id = ?`, installID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM study_health_snapshots WHERE install_id = ?`, installID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM study_cohort_snapshots WHERE install_id = ?`, installID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM reports WHERE context LIKE ?`, linked); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	for _, screenshot := range screenshots {
		if err := os.Remove(screenshot); err != nil && !os.IsNotExist(err) {
			return n, err
		}
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// Rate limiting (in-memory, per-IP, no persistence)
// ---------------------------------------------------------------------------

// rateLimiter is a fixed-window per-key counter. Buckets live in memory
// only; the key is derived from the remote address without ever being
// stored or logged anywhere else.
type rateLimiter struct {
	mu        sync.Mutex
	windows   map[string]*rateBucket
	limit     int
	per       time.Duration
	lastSweep time.Time
}

type rateBucket struct {
	count  int
	window time.Time
}

func newRateLimiter(limit int, per time.Duration) *rateLimiter {
	return &rateLimiter{windows: map[string]*rateBucket{}, limit: limit, per: per}
}

// allow records one hit for key and answers whether it is within budget.
// Stale address buckets are swept inline once per window: a public endpoint
// cannot grow process memory indefinitely by varying its source address.
func (rl *rateLimiter) allow(key string, now time.Time) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if rl.lastSweep.IsZero() {
		rl.lastSweep = now
	}
	if now.Sub(rl.lastSweep) >= rl.per {
		rl.sweepLocked(now)
		rl.lastSweep = now
	}
	b, ok := rl.windows[key]
	if !ok || now.Sub(b.window) >= rl.per {
		rl.windows[key] = &rateBucket{count: 1, window: now}
		return true
	}
	b.count++
	return b.count <= rl.limit
}

func (rl *rateLimiter) retryAfter(key string, now time.Time) time.Duration {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	b := rl.windows[key]
	if b == nil || now.Sub(b.window) >= rl.per {
		return 0
	}
	return rl.per - now.Sub(b.window)
}

// wrap turns allow() into handler middleware keyed by the request's remote
// host. The host never leaves memory: it is the map key in this process and
// is not logged, written, or stored anywhere.
func (rl *rateLimiter) wrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		key := remoteHost(r)
		if !rl.allow(key, now) {
			seconds := int(math.Ceil(rl.retryAfter(key, now).Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

func (rl *rateLimiter) sweepLocked(now time.Time) {
	for k, b := range rl.windows {
		if now.Sub(b.window) >= 2*rl.per {
			delete(rl.windows, k)
		}
	}
}

// sweep drops stale buckets so a public host cannot grow the map forever
// (one entry per source address per window).
func (rl *rateLimiter) sweep(now time.Time) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.sweepLocked(now)
}

// ---------------------------------------------------------------------------
// Misc
// ---------------------------------------------------------------------------

// fmtTS renders a unix timestamp as UTC datetime for the dashboard.
func fmtTS(ts int64) string {
	return time.Unix(ts, 0).UTC().Format("2006-01-02 15:04")
}
