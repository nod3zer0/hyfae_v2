package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	v3sharing "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sharing"
)

func loadHyfaedConfig(path string) (engineConfigSpec, error) {
	if path == "" {
		return engineConfigSpec{}, fmt.Errorf("hyfaed: -config is required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return engineConfigSpec{}, err
	}
	var config engineConfigSpec
	if err := json.Unmarshal(raw, &config); err != nil {
		return engineConfigSpec{}, fmt.Errorf("hyfaed: decode config: %w", err)
	}
	if config.Password == "" {
		config.Password = os.Getenv("HYFAED_PASSWORD")
	}
	return config, nil
}

// runHyfaedStatus exposes the read-only operator snapshot without running the
// daemon's re-mirror pass. Watch mode emits terminal frames or newline-delimited
// JSON; one-shot JSON is one indented document.
func runHyfaedStatus(args []string) error {
	fs := flag.NewFlagSet("hyfaed status", flag.ContinueOnError)
	configPath := fs.String("config", "", "engine JSON config including availability family and roster")
	watch := fs.Bool("watch", false, "refresh once per second until interrupted")
	jsonOutput := fs.Bool("json", false, "emit JSON instead of text")
	if err := fs.Parse(args); err != nil {
		return err
	}
	config, err := loadHyfaedConfig(*configPath)
	if err != nil {
		return err
	}
	if config.Availability == nil {
		return fmt.Errorf("hyfaed status: availability family and roster are required")
	}
	if err := InitEngine(string(marshalStatic(config))); err != nil {
		return err
	}
	defer ShutdownEngine()
	if netSharing == nil {
		return fmt.Errorf("hyfaed status: sharing module is disabled")
	}
	if err := configureAvailabilityRole(config.Availability); err != nil {
		return err
	}
	printSnapshot := func() error {
		snapshot, err := netSharing.StatusSnapshot(context.Background())
		if err != nil {
			return err
		}
		if *jsonOutput {
			encoder := json.NewEncoder(os.Stdout)
			if !*watch {
				encoder.SetIndent("", "  ")
			}
			return encoder.Encode(snapshot)
		}
		if *watch {
			fmt.Print("\033[H\033[2J")
		}
		return printHyfaedStatus(os.Stdout, snapshot)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runHyfaedStatusLoop(ctx, *watch, time.Second, printSnapshot)
}

func runHyfaedStatusLoop(ctx context.Context, watch bool, interval time.Duration, printSnapshot func() error) error {
	if err := printSnapshot(); err != nil {
		return err
	}
	if !watch {
		return nil
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := printSnapshot(); err != nil {
				return err
			}
		}
	}
}

func printHyfaedStatus(w io.Writer, snapshot v3sharing.AvailabilitySnapshot) error {
	_, err := fmt.Fprintf(w, `Family: %s
Device: %s
Serving: %t  posture=%s  %s
Relays: %d connected / %d known
Usage: %s / %s bytes  serve queue: %d / %d
Events: %s  active=%d  last success=%s
Media: %s  active=%d  last success=%s
Sync: %s  last success=%s
Mirror: %s  pending=%d uploaded=%d failed=%d %s
Coverage (%s): events %d held / %s target; media %d / %d referenced (%d bytes, %d pinned)
Devices: %d enrolled
`,
		snapshot.FamilyID, snapshot.SelfPubkey,
		snapshot.Serving, snapshot.Posture, snapshot.Reason,
		snapshot.ConnectedRelays, snapshot.KnownRelays,
		statusMeasurement(snapshot.UsedBytes), statusMeasurement(snapshot.DailyCapBytes), snapshot.Events.Active+snapshot.Media.Active, snapshot.ServeCapacity,
		snapshot.Events.State, snapshot.Events.Active, statusTime(snapshot.Events.LastSuccessAt),
		snapshot.Media.State, snapshot.Media.Active, statusTime(snapshot.Media.LastSuccessAt),
		snapshot.Sync.State, statusTime(snapshot.Sync.LastSuccessAt),
		snapshot.Mirror.State, snapshot.Mirror.Pending, snapshot.Mirror.Uploaded, snapshot.Mirror.Failed, snapshot.Mirror.LastError,
		snapshot.Coverage.Completeness, snapshot.Coverage.HeldEvents, statusMeasurement(int64(snapshot.Coverage.TargetEvents)),
		snapshot.Coverage.HeldMedia, snapshot.Coverage.ReferencedMedia, snapshot.Coverage.MediaBytes, snapshot.Coverage.PinnedMedia,
		len(snapshot.Devices),
	)
	return err
}

func statusMeasurement(value int64) string {
	if value < 0 {
		return "unknown"
	}
	return strconv.FormatInt(value, 10)
}

func statusTime(unix int64) string {
	if unix <= 0 {
		return "never"
	}
	return time.Unix(unix, 0).UTC().Format(time.RFC3339)
}
