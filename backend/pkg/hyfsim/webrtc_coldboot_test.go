package hyfsim

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// TestWebrtcColdBootFetchDoesNotBurnTheCooldown pins the fetch gate's
// cold-boot half: the leg's fetch closure is installed the instant
// Stand() returns, but the subscription (and with it the outbound pump)
// lands in a goroutine. A media.get issued in that window used to run
// a full who-has into the buffered channel, wait out the whole
// WhoHasWait learning nothing, come back ErrNoResponder — and the
// source stamped the blob's five-minute no-answer cooldown against an
// attempt that had asked nobody. Every later fetch declined instantly:
// the "fails too quickly" the live session reported (2026-12-06).
//
// The gate reads the leg's live relay set per fetch and declines with
// os.ErrNotExist while it is empty — the walk moves to HTTP at once,
// no cooldown is stamped, and a fetch after the dial window reaches
// the holder normally.
func TestWebrtcColdBootFetchDoesNotBurnTheCooldown(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 1,
		RelayPins: map[string]int{
			"holder":  0,
			"fetcher": 0,
		},
		Personas: []PersonaConfig{
			{Name: "holder", Card: "cold boot holder"},
			{Name: "fetcher", Card: "cold boot fetcher"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	holder, fetcher := w.Persona("holder"), w.Persona("fetcher")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	data, sum := fabricBlob(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = rw.Write(data)
	}))
	defer srv.Close()

	// The holder is a real peer on the fabric with the blob held in its
	// own store (fetched over HTTP like every fabric test seeds): once
	// the dial window closes, the P2P rung must be REACHABLE again —
	// that is the half the burned cooldown used to break.
	var seeded struct {
		Source string `json:"source"`
		SHA256 string `json:"sha256"`
	}
	if err := holder.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum, "url": srv.URL}, &seeded); err != nil {
		t.Fatalf("holder seed fetch: %v", err)
	}
	if seeded.Source != "http" {
		t.Fatalf("seed came from %q, want http", seeded.Source)
	}
	standLeg(t, holder, func(context.Context, string) []string { return nil })

	// The fetcher's leg stands with the holder as a candidate — and the
	// FIRST fetch fires immediately, inside the dial window the old
	// wiring burned.
	standLeg(t, fetcher, func(context.Context, string) []string {
		return []string{holder.Pubkey()}
	})
	start := time.Now()
	var first struct {
		Source string `json:"source"`
		Path   string `json:"path"`
	}
	if err := fetcher.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum, "url": srv.URL}, &first); err != nil {
		t.Fatalf("cold-boot media.get: %v", err)
	}
	cold := time.Since(start)
	if first.Source != "http" {
		t.Fatalf("cold-boot fetch reported %q, want the immediate http fallthrough", first.Source)
	}
	// The gate must have declined before any who-has window: well under
	// rtc's 20s default WhoHasWait (and the 45s source cap). A burn
	// would measure ≥ 20s.
	if cold >= 15*time.Second {
		t.Fatalf("cold-boot fetch took %v — the who-has window burned instead of declining", cold)
	}
	if first.Path != "" {
		_ = os.Remove(first.Path)
	}

	// Now the dial window has passed; the same blob must resolve over
	// WebRTC — possible only if the cold attempt stamped no cooldown.
	// The author hint rides like the live app's own-media fetches do.
	time.Sleep(500 * time.Millisecond)
	var second struct {
		Source string `json:"source"`
		Path   string `json:"path"`
	}
	if err := fetcher.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum, "author": holder.Pubkey()}, &second); err != nil {
		t.Fatalf("post-dial media.get: %v", err)
	}
	defer func() {
		if second.Path != "" {
			_ = os.Remove(second.Path)
		}
	}()
	if second.Source != "webrtc" {
		t.Fatalf("post-dial fetch reported %q, want webrtc — the cold attempt must not have cooled the blob", second.Source)
	}
}
