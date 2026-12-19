package media_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// The transport-defaults tests pin the contract at the op level, the
// level the settings screen rides: transport.get must answer the
// config the engine actually applies (stored override, the "off"
// sentinel, or the module's built-in defaults when nothing is stored),
// and transport.set must apply the mirror live. The previous
// stored-only get handed the settings screen blanks that silently
// meant cdn.hzrd149.com — invisible and unknowable.

func newTransportUser(t *testing.T) *user {
	t.Helper()
	return newUser(t, &enginetest.FakeNetwork{}, nil)
}

// TestTransport_GetResolvesDefaults: an empty settings table answers
// the module's defaults, for both fields.
func TestTransport_GetResolvesDefaults(t *testing.T) {
	u := newTransportUser(t)
	var resp media.TransportConfigResponse
	u.handle(t, "transport.get", struct{}{}, &resp)
	if resp.BlossomServer != media.DefaultBlossomServer {
		t.Fatalf("blossom = %q, want the default %q", resp.BlossomServer, media.DefaultBlossomServer)
	}
	if len(resp.TurnServers) == 0 || resp.TurnServers[0] != media.DefaultTurnServers[0] {
		t.Fatalf("turn = %v, want the default list", resp.TurnServers)
	}
}

// TestTransport_SetOverridesAndOff: an override round-trips; an empty
// string clears it back to the default; the "off" sentinel survives
// storage AND the get (deliberate P2P-only is a state the reader must
// be able to see, not something an empty field can be confused with).
func TestTransport_SetOverridesAndOff(t *testing.T) {
	u := newTransportUser(t)

	var resp media.TransportConfigResponse
	u.handle(t, "transport.set", media.TransportSetRequest{
		BlossomServer: strPtr("https://mirror.example"),
		TurnServers:   &[]media.TurnServer{{URL: "turn:own.example:3478", Username: "u", Credential: "p"}},
	}, nil)
	u.handle(t, "transport.get", struct{}{}, &resp)
	if resp.BlossomServer != "https://mirror.example" || len(resp.TurnServers) != 1 || resp.TurnServers[0] != (media.TurnServer{URL: "turn:own.example:3478", Username: "u", Credential: "p"}) {
		t.Fatalf("override = %q / %v, want the stored values", resp.BlossomServer, resp.TurnServers)
	}

	// Empty clears back to the defaults.
	u.handle(t, "transport.set", media.TransportSetRequest{
		BlossomServer: strPtr(""),
		TurnServers:   &[]media.TurnServer{},
	}, nil)
	u.handle(t, "transport.get", struct{}{}, &resp)
	if resp.BlossomServer != media.DefaultBlossomServer {
		t.Fatalf("cleared blossom = %q, want the default", resp.BlossomServer)
	}
	if len(resp.TurnServers) != len(media.DefaultTurnServers) {
		t.Fatalf("cleared turn = %v, want the default list", resp.TurnServers)
	}

	// "off" persists and reads verbatim.
	u.handle(t, "transport.set", media.TransportSetRequest{
		BlossomServer: strPtr(media.BlossomOff),
	}, nil)
	u.handle(t, "transport.get", struct{}{}, &resp)
	if resp.BlossomServer != media.BlossomOff {
		t.Fatalf("off blossom = %q, want %q verbatim", resp.BlossomServer, media.BlossomOff)
	}
}

