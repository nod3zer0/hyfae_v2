package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestStudyHealthIngestionStoresSanitizedOperationalEvidence(t *testing.T) {
	s, mux := newStudyServer(t)
	line := `{"v":1,"ts":"2026-12-21T12:00:00Z","installId":"` + studyID + `","kind":"health","build":"abc+123","tier":"web","health":{"wantedIds":3,"inFlightFetches":2,"relaysTruncated":1,"relays":[{"id":"` + relayA + `","host":"192.168.0.14","self":true,"connected":true,"alive":true,"subscriptions":2,"latencyMs":42,"usefulness":0.75,"degraded":false,"temporary":false,"congested":true,"wipedForMe":false,"errorKind":"timeout","lastAttemptTs":1797806400,"lastSuccessTs":1797806340,"lastPublishTs":1797806280},{"id":"r_dddddddddddd","host":"npub1secret.example","self":false,"connected":false,"alive":false,"errorKind":"raw private error"}]}}` + "\n"
	rec := postStudyEvents(t, mux, line)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"stored":1`) {
		t.Fatalf("health ingest = %d %s", rec.Code, rec.Body.String())
	}

	var payload string
	if err := s.db.QueryRow(`SELECT payload FROM study_health_snapshots WHERE install_id = ?`, studyID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"192.168.0.14", "npub1secret", "raw private error"} {
		if strings.Contains(payload, forbidden) {
			t.Fatalf("health payload retained %q: %s", forbidden, payload)
		}
	}
	var health studyNetworkHealth
	if err := json.Unmarshal([]byte(payload), &health); err != nil {
		t.Fatal(err)
	}
	if len(health.Relays) != 2 || health.Relays[0].Host != "private-ip" || health.Relays[1].Host != "nostr-identity-host" {
		t.Fatalf("sanitized hosts = %+v", health.Relays)
	}
	first := health.Relays[0]
	if !first.Connected || first.ErrorKind != "timeout" || first.LastSuccessTS != 1797806340 || first.LastPublishTS != 1797806280 {
		t.Fatalf("operational evidence = %+v", first)
	}
	if health.Relays[1].ErrorKind != "network_error" || health.WantedIDs != 3 || health.InFlightFetches != 2 || health.RelaysTruncated != 1 {
		t.Fatalf("normalized health = %+v", health)
	}
}

func TestStudyRelayHostSanitization(t *testing.T) {
	cases := map[string]string{
		"relay.example":    "relay.example",
		"127.0.0.1":        "localhost",
		"192.168.0.14":     "private-ip",
		"2001:db8::1":      "ip-literal",
		"npub1abc.example": "nostr-identity-host",
	}
	for input, want := range cases {
		if got := sanitizeStudyRelayHost(input); got != want {
			t.Errorf("sanitizeStudyRelayHost(%q) = %q, want %q", input, got, want)
		}
	}
}
