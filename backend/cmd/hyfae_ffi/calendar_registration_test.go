package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
)

func TestCalendarCreateThroughProductionEngine(t *testing.T) {
	t.Cleanup(func() { blobfile.SetTempBase(os.TempDir()) })
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 731,
		Module:    "calendar",
		Operation: "create",
		Type:      "query",
		Payload: json.RawMessage(mustJSON(t, calendar.CreateRequest{
			D: "production-registration", Title: "Registration concert",
			Description: "created through the real app engine",
			PlaceTag:    "prague", Start: time.Now().Add(24 * time.Hour).Unix(),
		})),
	}
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	EnqueueRequest(string(payload))
	evt := waitForRequest(t, ch, req.RequestID, 5*time.Second)
	if evt.Type != "result" {
		t.Fatalf("calendar.create through the production engine returned %s: %s", evt.Type, evt.Payload)
	}
}
