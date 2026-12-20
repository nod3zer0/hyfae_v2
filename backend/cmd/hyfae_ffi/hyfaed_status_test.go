package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v3sharing "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sharing"
)

func TestRunHyfaedStatusLoopEmitsThenCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	err := runHyfaedStatusLoop(ctx, true, time.Millisecond, func() error {
		calls++
		if calls == 2 {
			cancel()
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Fatalf("watch loop calls=%d err=%v", calls, err)
	}
	calls = 0
	if err := runHyfaedStatusLoop(context.Background(), false, time.Second, func() error { calls++; return nil }); err != nil || calls != 1 {
		t.Fatalf("one-shot loop calls=%d err=%v", calls, err)
	}
}

func TestPrintHyfaedStatusIncludesPlanesAndUnknownMeasurements(t *testing.T) {
	var out bytes.Buffer
	err := printHyfaedStatus(&out, v3sharing.AvailabilitySnapshot{
		FamilyID: "family", SelfPubkey: "device", Posture: "full",
		UsedBytes: -1, DailyCapBytes: -1,
		Events:   v3sharing.PlaneStatus{Plane: "events", State: "degraded"},
		Media:    v3sharing.PlaneStatus{Plane: "media", State: "serving"},
		Coverage: v3sharing.Coverage{Completeness: "discovered", TargetEvents: -1},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{"Family: family", "Events: degraded", "Media: serving", "Usage: unknown / unknown bytes", "held / unknown target"} {
		if !strings.Contains(out.String(), wanted) {
			t.Errorf("status output missing %q:\n%s", wanted, out.String())
		}
	}
}

func TestRunHyfaedStatusJSON(t *testing.T) {
	master, device, spec := availabilityFixture(t, false)
	configJSON := availabilityConfig(t, device, spec)
	var config engineConfigSpec
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		t.Fatal(err)
	}
	config.DisableBootstrapRelays = true
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, marshalStatic(config), 0o600); err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	runErr := runHyfaedStatus([]string{"-config", path, "-json"})
	_ = writer.Close()
	os.Stdout = original
	output, readErr := io.ReadAll(reader)
	_ = reader.Close()
	if runErr != nil {
		t.Fatalf("runHyfaedStatus: %v\n%s", runErr, output)
	}
	if readErr != nil {
		t.Fatal(readErr)
	}
	var snapshot v3sharing.AvailabilitySnapshot
	if err := json.Unmarshal(output, &snapshot); err != nil {
		t.Fatalf("status output is not one JSON document: %v\n%s", err, output)
	}
	if snapshot.FamilyID != master.Signer.Pubkey() || snapshot.RosterVersion != 1 || len(snapshot.Devices) != 1 {
		t.Fatalf("status JSON = %+v", snapshot)
	}
}
