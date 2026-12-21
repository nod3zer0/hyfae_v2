package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func availabilityFixture(t *testing.T, revoked bool) (*identity.Identity, *identity.Identity, *availabilitySpec) {
	t.Helper()
	master, _ := identity.Generate()
	device, _ := identity.Generate()
	list, err := family.Enroll(master.Signer, device.Signer, "pc", nil, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if revoked {
		list, err = family.Revoke(master.Signer, list, device.Signer.Pubkey(), time.Unix(101, 0))
		if err != nil {
			t.Fatal(err)
		}
	}
	roster, _ := json.Marshal(list.Event)
	return master, device, &availabilitySpec{Family: master.Signer.Pubkey(), Roster: roster}
}

func availabilityConfig(t *testing.T, device *identity.Identity, spec *availabilitySpec) string {
	t.Helper()
	t.Cleanup(func() { blobfile.SetTempBase(os.TempDir()) })
	return string(marshalStatic(map[string]any{
		"dataDir": t.TempDir(), "password": testPassphrase,
		"restore": device.Mnemonic, "blossomServer": "off",
		"availability": spec,
	}))
}

func TestAvailabilityBootPersistsDeviceAndRefusesSocialWrites(t *testing.T) {
	master, device, spec := availabilityFixture(t, false)
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) { ch <- b }
	config := availabilityConfig(t, device, spec)
	if err := InitEngine(config); err != nil {
		t.Fatalf("InitEngine: %v", err)
	}
	if err := configureAvailability(spec); err != nil {
		t.Fatalf("configureAvailability: %v", err)
	}
	anonymousRequest(t, 9201, "post", "create", "command", map[string]any{"content": "forged", "tags": []string{"art"}})
	anonymousRequest(t, 9202, "follow", "add", "command", map[string]any{"pubkey": master.Signer.Pubkey()})
	anonymousRequest(t, 9203, "follow", "add", "command", map[string]any{"pubkey": device.Signer.Pubkey()})
	anonymousRequest(t, 9204, "identity", "whoami", "query", map[string]any{})
	answers := collectResponses(t, ch, 5*time.Second, 9201, 9202, 9203, 9204)
	if answers[9201].Type != "error" || answers[9203].Type != "error" {
		t.Fatalf("availability write gate = post:%s follow-other:%s", answers[9201].Type, answers[9203].Type)
	}
	if answers[9202].Type == "error" {
		t.Fatalf("family follow was refused: %s", answers[9202].Payload)
	}
	var who struct{ Pubkey string }
	if err := json.Unmarshal(answers[9204].Payload, &who); err != nil || who.Pubkey != device.Signer.Pubkey() {
		t.Fatalf("availability identity = %s, want device %s", answers[9204].Payload, device.Signer.Pubkey())
	}
	ShutdownEngine()

	// A restart opens the same independent device slot, with no social key or
	// mnemonic in the config this time.
	var restart engineConfigSpec
	if err := json.Unmarshal([]byte(config), &restart); err != nil {
		t.Fatal(err)
	}
	restart.Restore = ""
	restartConfig := string(marshalStatic(restart))
	if err := InitEngine(restartConfig); err != nil {
		t.Fatalf("restart: %v", err)
	}
	defer ShutdownEngine()
	anonymousRequest(t, 9205, "identity", "whoami", "query", map[string]any{})
	answer := waitForRequest(t, ch, 9205, 5*time.Second)
	if err := json.Unmarshal(answer.Payload, &who); err != nil || who.Pubkey != device.Signer.Pubkey() {
		t.Fatalf("restart identity = %s, want persistent device %s", answer.Payload, device.Signer.Pubkey())
	}
}

func TestAvailabilityRejectsRevokedOrWrongDeviceRoster(t *testing.T) {
	_, device, revoked := availabilityFixture(t, true)
	if err := InitEngine(availabilityConfig(t, device, revoked)); err == nil {
		t.Fatal("revoked device booted an availability node")
	}
	_, _, spec := availabilityFixture(t, false)
	stranger, _ := identity.Generate()
	if err := InitEngine(availabilityConfig(t, stranger, spec)); err == nil {
		t.Fatal("device outside the roster booted an availability node")
	}
}