// TestTransport_SetOffEmptiesLiveMirror: after a transport.set("off"),
// the put fan-out's mirror is EMPTY (P2P-only from the next put), not
// "off" — the sentinel is a settings-table state, never a URL handed
// to blossomUpload. And a cleared field restores the module default
// live, not silence.
func TestTransport_SetOffEmptiesLiveMirror(t *testing.T) {
	u := newTransportUser(t)

	u.handle(t, "transport.set", media.TransportSetRequest{
		BlossomServer: strPtr("https://mirror.example"),
	}, nil)
	if got := u.mediaLiveBlossom(t); got != "https://mirror.example" {
		t.Fatalf("live mirror after set = %q, want the override", got)
	}
	u.handle(t, "transport.set", media.TransportSetRequest{
		BlossomServer: strPtr(media.BlossomOff),
	}, nil)
	if got := u.mediaLiveBlossom(t); got != "" {
		t.Fatalf("live mirror after off = %q, want empty (P2P-only)", got)
	}
	u.handle(t, "transport.set", media.TransportSetRequest{
		BlossomServer: strPtr(""),
	}, nil)
	if got := u.mediaLiveBlossom(t); got != media.DefaultBlossomServer {
		t.Fatalf("live mirror after clear = %q, want the default", got)
	}
}

// TestTransport_TurnSettingsJSONShape guards the settings-table wire
// format the boot reader parses: whatever transport.set stores must be
// a JSON array of {url, username, credential} objects unmarshalable by
// wire_webrtc.go's boot path — a change to one side without the other
// fails here, not on a phone. The URL field must not carry
// credentials as userinfo (the browser's constructor rejects it); a
// TURN entry's credentials ride its own fields.
func TestTransport_TurnSettingsJSONShape(t *testing.T) {
	u := newTransportUser(t)
	u.handle(t, "transport.set", media.TransportSetRequest{
		TurnServers: &[]media.TurnServer{
			{URL: "turn:a.example:3478", Username: "ua", Credential: "pa"},
			{URL: "turn:b.example:3478", Username: "ub", Credential: "pb"},
		},
	}, nil)
	raw := u.rawTurnSetting(t)
	var turn []media.TurnServer
	if err := json.Unmarshal([]byte(raw), &turn); err != nil {
		t.Fatalf("stored turn %q is not a JSON TurnServer array (boot would fall back to defaults): %v", raw, err)
	}
	if len(turn) != 2 {
		t.Fatalf("turn = %v, want the two stored entries", turn)
	}
	for _, s := range turn {
		if strings.Contains(s.URL, "@") {
			t.Fatalf("turn url %q carries userinfo — the browser's RTCPeerConnection constructor rejects it", s.URL)
		}
		if s.URL == "turn:a.example:3478" && s.Credential != "pa" {
			t.Fatalf("entry a lost its credential: %+v", s)
		}
	}
}

func strPtr(s string) *string { return new(s) }

// The live mirror lives on the module instance newUser configured —
// reach it through a second engine-level get is NOT the point here
// (the op reports the resolved value, which "off" survives verbatim);
// the live fan-out field needs the module itself, which the fixture
// holds.
func (u *user) mediaLiveBlossom(t *testing.T) string {
	t.Helper()
	return u.mod.LiveBlossomServerForTest()
}

func (u *user) rawTurnSetting(t *testing.T) string {
	t.Helper()
	v, err := u.store.Settings().Get(context.Background(), "media.turnServers")
	if err != nil {
		t.Fatalf("raw turn setting: %v", err)
	}
	return v
}

