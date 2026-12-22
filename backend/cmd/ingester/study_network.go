package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"
)

type studyNetworkParticipant struct {
	InstallID   string `json:"installId"`
	Name        string `json:"name"`
	LastTS      int64  `json:"lastTs"`
	People      int    `json:"people"`
	Relays      int    `json:"relays"`
	Follows     int    `json:"follows"`
	Issues      int64  `json:"issues"`
	HasSnapshot bool   `json:"hasSnapshot"`
	HealthTS    int64  `json:"healthTs"`
	Connected   int    `json:"connected"`
}

type studyNetworkHistoryPoint struct {
	TS      int64 `json:"ts"`
	People  int   `json:"people"`
	Relays  int   `json:"relays"`
	Follows int   `json:"follows"`
}

type studyNetworkIssue struct {
	TS       int64  `json:"ts"`
	Kind     string `json:"kind"`
	Screen   string `json:"screen"`
	Module   string `json:"module"`
	Op       string `json:"op"`
	Result   string `json:"result"`
	DiagKind string `json:"diagKind"`
	Message  string `json:"message"`
	Detail   string `json:"detail"`
}

type studyNetworkReport struct {
	ID          int64  `json:"id"`
	TS          int64  `json:"ts"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Screen      string `json:"screen"`
	Screenshot  string `json:"screenshot,omitempty"`
}

type studyNetworkData struct {
	GeneratedAt  int64                      `json:"generatedAt"`
	Selected     string                     `json:"selected"`
	Participants []studyNetworkParticipant  `json:"participants"`
	SnapshotTS   int64                      `json:"snapshotTs"`
	Snapshot     json.RawMessage            `json:"snapshot"`
	HealthTS     int64                      `json:"healthTs"`
	Health       json.RawMessage            `json:"health"`
	History      []studyNetworkHistoryPoint `json:"history"`
	Issues       []studyNetworkIssue        `json:"issues"`
	Reports      []studyNetworkReport       `json:"reports"`
}

func (s *server) handleAdminNetwork(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, "admin_network.html", nil)
}

func (s *server) handleAdminNetworkData(w http.ResponseWriter, r *http.Request) {
	selected := r.URL.Query().Get("installId")
	if selected != "" && !validInstallID.MatchString(selected) {
		http.Error(w, "invalid install id", http.StatusBadRequest)
		return
	}
	data := studyNetworkData{
		GeneratedAt:  time.Now().Unix(),
		Participants: []studyNetworkParticipant{},
		Snapshot:     json.RawMessage(`{"people":[],"follows":[],"relays":[]}`),
		Health:       json.RawMessage(`{"relays":[],"wantedIds":0,"inFlightFetches":0}`),
		History:      []studyNetworkHistoryPoint{},
		Issues:       []studyNetworkIssue{},
		Reports:      []studyNetworkReport{},
	}
	participants, err := s.networkParticipants(r)
	if err != nil {
		http.Error(w, "participants", http.StatusInternalServerError)
		return
	}
	data.Participants = participants
	if selected == "" {
		for _, participant := range participants {
			if selected == "" || participant.HasSnapshot {
				selected = participant.InstallID
			}
			if participant.HasSnapshot {
				break
			}
		}
	}
	data.Selected = selected
	if selected != "" {
		if err := s.loadNetworkParticipant(r, selected, &data); err != nil {
			http.Error(w, "network snapshot", http.StatusInternalServerError)
			return
		}
	}
	if err := s.loadNetworkReports(r, &data); err != nil {
		http.Error(w, "network reports", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func (s *server) networkParticipants(r *http.Request) ([]studyNetworkParticipant, error) {
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT install_id, MAX(ts) FROM study_events GROUP BY install_id`)
	if err != nil {
		return nil, err
	}
	byID := map[string]*studyNetworkParticipant{}
	for rows.Next() {
		var id string
		var lastTS int64
		if err := rows.Scan(&id, &lastTS); err != nil {
			rows.Close()
			return nil, err
		}
		byID[id] = &studyNetworkParticipant{InstallID: id, LastTS: lastTS}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	rows, err = s.db.QueryContext(r.Context(),
		`SELECT install_id, people_count, relay_count, follow_count
		 FROM study_graph_snapshots
		 WHERE id IN (SELECT MAX(id) FROM study_graph_snapshots GROUP BY install_id)`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var people, relays, follows int
		if err := rows.Scan(&id, &people, &relays, &follows); err != nil {
			rows.Close()
			return nil, err
		}
		participant := byID[id]
		if participant == nil {
			participant = &studyNetworkParticipant{InstallID: id}
			byID[id] = participant
		}
		participant.People = people
		participant.Relays = relays
		participant.Follows = follows
		participant.HasSnapshot = true
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	rows, err = s.db.QueryContext(r.Context(),
		`SELECT install_id, ts, connected_count FROM study_health_snapshots
		 WHERE id IN (SELECT MAX(id) FROM study_health_snapshots GROUP BY install_id)`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var healthTS int64
		var connected int
		if err := rows.Scan(&id, &healthTS, &connected); err != nil {
			rows.Close()
			return nil, err
		}
		if participant := byID[id]; participant != nil {
			participant.HealthTS = healthTS
			participant.Connected = connected
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	rows, err = s.db.QueryContext(r.Context(),
		`SELECT install_id, COUNT(*) FROM study_events
		 WHERE kind = 'diag' OR (kind = 'op' AND result != '' AND result != 'ok')
		 GROUP BY install_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var count int64
		if err := rows.Scan(&id, &count); err != nil {
			rows.Close()
			return nil, err
		}
		if participant := byID[id]; participant != nil {
			participant.Issues = count
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	names, err := s.cohortParticipantNames(r.Context())
	if err != nil {
		return nil, err
	}
	out := make([]studyNetworkParticipant, 0, len(byID))
	for _, participant := range byID {
		participant.Name = names[participant.InstallID]
		out = append(out, *participant)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastTS != out[j].LastTS {
			return out[i].LastTS > out[j].LastTS
		}
		return out[i].InstallID < out[j].InstallID
	})
	return out, nil
}

func (s *server) loadNetworkParticipant(r *http.Request, id string, data *studyNetworkData) error {
	var payload string
	err := s.db.QueryRowContext(r.Context(),
		`SELECT ts, payload FROM study_graph_snapshots
		 WHERE install_id = ? ORDER BY id DESC LIMIT 1`, id).Scan(&data.SnapshotTS, &payload)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil {
		data.Snapshot = json.RawMessage(payload)
	}

	var healthPayload string
	err = s.db.QueryRowContext(r.Context(),
		`SELECT ts, payload FROM study_health_snapshots
		 WHERE install_id = ? ORDER BY id DESC LIMIT 1`, id).Scan(&data.HealthTS, &healthPayload)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil {
		data.Health = json.RawMessage(healthPayload)
	}

	rows, err := s.db.QueryContext(r.Context(),
		`SELECT ts, people_count, relay_count, follow_count
		 FROM study_graph_snapshots WHERE install_id = ?
		 ORDER BY id DESC LIMIT 100`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var point studyNetworkHistoryPoint
		if err := rows.Scan(&point.TS, &point.People, &point.Relays, &point.Follows); err != nil {
			rows.Close()
			return err
		}
		data.History = append(data.History, point)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	sort.Slice(data.History, func(i, j int) bool { return data.History[i].TS < data.History[j].TS })

	rows, err = s.db.QueryContext(r.Context(),
		`SELECT ts, kind, screen, module, op, result, diag_kind, message, detail
		 FROM study_events WHERE install_id = ?
		   AND (kind = 'diag' OR (kind = 'op' AND result != '' AND result != 'ok'))
		 ORDER BY id DESC LIMIT 50`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var issue studyNetworkIssue
		if err := rows.Scan(&issue.TS, &issue.Kind, &issue.Screen, &issue.Module,
			&issue.Op, &issue.Result, &issue.DiagKind, &issue.Message, &issue.Detail); err != nil {
			rows.Close()
			return err
		}
		data.Issues = append(data.Issues, issue)
	}
	return rows.Close()
}

func (s *server) loadNetworkReports(r *http.Request, data *studyNetworkData) error {
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, received_at, category, description, context, screenshot
		 FROM reports ORDER BY id DESC LIMIT 20`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var report studyNetworkReport
		var contextJSON, screenshot string
		if err := rows.Scan(&report.ID, &report.TS, &report.Category, &report.Description, &contextJSON, &screenshot); err != nil {
			rows.Close()
			return err
		}
		var context struct {
			Screen string `json:"screen"`
		}
		_ = json.Unmarshal([]byte(contextJSON), &context)
		report.Screen = context.Screen
		if screenshot != "" {
			report.Screenshot = fmt.Sprintf("/admin/reports/%d", report.ID)
		}
		data.Reports = append(data.Reports, report)
	}
	return rows.Close()
}
