package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// studyNetworkHealth is deliberately separate from graph growth. Connection
// and latency changes are operational evidence, not social-graph mutations.
type studyNetworkHealth struct {
	Relays          []studyNetworkRelay `json:"relays"`
	WantedIDs       int                 `json:"wantedIds"`
	InFlightFetches int                 `json:"inFlightFetches"`
	RelaysTruncated int                 `json:"relaysTruncated"`
}

type studyNetworkRelay struct {
	ID            string  `json:"id"`
	Host          string  `json:"host"`
	Self          bool    `json:"self"`
	Connected     bool    `json:"connected"`
	Alive         bool    `json:"alive"`
	UserDisabled  bool    `json:"userDisabled"`
	Subscriptions int     `json:"subscriptions"`
	LatencyMS     int     `json:"latencyMs"`
	Usefulness    float64 `json:"usefulness"`
	Degraded      bool    `json:"degraded"`
	Temporary     bool    `json:"temporary"`
	Congested     bool    `json:"congested"`
	WipedForMe    bool    `json:"wipedForMe"`
	ErrorKind     string  `json:"errorKind"`
	LastAttemptTS int64   `json:"lastAttemptTs"`
	LastSuccessTS int64   `json:"lastSuccessTs"`
	LastPublishTS int64   `json:"lastPublishTs"`
}

var studyNetworkErrorKinds = map[string]bool{
	"read_only": true, "rate_limited": true, "unauthorized": true,
	"tls": true, "dns": true, "timeout": true, "connection_lost": true,
	"network_error": true,
}

func normalizeStudyNetworkHealth(in *studyNetworkHealth) (*studyNetworkHealth, error) {
	if in == nil {
		return nil, fmt.Errorf("health payload required")
	}
	out := &studyNetworkHealth{
		Relays:          []studyNetworkRelay{},
		WantedIDs:       clampStudyCount(in.WantedIDs),
		InFlightFetches: clampStudyCount(in.InFlightFetches),
		RelaysTruncated: clampStudyCount(in.RelaysTruncated),
	}
	seen := map[string]bool{}
	for _, relay := range in.Relays {
		if len(out.Relays) == 100 {
			out.RelaysTruncated = clampStudyCount(out.RelaysTruncated + 1)
			continue
		}
		if !studyRelayAlias.MatchString(relay.ID) || seen[relay.ID] {
			return nil, fmt.Errorf("invalid or duplicate health relay alias")
		}
		clean := relay
		clean.Host = sanitizeStudyRelayHost(clean.Host)
		if clean.Host == "" {
			continue
		}
		clean.Subscriptions = clampStudyCount(clean.Subscriptions)
		clean.LatencyMS = clampStudyCount(clean.LatencyMS)
		clean.Usefulness = clampFloat(clean.Usefulness, 0, 1000000)
		if !studyNetworkErrorKinds[clean.ErrorKind] {
			clean.ErrorKind = ""
			if relay.ErrorKind != "" {
				clean.ErrorKind = "network_error"
			}
		}
		clean.LastAttemptTS = clampStudyTimestamp(clean.LastAttemptTS)
		clean.LastSuccessTS = clampStudyTimestamp(clean.LastSuccessTS)
		clean.LastPublishTS = clampStudyTimestamp(clean.LastPublishTS)
		out.Relays = append(out.Relays, clean)
		seen[clean.ID] = true
	}
	return out, nil
}

func clampStudyTimestamp(ts int64) int64 {
	if ts < 0 {
		return 0
	}
	return ts
}

func storeStudyNetworkHealth(ctx context.Context, tx *sql.Tx, installID string, ts int64, health *studyNetworkHealth) error {
	payload, err := json.Marshal(health)
	if err != nil {
		return err
	}
	connected := 0
	for _, relay := range health.Relays {
		if relay.Connected {
			connected++
		}
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO study_health_snapshots
		   (ts, install_id, payload, relay_count, connected_count)
		 VALUES (?, ?, ?, ?, ?)`,
		ts, installID, string(payload), len(health.Relays), connected)
	return err
}