// TestOutbox_LifecyclePins the outbox ops end to end at the op level —
// the store->respond reorder's reader surface: a put with a configured
// mirror creates a pending row (the put itself does NOT block on the
// upload), the row lands uploaded with the descriptor's URL, cancel
// only works on pending, retry only works on failed.
func TestOutbox_Lifecycle(t *testing.T) {
	// A mirror that records the hit and answers 500: the upload fails
	// fast, the row lands failed, retry re-queues it.
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)
	// Configure the mirror the way transport.set does (the same setter
	// handleTransportSet applies live).
	alice.mod.SetBlossomServer(srv.URL)

	data := []byte("outbox lifecycle")
	resp := putAttachment(t, alice, "photo.bin", data)

	// The row exists immediately — the put did not wait for the mirror.
	row, err := alice.store.Media().OutboxGet(context.Background(), resp.CID)
	if err != nil {
		t.Fatalf("outbox row after put: %v", err)
	}
	if row.State != repository.MediaUploadPending && row.State != repository.MediaUploadFailed {
		t.Fatalf("row state right after put = %s, want pending (or failed if the goroutine already lost the race)", row.State)
	}

	// The mirror is hit exactly once per attempt, asynchronously.
	waitOutboxState(t, alice, resp.CID, repository.MediaUploadFailed, 5*time.Second)

	// outbox.list answers the row.
	var list media.OutboxListResponse
	alice.handle(t, "outbox.list", media.OutboxListRequest{Limit: 10}, &list)
	if len(list.Rows) != 1 || list.Rows[0].CID != resp.CID {
		t.Fatalf("outbox.list = %+v, want exactly the put's row", list.Rows)
	}
	if list.PendingCount != 0 {
		t.Fatalf("pendingCount = %d after a failed upload, want 0", list.PendingCount)
	}

	// outbox.retry on a FAILED row re-queues: state pending again, the
	// mirror takes another hit.
	alice.handle(t, "outbox.retry", media.OutboxGetRequest{CID: resp.CID}, nil)
	waitOutboxState(t, alice, resp.CID, repository.MediaUploadFailed, 5*time.Second)
	if hits.Load() < 2 {
		t.Fatalf("mirror hits = %d, want >= 2 (initial + retry)", hits.Load())
	}

	// outbox.cancel on a failed row is refused — the op's own state
	// guard. Drive it as the settings UI would.
	_, cancelErr := alice.engine.Handle(context.Background(), "media", "outbox.cancel",
		mustJSON(t, media.OutboxGetRequest{CID: resp.CID}))
	if cancelErr == nil {
		t.Fatal("cancel on a failed row must be refused (only pending)")
	}
}

func TestOutbox_EnqueueHeldBlobStartsAndDeduplicatesUpload(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)
	resp := putAttachment(t, alice, "held.bin", []byte("held bytes"))
	alice.mod.SetBlossomServer(srv.URL)
	alice.handle(t, "outbox.enqueue", media.OutboxGetRequest{CID: resp.CID}, nil)
	waitOutboxState(t, alice, resp.CID, repository.MediaUploadUploaded, 5*time.Second)
	if got := hits.Load(); got != 1 {
		t.Fatalf("mirror hits after enqueue = %d, want one", got)
	}
	alice.handle(t, "outbox.enqueue", media.OutboxGetRequest{CID: resp.CID}, nil)
	time.Sleep(50 * time.Millisecond)
	if got := hits.Load(); got != 1 {
		t.Fatalf("uploaded row was uploaded again: %d hits", got)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

// TestOutbox_CancelBeatsTheUpload pins the cancel/goroutine race: a
// cancel issued between the put and the fan-out's first step leaves the
// row canceled and the mirror UNDIALED — the reader's drop actually
// drops.
func TestOutbox_CancelBeatsTheUpload(t *testing.T) {
	var hits atomic.Int64
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)
	alice.mod.SetBlossomServer(srv.URL)

	data := []byte("cancel race")
	resp := putAttachment(t, alice, "photo.bin", data)

	// Cancel immediately — the goroutine may not have run yet.
	alice.handle(t, "outbox.cancel", media.OutboxGetRequest{CID: resp.CID}, nil)

	// The upload must never start: give the goroutine every chance to
	// lose the race, then assert the mirror stayed dark.
	deadline := time.After(2 * time.Second)
	select {
	case <-started:
		t.Fatal("the mirror was dialed after a cancel")
	case <-deadline:
	}
	if hits.Load() != 0 {
		t.Fatalf("mirror hits = %d, want 0", hits.Load())
	}
	row, err := alice.store.Media().OutboxGet(context.Background(), resp.CID)
	if err != nil {
		t.Fatalf("outbox row: %v", err)
	}
	if row.State != repository.MediaUploadCanceled {
		t.Fatalf("row state = %s, want canceled", row.State)
	}
}
