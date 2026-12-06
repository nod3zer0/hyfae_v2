package media_test

import (
	"context"
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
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
	if len(resp.TurnUrls) == 0 || resp.TurnUrls[0] != media.DefaultTurnServers[0] {
		t.Fatalf("turn = %v, want the default list", resp.TurnUrls)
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
		TurnUrls:      &[]string{"turn:own.example:3478"},
	}, nil)
	u.handle(t, "transport.get", struct{}{}, &resp)
	if resp.BlossomServer != "https://mirror.example" || len(resp.TurnUrls) != 1 || resp.TurnUrls[0] != "turn:own.example:3478" {
		t.Fatalf("override = %q / %v, want the stored values", resp.BlossomServer, resp.TurnUrls)
	}

	// Empty clears back to the defaults.
	u.handle(t, "transport.set", media.TransportSetRequest{
		BlossomServer: strPtr(""),
		TurnUrls:      &[]string{},
	}, nil)
	u.handle(t, "transport.get", struct{}{}, &resp)
	if resp.BlossomServer != media.DefaultBlossomServer {
		t.Fatalf("cleared blossom = %q, want the default", resp.BlossomServer)
	}
	if len(resp.TurnUrls) != len(media.DefaultTurnServers) {
		t.Fatalf("cleared turn = %v, want the default list", resp.TurnUrls)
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
// a JSON array unmarshalable by wire_webrtc.go's boot path — a change
// to one side without the other fails here, not on a phone.
func TestTransport_TurnSettingsJSONShape(t *testing.T) {
	u := newTransportUser(t)
	u.handle(t, "transport.set", media.TransportSetRequest{
		TurnUrls: &[]string{"turn:a.example:3478", "turn:b.example:3478"},
	}, nil)
	raw := u.rawTurnSetting(t)
	var turn []string
	if err := json.Unmarshal([]byte(raw), &turn); err != nil {
		t.Fatalf("stored turn %q is not a JSON string array (boot would fall back to defaults): %v", raw, err)
	}
	if len(turn) != 2 {
		t.Fatalf("turn = %v, want the two stored entries", turn)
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
	v, err := u.store.Settings().Get(context.Background(), "media.turnUrls")
	if err != nil {
		t.Fatalf("raw turn setting: %v", err)
	}
	return v
}
