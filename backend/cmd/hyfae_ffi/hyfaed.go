package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	v3sharing "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sharing"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// runHyfaed reuses the ordinary composition root. The executable form of this
// package is the availability daemon; the c-shared form still exports the same
// FFI entry points for Flutter.
func runHyfaed(args []string) error {
	if len(args) > 0 && args[0] == "status" {
		return runHyfaedStatus(args[1:])
	}
	fs := flag.NewFlagSet("hyfaed", flag.ContinueOnError)
	configPath := fs.String("config", "", "engine JSON config including availability family and roster")
	once := fs.Bool("once", false, "configure, optionally export, then shut down")
	printDevice := fs.Bool("print-device-pubkey", false, "print the independent device pubkey and exit")
	enrollmentProof := fs.Bool("enrollment-proof", false, "print device-signed enrollment proof JSON and exit")
	proofFamily := fs.String("family", "", "social family pubkey for enrollment proof")
	proofDeviceID := fs.String("device-id", "home-server", "operator-chosen device label")
	proofVersion := fs.Uint64("roster-version", 1, "next family roster version")
	exportDir := fs.String("export", "", "export signed events and verified media, then exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var config engineConfigSpec
	var err error
	if *enrollmentProof {
		config, err = loadHyfaedEnrollmentConfig(*configPath)
	} else {
		config, err = loadHyfaedConfig(*configPath)
	}
	if err != nil {
		return err
	}
	if *exportDir != "" {
		if config.Availability == nil {
			return fmt.Errorf("hyfaed: export requires an availability family")
		}
		config.Availability.ExportDir = *exportDir
		*once = true
	}
	if *enrollmentProof && (*proofFamily == "" || *proofDeviceID == "" || *proofVersion == 0) {
		return fmt.Errorf("hyfaed: enrollment proof requires -family, -device-id, and -roster-version")
	}
	if config.Availability == nil && !*printDevice && !*enrollmentProof {
		return fmt.Errorf("hyfaed: availability family and roster are required (use -print-device-pubkey or -enrollment-proof for initial enrollment)")
	}
	if err := InitEngine(string(marshalStatic(config))); err != nil {
		return err
	}
	defer ShutdownEngine()
	if *printDevice {
		fmt.Println(selfPubkey)
		return nil
	}
	if *enrollmentProof {
		if netSharing == nil {
			return fmt.Errorf("hyfaed: sharing module is disabled")
		}
		response, err := netSharing.DeviceProof(v3sharing.DeviceProofRequest{
			Family: *proofFamily, DeviceID: *proofDeviceID, Version: *proofVersion,
		})
		if err != nil {
			return err
		}
		raw, err := json.Marshal(response.Proof)
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
		return nil
	}
	if err := configureAvailability(config.Availability); err != nil {
		return err
	}
	if config.Availability.ExportDir != "" {
		if err := exportAvailability(config.Availability); err != nil {
			return err
		}
	}
	if *once {
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Printf("hyfaed: serving family %s as device %s\n", availabilityFamily, selfPubkey)
	<-ctx.Done()
	return nil
}

func configureAvailability(spec *availabilitySpec) error {
	if err := configureAvailabilityRole(spec); err != nil {
		return err
	}
	if err := mirrorAvailabilityRoster(); err != nil {
		return err
	}
	return remirrorAvailability(spec)
}

// mirrorAvailabilityRoster republishes the social key's existing signed roster
// verbatim. The availability device cannot author or re-sign that document.
func mirrorAvailabilityRoster() error {
	if availabilityList == nil || netQueue == nil {
		return nil
	}
	raw, err := json.Marshal(availabilityList.Event)
	if err != nil {
		return err
	}
	event := availabilityList.Event
	netQueue.Enqueue(network.Note{
		ID: event.ID, Kind: event.Kind,
		Author:    social.Contact{Node: social.NewNode(availabilityList.Family, "")},
		Timestamp: time.Unix(int64(event.CreatedAt), 0), Raw: raw,
	})
	return nil
}

// configureAvailabilityRole installs only the family serving role. Read-only
// status uses this half so inspecting a node never enqueues a mirror upload.
func configureAvailabilityRole(spec *availabilitySpec) error {
	for _, call := range []struct {
		module, operation string
		payload           any
	}{
		{"mailbox", "configure", map[string]any{"family": spec.Family}},
		{"follow", "add", map[string]any{"pubkey": spec.Family}},
		{"retention", "set", map[string]any{
			"scope": "person:" + spec.Family,
			// No age/count/media ceiling on this exact scope: family-authored
			// availability is not an LRU cache. Other scopes keep their limits.
			"limits": map[string]any{},
		}},
		{"retention", "subscription.set", map[string]any{"subject": "person", "value": spec.Family}},
	} {
		payload := marshalStatic(call.payload)
		if _, err := eng.Handle(context.Background(), call.module, call.operation, payload); err != nil {
			return fmt.Errorf("hyfaed: configure %s.%s: %w", call.module, call.operation, err)
		}
	}
	if err := eng.Restart(context.Background(), "mailbox"); err != nil {
		return fmt.Errorf("hyfae: install family mailbox: %w", err)
	}
	return nil
}

func remirrorAvailability(spec *availabilitySpec) error {
	blobs, err := allMediaBlobs(context.Background())
	if err != nil {
		return err
	}
	notes, err := store.Notes().ListByAuthor(context.Background(), spec.Family)
	if err != nil {
		return err
	}
	authored := map[string]bool{}
	for _, note := range notes {
		for _, attachment := range note.Media {
			authored[attachment.SHA256] = true
		}
	}
	for _, blob := range blobs {
		if !authored[blob.SHA256] {
			continue // availability mirrors family works, not the whole read cache
		}
		// Enqueueing the held blob preserves its identity and runs the existing
		// background mirror fan-out with the device signer's NIP-98
		// authorization. "off" intentionally leaves the blob P2P-only.
		if _, err := eng.Handle(context.Background(), "media", "outbox.enqueue", marshalStatic(map[string]any{"cid": blob.CID})); err != nil {
			return fmt.Errorf("hyfaed: re-mirror %s: %w", blob.SHA256, err)
		}
	}
	return nil
}

func marshalStatic(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err) // static config structures only; a marshal failure is a bug
	}
	return raw
}
