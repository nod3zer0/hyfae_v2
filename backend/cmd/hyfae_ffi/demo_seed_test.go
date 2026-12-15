//go:build !js

package main

// hy_demo_seed's contract (demo-account ticket 03): a seeded device
// holds one demo-mode slot, the public constant passphrase boots it,
// a repeat call does no work, force re-seeds, and neither refusal
// path ever touches a slot the demo does not own.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// seedDemo runs the seeder over a temp data dir and returns the
// parsed response.
func seedDemo(t *testing.T, dataDir string, force bool) demoSeedResponse {
	t.Helper()
	raw, err := json.Marshal(demoSeedRequest{DataDir: dataDir, Force: force})
	if err != nil {
		t.Fatal(err)
	}
	var resp demoSeedResponse
	if err := json.Unmarshal([]byte(demoSeedJSON(string(raw))), &resp); err != nil {
		t.Fatalf("parse demo seed response: %v", err)
	}
	return resp
}

// demoPubkey derives the pinned demo identity's pubkey without an
// engine.
func demoPubkey(t *testing.T) string {
	t.Helper()
	id, err := identity.RestoreMnemonic(demoseed.DemoMnemonic())
	if err != nil {
		t.Fatalf("restore demo identity: %v", err)
	}
	return id.Signer.Pubkey()
}

func TestDemoSeedCreatesBootableIdempotentSlot(t *testing.T) {
	dataDir := t.TempDir()

	resp := seedDemo(t, dataDir, false)
	if !resp.Ok || resp.Error != "" {
		t.Fatalf("first seed failed: %+v", resp)
	}
	if resp.Reseeded {
		t.Fatal("first seed reports reseeded - nothing existed yet")
	}
	if resp.Pubkey != demoPubkey(t) {
		t.Fatalf("seeded pubkey %s != the pinned demo identity %s", resp.Pubkey, demoPubkey(t))
	}
	if resp.Counters["feedRows"] != 59 {
		t.Fatalf("counters.feedRows = %d, want 12 narrative posts plus 41 ordinary social posts plus the objects chapter's 6: %v", resp.Counters["feedRows"], resp.Counters)
	}

	// The picker lists exactly the demo slot, in demo mode.
	var slotsJSONResp struct {
		Slots []Slot `json:"slots"`
	}
	if err := json.Unmarshal([]byte(slotsJSON(dataDir)), &slotsJSONResp); err != nil {
		t.Fatalf("parse slotsJSON: %v", err)
	}
	if len(slotsJSONResp.Slots) != 1 {
		t.Fatalf("slots = %+v, want exactly the demo account", slotsJSONResp.Slots)
	}
	slot := slotsJSONResp.Slots[0]
	if slot.Mode != SlotModeDemo {
		t.Fatalf("slot mode = %q, want %q", slot.Mode, SlotModeDemo)
	}
	if slot.Pubkey8 != resp.Pubkey8 || slot.DisplayName != demoDisplayName {
		t.Fatalf("slot = %+v, want (%s, %q)", slot, resp.Pubkey8, demoDisplayName)
	}

	// The seeded slot left no scratch state behind: the scripted
	// personas' stores are gone.
	if entries, err := listDirNames(filepath.Join(dataDir, resp.Pubkey8)); err != nil {
		t.Fatal(err)
	} else {
		for _, name := range entries {
			if name == "seed-work" {
				t.Fatal("seed work dir survived - the scratch personas' stores are account state now")
			}
		}
	}

	// The constant passphrase boots the slot, and the engine the boot
	// stands up reads the seeded store: the feed answers all 53 scripted
	// posts over the same request envelope a screen would use.
	config, err := json.Marshal(map[string]any{
		"dataDir":       dataDir,
		"password":      demoPassphrase,
		"accountPubkey": resp.Pubkey,
	})
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) { ch <- b }
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("InitEngine with the demo passphrase: %v", err)
	}
	t.Cleanup(ShutdownEngine)
	if acc := accountSnapshot(); acc.Identity == nil || acc.Identity.Signer.Pubkey() != resp.Pubkey {
		t.Fatal("booted engine opened a different account than the seeded one")
	}
	// The unscoped feed is gone; the booted-home assertion rides the
	// seeded tag union (the scenario's own tag set, so it cannot drift).
	scenarioTags := demoseed.ScenarioTags()
	payloadMap := map[string]any{"limit": 200, "tags": scenarioTags}
	payloadRaw, err := json.Marshal(payloadMap)
	if err != nil {
		t.Fatal(err)
	}
	feedReq, err := json.Marshal(EngineRequest{
		RequestID: 1, Module: "post", Operation: "feed", Type: "query",
		Payload: payloadRaw,
	})
	if err != nil {
		t.Fatal(err)
	}
	EnqueueRequest(string(feedReq))
	var feed struct {
		Posts []json.RawMessage `json:"posts"`
	}
	if err := json.Unmarshal(waitForRequest(t, ch, 1, 10e9).Payload, &feed); err != nil {
		t.Fatalf("parse feed response: %v", err)
	}
	if len(feed.Posts) != 59 {
		t.Fatalf("booted feed rows = %d, want the seeded 59", len(feed.Posts))
	}
	ShutdownEngine()

	// Idempotency: a second seed call is a no-op with work observable
	// as absent counters.
	again := seedDemo(t, dataDir, false)
	if !again.Ok || again.Error != "" {
		t.Fatalf("repeat seed failed: %+v", again)
	}
	if again.Reseeded {
		t.Fatal("repeat seed reports reseeded")
	}
	if again.Counters != nil {
		t.Fatalf("repeat seed re-ran the scenario: %+v", again.Counters)
	}

	// A slot whose seed marker went missing (an older build's demo, or a
	// directory copied wholesale) is stale: the next tap rewrites it, the
	// same way force does, because the slot is wholly the seeder's product.
	marker := filepath.Join(dataDir, demoPubkey(t)[:8], "hyfae-demo-seed")
	if err := os.Remove(marker); err != nil {
		t.Fatalf("remove the seed marker: %v", err)
	}
	stale := seedDemo(t, dataDir, false)
	if !stale.Ok || stale.Error != "" {
		t.Fatalf("stale-slot seed failed: %+v", stale)
	}
	if !stale.Reseeded {
		t.Fatal("a slot without a seed marker did not re-seed")
	}
	if stale.Counters == nil || stale.Counters["feedRows"] != 59 {
		t.Fatalf("stale re-seed counters = %+v, want a fresh scenario", stale.Counters)
	}

	// Force re-seeds: counters return, and the slot is still demo mode.
	forced := seedDemo(t, dataDir, true)
	if !forced.Ok || forced.Error != "" {
		t.Fatalf("forced re-seed failed: %+v", forced)
	}
	if !forced.Reseeded {
		t.Fatal("forced re-seed does not report reseeded")
	}
	if forced.Counters["feedRows"] != 59 {
		t.Fatalf("forced re-seed counters.feedRows = %d, want 52: %v", forced.Counters["feedRows"], forced.Counters)
	}
}

