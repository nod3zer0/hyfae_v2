package sync_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/profile"
	syncmod "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sync"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

type syncUser struct {
	store  *sqlstore.SQLStore
	engine *engine.Engine
	probe  *applyProbe
	sync   *syncmod.Sync
}

type applyProbe struct {
	calls   int
	payload map[string]string
}

func (p *applyProbe) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "probe", New: func() module.Module { return p }}
}

func (p *applyProbe) Operations() []module.Operation {
	return []module.Operation{module.Op("set", func(_ context.Context, req map[string]string) (struct{}, error) {
		p.calls++
		p.payload = req
		return struct{}{}, nil
	})}
}

func newSyncUser(t *testing.T, id *identity.Identity, net *enginetest.RecordingNet) *syncUser {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	probe := &applyProbe{}
	syncModule := &syncmod.Sync{}
	syncInfo := syncModule.HyfaeModule()
	syncInfo.New = func() module.Module { return syncModule }
	e, err := engine.New(map[string]module.ModuleInfo{
		"sync":    syncInfo,
		"probe":   probe.HyfaeModule(),
		"profile": (&profile.Profile{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &syncUser{store: store, engine: e, probe: probe, sync: syncModule}
}

func (u *syncUser) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := u.engine.Handle(context.Background(), "sync", op, payload)
	if err != nil {
		t.Fatalf("sync.%s: %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSync_DelayedRecordsConvergeWithConflictsAndTombstones(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	net := enginetest.NewRecordingNet()
	alice := newSyncUser(t, id, net)
	bob := newSyncUser(t, id, net)
	net.ArmBootBuffer()

	alice.handle(t, "upsert", syncmod.UpsertRequest{
		Stream: "local-groups", RecordID: "friends", Revision: 10, Payload: json.RawMessage(`{"name":"Close friends"}`),
	}, &syncmod.UpsertResponse{})
	bob.handle(t, "upsert", syncmod.UpsertRequest{
		Stream: "local-groups", RecordID: "friends", Revision: 11, Payload: json.RawMessage(`{"name":"Best friends"}`),
	}, &syncmod.UpsertResponse{})
	var before syncmod.ListResponse
	bob.handle(t, "list", syncmod.ListRequest{Stream: "local-groups"}, &before)
	if len(before.Records) != 1 || before.Records[0].Revision != 11 {
		t.Fatalf("Bob's pre-delivery record = %+v", before.Records)
	}
	net.ReleaseBoot()

	for name, user := range map[string]*syncUser{"alice": alice, "bob": bob} {
		var got syncmod.ListResponse
		user.handle(t, "list", syncmod.ListRequest{Stream: "local-groups"}, &got)
		if len(got.Records) != 1 || got.Records[0].Revision != 11 || string(got.Records[0].Payload) != `{"name":"Best friends"}` {
			t.Fatalf("%s canonical = %+v", name, got.Records)
		}
		if len(got.Conflicts) == 0 {
			t.Fatalf("%s lost conflicting revision is not visible", name)
		}
	}
	net.ArmBootBuffer()
	alice.handle(t, "upsert", syncmod.UpsertRequest{
		Stream: "local-groups", RecordID: "friends", Revision: 12, Deleted: true, Payload: json.RawMessage(`{}`),
	}, &syncmod.UpsertResponse{})
	net.ReleaseBoot()
	var deleted syncmod.ListResponse
	bob.handle(t, "list", syncmod.ListRequest{Stream: "local-groups"}, &deleted)
	if len(deleted.Records) != 1 || !deleted.Records[0].Deleted {
		t.Fatalf("tombstone did not converge: %+v", deleted.Records)
	}
	var deviceA, deviceB syncmod.DeviceResponse
	alice.handle(t, "device", struct{}{}, &deviceA)
	bob.handle(t, "device", struct{}{}, &deviceB)
	if deviceA.DeviceID == "" || deviceB.DeviceID == "" || deviceA.DeviceID == deviceB.DeviceID {
		t.Fatalf("device IDs must be stable and installation-specific: %q %q", deviceA.DeviceID, deviceB.DeviceID)
	}
	var devices syncmod.DevicesResponse
	alice.handle(t, "devices", struct{}{}, &devices)
	if len(devices.Devices) != 2 {
		t.Fatalf("discovered account devices = %+v", devices.Devices)
	}
	var current, remote int
	for _, device := range devices.Devices {
		if device.Current {
			current++
			if device.DeviceID != deviceA.DeviceID || device.State != "this-device" {
				t.Fatalf("current device = %+v", device)
			}
		} else {
			remote++
			if device.DeviceID != deviceB.DeviceID || device.LastSeenAt == 0 || device.LastStream == "" {
				t.Fatalf("remote sync evidence = %+v", device)
			}
		}
	}
	if current != 1 || remote != 1 {
		t.Fatalf("current/remote counts = %d/%d", current, remote)
	}
	var conflicts syncmod.ConflictsResponse
	alice.handle(t, "conflicts", struct{}{}, &conflicts)
	if len(conflicts.Conflicts) == 0 || conflicts.Conflicts[0].Canonical == nil {
		t.Fatalf("conflict inspector lacks canonical comparison: %+v", conflicts.Conflicts)
	}
	for _, conflict := range conflicts.Conflicts {
		alice.handle(t, "conflict.review", syncmod.ConflictReviewRequest{
			Stream: conflict.Stream, RecordID: conflict.RecordID,
			DeviceID: conflict.Conflicting.DeviceID, Revision: conflict.Conflicting.Revision,
		}, &struct{}{})
	}
	var reviewed syncmod.ConflictsResponse
	alice.handle(t, "conflicts", struct{}{}, &reviewed)
	for _, conflict := range reviewed.Conflicts {
		if !conflict.Reviewed {
			t.Fatalf("conflict review marker missing: %+v", conflict)
		}
	}
	var afterReview syncmod.DevicesResponse
	alice.handle(t, "devices", struct{}{}, &afterReview)
	for _, device := range afterReview.Devices {
		if device.Conflicts != 0 {
			t.Fatalf("reviewed conflict still warns on device: %+v", device)
		}
	}
}

func TestSync_DeviceInventoryBackfillsStoredRecords(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	net := enginetest.NewRecordingNet()
	alice := newSyncUser(t, id, net)
	legacy := syncmod.Record{
		V: 1, Stream: "settings", RecordID: "legacy", DeviceID: "legacy-device",
		Revision: 7, Payload: json.RawMessage(`{}`), CreatedAt: 100,
	}
	body, _ := json.Marshal(legacy)
	if err := alice.store.Documents().Put(context.Background(), repository.Document{
		Namespace: "sync/settings", ID: legacy.RecordID, Body: string(body), Revision: legacy.Revision,
	}); err != nil {
		t.Fatal(err)
	}
	var response syncmod.DevicesResponse
	alice.handle(t, "devices", struct{}{}, &response)
	var found *syncmod.DeviceStatus
	for i := range response.Devices {
		if response.Devices[i].DeviceID == legacy.DeviceID {
			found = &response.Devices[i]
		}
	}
	if found == nil || found.LastSeenAt != 100 || found.LastRevision != 7 || found.State != "stale-sync" {
		t.Fatalf("backfilled device = %+v", found)
	}
	var again syncmod.DevicesResponse
	alice.handle(t, "devices", struct{}{}, &again)
	for _, device := range again.Devices {
		if device.DeviceID == legacy.DeviceID && device.LastSeenAt != 100 {
			t.Fatalf("status read refreshed legacy activity: %+v", device)
		}
	}
}

func TestSync_ProfileAndFollowOutboxConvergesExactEvents(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	net := enginetest.NewRecordingNet()
	alice := newSyncUser(t, id, net)
	bob := newSyncUser(t, id, net)
	net.ArmBootBuffer()
	profile := nostr.Event{PubKey: id.Signer.Pubkey(), Kind: 0, Content: `{"name":"PC name","about":"shared description"}`}
	if err := id.Signer.Sign(&profile); err != nil {
		t.Fatal(err)
	}
	rawProfile, _ := json.Marshal(profile)
	if err := alice.sync.RecordOutbox(context.Background(), string(rawProfile)); err != nil {
		t.Fatalf("profile outbox: %v", err)
	}
	// Re-signing the same fields may change signature bytes, but never the
	// event ID used for replay deduplication.
	if err := id.Signer.Sign(&profile); err != nil {
		t.Fatal(err)
	}
	rawProfile, _ = json.Marshal(profile)
	if err := alice.sync.RecordOutbox(context.Background(), string(rawProfile)); err != nil {
		t.Fatalf("profile replay: %v", err)
	}
	if got := len(net.OfKind(nostr.KindGiftWrap)); got != 1 {
		t.Fatalf("identical profile replay produced %d sync envelopes, want one", got)
	}
	follow := nostr.Event{PubKey: id.Signer.Pubkey(), Kind: 3, Content: "", Tags: nostr.Tags{{"p", "followed-key"}}}
	if err := id.Signer.Sign(&follow); err != nil {
		t.Fatal(err)
	}
	rawFollow, _ := json.Marshal(follow)
	if err := alice.sync.RecordOutbox(context.Background(), string(rawFollow)); err != nil {
		t.Fatalf("follow outbox: %v", err)
	}
	net.ReleaseBoot()
	for _, event := range []nostr.Event{profile, follow} {
		stored, err := bob.store.Notes().Get(context.Background(), event.ID)
		if err != nil {
			t.Fatalf("kind %d did not converge: %v", event.Kind, err)
		}
		if stored.ID != event.ID || len(stored.Raw) == 0 {
			t.Fatalf("kind %d lost exact signed event: %+v", event.Kind, stored)
		}
	}
}

func TestSync_ProfileNameUpdatesApplyWithoutRelayEcho(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	net := enginetest.NewRecordingNet()
	alice := newSyncUser(t, id, net)
	bob := newSyncUser(t, id, net)
	net.ArmBootBuffer()
	net.PublishHook = func(evt nostr.Event) error {
		if evt.Kind == nostr.KindProfileMetadata {
			return errors.New("relay echo withheld")
		}
		return nil
	}
	recordProfile := func(name string, createdAt int64) string {
		t.Helper()
		content, _ := json.Marshal(map[string]string{"name": name})
		evt := nostr.Event{PubKey: id.Signer.Pubkey(), Kind: nostr.KindProfileMetadata, Content: string(content), CreatedAt: nostr.Timestamp(createdAt)}
		if err := id.Signer.Sign(&evt); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(evt)
		if err := alice.sync.RecordOutbox(context.Background(), string(raw)); err != nil {
			t.Fatalf("record profile %q: %v", name, err)
		}
		return string(raw)
	}

	recordProfile("First name", 100)
	net.ReleaseBoot()
	node, err := bob.store.Nodes().Get(context.Background(), id.Signer.Pubkey())
	if err != nil || node.Name != "First name" {
		t.Fatalf("initial synced profile = %+v, %v", node, err)
	}

	time.Sleep(time.Millisecond)
	secondRaw := recordProfile("Updated name", 200)
	node, err = bob.store.Nodes().Get(context.Background(), id.Signer.Pubkey())
	if err != nil || node.Name != "Updated name" {
		t.Fatalf("updated synced profile = %+v, %v", node, err)
	}
	var signed nostr.Event
	if err := json.Unmarshal([]byte(secondRaw), &signed); err != nil {
		t.Fatal(err)
	}
	stored, err := bob.store.Notes().Get(context.Background(), signed.ID)
	if err != nil || string(stored.Raw) != secondRaw {
		t.Fatalf("sync changed the exact signed profile bytes: %v", err)
	}
}

func TestSync_AppliesSiblingMutationExactlyOnce(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	net := enginetest.NewRecordingNet()
	alice := newSyncUser(t, id, net)
	bob := newSyncUser(t, id, net)
	net.ArmBootBuffer()
	alice.handle(t, "upsert", syncmod.UpsertRequest{
		Stream: "settings", RecordID: "theme", Payload: json.RawMessage(`{"value":"dark"}`),
		Apply: &syncmod.Apply{Module: "probe", Operation: "set", Payload: json.RawMessage(`{"value":"dark"}`)},
	}, &syncmod.UpsertResponse{})
	if alice.probe.calls != 0 {
		t.Fatal("source device applied its own mutation twice")
	}
	net.ReleaseBoot()
	if bob.probe.calls != 1 || bob.probe.payload["value"] != "dark" {
		t.Fatalf("sibling apply = %+v, calls %d", bob.probe.payload, bob.probe.calls)
	}
	bob.handle(t, "list", syncmod.ListRequest{Stream: "settings"}, &syncmod.ListResponse{})
	if bob.probe.calls != 1 {
		t.Fatalf("replayed sync record reapplied mutation %d times", bob.probe.calls)
	}
}

func TestSync_SiblingPublishesExactSignedOutboxEvent(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	net := enginetest.NewRecordingNet()
	alice := newSyncUser(t, id, net)
	bob := newSyncUser(t, id, net)
	evt := nostr.Event{PubKey: id.Signer.Pubkey(), Kind: 1, Content: "offline on every device", CreatedAt: nostr.Now(), Tags: nostr.Tags{{"t", "friends"}}}
	if err := id.Signer.Sign(&evt); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(evt)
	alice.handle(t, "upsert", syncmod.UpsertRequest{
		Stream: "outbox", RecordID: evt.ID, RawEvent: string(raw), Payload: json.RawMessage(`{}`),
	}, &syncmod.UpsertResponse{})
	if got := len(net.OfKind(1)); got != 2 {
		t.Fatalf("public outbox publications = %d, want one per device with the same event ID", got)
	}
	stored, err := bob.store.Notes().Get(context.Background(), evt.ID)
	if err != nil || stored.Content != evt.Content {
		t.Fatalf("Bob's outbox note = %+v, %v", stored, err)
	}
	bob.handle(t, "list", syncmod.ListRequest{Stream: "outbox"}, &syncmod.ListResponse{})
	if got := len(net.OfKind(1)); got != 2 {
		t.Fatalf("read path republished outbox: count %d", got)
	}
}

func TestSync_RejectsInvalidRecords(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	alice := newSyncUser(t, id, enginetest.NewRecordingNet())
	for name, req := range map[string]syncmod.UpsertRequest{
		"missing stream": {RecordID: "x", Payload: json.RawMessage(`{}`)},
		"invalid JSON":   {Stream: "settings", RecordID: "x", Payload: json.RawMessage(`{`)},
		"oversize":       {Stream: "settings", RecordID: "x", Payload: json.RawMessage(`{"x":"` + strings.Repeat("a", 1<<20) + `"}`)},
	} {
		payload, _ := json.Marshal(req)
		if _, err := alice.engine.Handle(context.Background(), "sync", "upsert", payload); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

func TestDocumentRepositoryRoundTrip(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	documents := store.Documents()
	doc := repository.Document{Namespace: "private", ID: "one", Body: `{"value":1}`, Revision: 7}
	if err := documents.Put(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
	got, err := documents.Get(context.Background(), "private", "one")
	if err != nil || got.Body != doc.Body || got.Revision != 7 {
		t.Fatalf("document = %+v, %v", got, err)
	}
	listed, err := documents.List(context.Background(), "private")
	if err != nil || len(listed) != 1 {
		t.Fatalf("documents = %+v, %v", listed, err)
	}
	if err := documents.Delete(context.Background(), "private", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := documents.Get(context.Background(), "private", "one"); err == nil {
		t.Fatal("deleted document remained")
	}
}
