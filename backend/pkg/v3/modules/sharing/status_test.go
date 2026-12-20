package sharing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

type statusFixture struct {
	store    *sqlstore.SQLStore
	status   *Status
	policy   *Policy
	now      time.Time
	sha      string
	blobPath string
}

func newStatusFixture(t *testing.T) *statusFixture {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	policy := NewPolicy(store.Settings(), id.Signer.Pubkey(), func() time.Time { return now })
	policy.SetBase(baseStub{verdict: network.VerdictUnknown})
	status := newStatus(store, policy, id.Signer.Pubkey(), func() time.Time { return now })
	payload := []byte("verified media")
	sum := sha256.Sum256(payload)
	sha := hex.EncodeToString(sum[:])
	blobPath := filepath.Join(t.TempDir(), "blob")
	if err := os.WriteFile(blobPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Media().Put(context.Background(), repository.MediaBlob{
		CID: "cid-one", SHA256: sha, DataPath: blobPath, Size: int64(len(payload)), Pinned: true,
	}); err != nil {
		t.Fatal(err)
	}
	event := nostr.Event{
		PubKey: id.Signer.Pubkey(), Kind: 1, Content: "hello", CreatedAt: 100,
		Tags: nostr.Tags{{"t", "music"}, {"imeta", "x " + sha, "cid cid-one"}},
	}
	if err := id.Signer.Sign(&event); err != nil {
		t.Fatal(err)
	}
	note := network.NoteFromEvent(event)
	signed, err := network.SignNote(id.Signer, note)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().Save(context.Background(), signed); err != nil {
		t.Fatal(err)
	}
	if err := store.Media().OutboxPut(context.Background(), "cid-one", sha, now.Unix()); err != nil {
		t.Fatal(err)
	}
	if err := store.Media().OutboxSetFailed(context.Background(), "cid-one", "mirror unavailable", now.Unix()); err != nil {
		t.Fatal(err)
	}
	verify := func(_ context.Context, wanted string) (int64, bool) {
		bytes, err := os.ReadFile(blobPath)
		if err != nil {
			return 0, false
		}
		digest := sha256.Sum256(bytes)
		return int64(len(bytes)), hex.EncodeToString(digest[:]) == wanted
	}
	status.setRuntime(RuntimeStatus{
		ServingAllowed: func() bool { return true }, Posture: func() string { return "full" },
		UsedBytes: func() int64 { return 100 }, DailyCapBytes: func() int64 { return 1000 },
		ConnectedRelays: func() int { return 1 }, KnownRelays: func() int { return 2 },
		FulfillerAvailable: func() bool { return true }, WebRTCAvailable: func() bool { return true },
		ServeCapacity: func() int { return 64 }, ActiveEventServes: func() int { return 2 },
		ActiveBlobResources: func() map[string]int { return map[string]int{sha: 3} },
		VerifyMedia:         verify,
	})
	return &statusFixture{store: store, status: status, policy: policy, now: now, sha: sha, blobPath: blobPath}
}

func TestAvailabilitySnapshotCoverageActivityAndContent(t *testing.T) {
	fx := newStatusFixture(t)
	notes, err := fx.store.Notes().ListByAuthor(context.Background(), fx.status.self)
	if err != nil || len(notes) != 1 {
		t.Fatalf("fixture notes = %d, %v", len(notes), err)
	}
	resource := network.ResourceFromNote(notes[0])
	fx.status.Record(network.ServeObservation{Requester: strings.Repeat("11", 32), Resource: resource, Class: network.AskContent, Direction: "out", Items: 1, Bytes: 100, RuleID: "default-welcome"})
	fx.status.Record(network.ServeObservation{Requester: strings.Repeat("11", 32), Resource: network.Resource{MediaSHA256: fx.sha, MediaCID: "cid-one", Bytes: 14}, Class: network.AskBlob, Direction: "out", Items: 1, Bytes: 14, RuleID: "default-welcome"})

	snapshot, err := fx.status.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Serving || snapshot.Events.State != "serving" || snapshot.Media.State != "serving" || snapshot.Media.Active != 3 || snapshot.Events.Active != 2 {
		t.Fatalf("plane status = %+v / %+v", snapshot.Events, snapshot.Media)
	}
	if snapshot.Coverage.DiscoveredEvents != 1 || snapshot.Coverage.HeldEvents != 1 || snapshot.Coverage.TargetEvents != -1 || snapshot.Coverage.ReferencedMedia != 1 || snapshot.Coverage.HeldMedia != 1 || snapshot.Coverage.MediaBytes != 14 || snapshot.Coverage.Completeness != "discovered" {
		t.Fatalf("coverage = %+v", snapshot.Coverage)
	}
	if snapshot.Mirror.State != "degraded" || snapshot.Mirror.Failed != 1 || snapshot.Mirror.LastError == "" {
		t.Fatalf("mirror = %+v", snapshot.Mirror)
	}
	if snapshot.Events.LastSuccessAt == 0 || snapshot.Media.LastSuccessAt == 0 {
		t.Fatal("successful serve timestamps did not reach their planes")
	}
	content, err := fx.status.Content(context.Background(), ContentListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if content.Total != 2 {
		t.Fatalf("content total = %d, want event plus media", content.Total)
	}
	for _, item := range content.Items {
		if !item.Retained || !item.Shareable || !item.Seeding || item.LastServedAt == 0 || item.BytesServed == 0 {
			t.Errorf("content item = %+v", item)
		}
		if item.Plane == "media" && (item.ActiveSessions != 3 || item.MirrorState != string(repository.MediaUploadFailed)) {
			t.Errorf("media activity/mirror = %+v", item)
		}
	}
	activity := fx.status.Activity(context.Background(), ActivityListRequest{Direction: "out"})
	if len(activity.Observations) != 2 || activity.Observations[0].Class != network.AskBlob {
		t.Fatalf("activity = %+v", activity.Observations)
	}
	fx.status.close()
	reloaded := newStatus(fx.store, fx.policy, fx.status.self, func() time.Time { return fx.now })
	if got := len(reloaded.Activity(context.Background(), ActivityListRequest{}).Observations); got != 2 {
		t.Fatalf("persisted activity count = %d", got)
	}
}

func TestCorruptMediaAndRelayLossAreNotSeeding(t *testing.T) {
	fx := newStatusFixture(t)
	if err := os.WriteFile(fx.blobPath, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	fx.now = fx.now.Add(verificationTTL + time.Second)
	runtime := fx.status.runtime
	runtime.ConnectedRelays = func() int { return 0 }
	fx.status.setRuntime(runtime)
	snapshot, err := fx.status.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Serving || snapshot.Events.State != "degraded" || snapshot.Media.State != "degraded" || snapshot.Coverage.HeldMedia != 0 {
		t.Fatalf("degraded snapshot = %+v coverage=%+v", snapshot, snapshot.Coverage)
	}
	content, err := fx.status.Content(context.Background(), ContentListRequest{Filter: "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if content.Total != 1 || content.Items[0].Plane != "media" || content.Items[0].Retained || content.Items[0].Seeding {
		t.Fatalf("missing content = %+v", content)
	}
}

func TestRosterDevicesAppearInSnapshot(t *testing.T) {
	fx := newStatusFixture(t)
	master, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	roster, err := family.Enroll(master.Signer, device.Signer, "home-server", nil, fx.now)
	if err != nil {
		t.Fatal(err)
	}
	fx.status.setAvailability(roster)
	snapshot, err := fx.status.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.FamilyID != master.Signer.Pubkey() || snapshot.RosterVersion != 1 || len(snapshot.Devices) != 1 || snapshot.Devices[0].DeviceID != "home-server" {
		t.Fatalf("roster status = %+v devices=%+v", snapshot, snapshot.Devices)
	}
}

func TestInvalidSignatureDoesNotCountAsVerifiedEvent(t *testing.T) {
	fx := newStatusFixture(t)
	notes, err := fx.store.Notes().ListByAuthor(context.Background(), fx.status.self)
	if err != nil || len(notes) != 1 {
		t.Fatal(err)
	}
	note := notes[0]
	var event nostr.Event
	if err := json.Unmarshal(note.Raw, &event); err != nil {
		t.Fatal(err)
	}
	event.Content = "tampered"
	raw, _ := json.Marshal(event)
	note.Raw = raw
	if verifiedSignedEvent(note) {
		t.Fatal("tampered signed event passed verification")
	}
}