func TestDemoSeedRefusesToTouchNonDemoSlots(t *testing.T) {
	dataDir := t.TempDir()

	// A regular account sitting in the demo identity's own slot: the
	// restore path seals the pinned identity under a real passphrase,
	// making it mode "local" — exactly the state force must refuse to
	// delete.
	_, err := resolveAccount(accountRequest{
		Restore:  demoseed.DemoMnemonic(),
		Password: testPassphrase,
	}, newFileKeyStore(dataDir))
	if err != nil {
		t.Fatalf("adopt the demo identity as a regular account: %v", err)
	}

	for _, force := range []bool{false, true} {
		resp := seedDemo(t, dataDir, force)
		if resp.Ok || resp.Error == "" {
			t.Fatalf("force=%v seeded over a non-demo slot: %+v", force, resp)
		}
	}

	// And the refusal left the slot untouched: still there, still local.
	slots, err := newFileKeyStore(dataDir).Slots()
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 1 || slots[0].Mode != SlotModeLocal {
		t.Fatalf("slots after the refusals = %+v, want the untouched local account", slots)
	}
}

func TestDemoSeedRecoversAnEmptyPartialSlot(t *testing.T) {
	dataDir := t.TempDir()
	p8 := slotKey(demoPubkey(t))
	if err := os.MkdirAll(filepath.Join(dataDir, p8), 0o700); err != nil {
		t.Fatal(err)
	}

	resp := seedDemo(t, dataDir, false)
	if !resp.Ok || resp.Error != "" {
		t.Fatalf("an empty directory left by a failed seed blocked recovery: %+v", resp)
	}
	slots, err := newFileKeyStore(dataDir).Slots()
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 1 || slots[0].Mode != SlotModeDemo || slots[0].Pubkey != resp.Pubkey {
		t.Fatalf("slots after recovery = %+v, want the recovered demo account", slots)
	}
}

func TestDemoSeedCleansAFailedFreshSlot(t *testing.T) {
	dataDir := t.TempDir()
	p8 := slotKey(demoPubkey(t))
	slotDir := filepath.Join(dataDir, p8)
	if err := os.MkdirAll(slotDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// A file where the slot's MEDIA DIRECTORY belongs fails the slot's
	// materialization after the native wrapper has already created the
	// slot (MkdirAll refuses). The replay arm is obstructed the same
	// way — its first media.put cannot create the store dir either —
	// so this pins the failure-surfacing + cleanup contract whichever
	// arm the build rides.
	if err := os.WriteFile(filepath.Join(slotDir, "media"), []byte("interrupt the media dir"), 0o600); err != nil {
		t.Fatal(err)
	}

	resp := seedDemo(t, dataDir, false)
	if resp.Ok || resp.Error == "" {
		t.Fatalf("the induced seed failure did not surface: %+v", resp)
	}
	if _, err := os.Stat(slotDir); !os.IsNotExist(err) {
		t.Fatalf("failed fresh seed left %s behind (stat error %v); the next attempt would hit a false collision", slotDir, err)
	}
}

func TestDemoSeedNeverReclaimsAKeyEnvelopeWithoutARecord(t *testing.T) {
	dataDir := t.TempDir()
	p8 := slotKey(demoPubkey(t))
	slotDir := filepath.Join(dataDir, p8)
	if err := os.MkdirAll(slotDir, 0o700); err != nil {
		t.Fatal(err)
	}
	envelope := filepath.Join(slotDir, sealedKeyFileName)
	if err := os.WriteFile(envelope, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	resp := seedDemo(t, dataDir, false)
	if resp.Ok || resp.Error == "" {
		t.Fatalf("a key envelope without its slot record was reclaimed: %+v", resp)
	}
	if _, err := os.Stat(envelope); err != nil {
		t.Fatalf("the real key envelope was touched during the refused demo seed: %v", err)
	}
}

// listDirNames is the small read these tests need over os.ReadDir.
func listDirNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}