func TestHyfaedEnrollmentProofCommandProducesEnrollableJSON(t *testing.T) {
	master, _ := identity.Generate()
	t.Setenv("HYFAED_PASSWORD", testPassphrase)
	working, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(working) })
	runProof := func() nostr.Event {
		t.Helper()
		old := os.Stdout
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stdout = writer
		runErr := runHyfaed([]string{
			"-enrollment-proof", "-family", master.Signer.Pubkey(),
			"-device-id", "home-server", "-roster-version", "1",
		})
		_ = writer.Close()
		os.Stdout = old
		raw, readErr := io.ReadAll(reader)
		_ = reader.Close()
		if runErr != nil {
			t.Fatalf("runHyfaed enrollment proof: %v", runErr)
		}
		if readErr != nil {
			t.Fatal(readErr)
		}
		var proof nostr.Event
		if err := json.Unmarshal(raw, &proof); err != nil {
			t.Fatalf("proof output is not one JSON event: %v\n%s", err, raw)
		}
		return proof
	}
	first := runProof()
	second := runProof()
	if first.PubKey == "" || first.PubKey != second.PubKey {
		t.Fatalf("repeat proof did not unlock the same device: %s / %s", first.PubKey, second.PubKey)
	}
	if _, err := family.EnrollWithProof(master.Signer, first, nil, time.Now()); err != nil {
		t.Fatalf("social signer cannot enroll CLI proof: %v", err)
	}
}

func TestHyfaedEnrollmentBootstrapRequiresPasswordNonInteractive(t *testing.T) {
	t.Setenv("HYFAED_PASSWORD", "")
	if _, err := loadHyfaedEnrollmentConfig(""); err == nil || !strings.Contains(err.Error(), "HYFAED_PASSWORD") {
		t.Fatalf("missing non-interactive password error: %v", err)
	}
}

func TestAvailabilityExportVerifiesMediaAndBuildsPostShell(t *testing.T) {
	master, device, spec := availabilityFixture(t, false)
	if err := InitEngine(availabilityConfig(t, device, spec)); err != nil {
		t.Fatalf("InitEngine: %v", err)
	}
	defer ShutdownEngine()
	data := []byte("verified picture bytes")
	hash := sha256.Sum256(data)
	evt := nostr.Event{
		Kind: 1, PubKey: master.Signer.Pubkey(), Content: "A new panel",
		CreatedAt: nostr.Timestamp(200),
		Tags: nostr.Tags{{"t", "art"}, network.MediaToImetaTag(network.MediaAttachment{
			URL: "https://mirror.example/panel.png", SHA256: hex.EncodeToString(hash[:]), MIMEType: "image/png",
		})},
	}
	if err := master.Signer.Sign(&evt); err != nil {
		t.Fatal(err)
	}
	note := network.NoteFromEvent(evt)
	note.Raw, _ = evt.MarshalJSON()
	if err := store.Notes().Save(t.Context(), note); err != nil {
		t.Fatal(err)
	}
	blobPath := filepath.Join(t.TempDir(), "blob")
	if err := os.WriteFile(blobPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Media().Put(t.Context(), repository.MediaBlob{
		CID: "bafypanel", SHA256: hex.EncodeToString(hash[:]), DataPath: blobPath, Size: int64(len(data)),
	}); err != nil {
		t.Fatal(err)
	}
	spec.ExportDir = t.TempDir()
	spec.WebBundleDir = t.TempDir()
	if err := configureAvailability(spec); err != nil {
		t.Fatalf("configureAvailability with authored re-mirror: %v", err)
	}
	if err := os.WriteFile(filepath.Join(spec.WebBundleDir, "index.html"), []byte("<html><head><base href=\"/hyfae_v2/\"></head><body>app</body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := exportAvailability(spec); err != nil {
		t.Fatalf("exportAvailability: %v", err)
	}
	if _, err := os.Stat(filepath.Join(spec.ExportDir, "events", evt.ID+".json")); err != nil {
		t.Fatalf("signed event not exported: %v", err)
	}
	media, err := os.ReadFile(filepath.Join(spec.ExportDir, "media", hex.EncodeToString(hash[:])+".png"))
	if err != nil || string(media) != string(data) {
		t.Fatalf("exported media = %q, err=%v", media, err)
	}
	eventLink, _ := nip19.EncodeEvent(evt.ID, nil, evt.PubKey)
	shell, err := os.ReadFile(filepath.Join(spec.ExportDir, "p", eventLink, "index.html"))
	if err != nil {
		t.Fatalf("post shell missing: %v", err)
	}
	page := string(shell)
	for _, want := range []string{"og:description", "A new panel", "og:image", "/hyfae_v2/"} {
		if !strings.Contains(page, want) {
			t.Fatalf("post shell lacks %q: %s", want, page)
		}
	}
}
