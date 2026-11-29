package hyfsim

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/rtc/relayleg"
)

// mediaverification_test.go is the scripted measurement behind the thesis's
// media-plane numbers: one fixed-size blob (4 MiB) travels the whole
// relay-signalled ladder — kind-21006 who-has/have/choose/offer/answer/ice,
// the hyfae-media/1 data channel, chunked REQUEST/CHUNK over leaf CIDs —
// with requester and holder on different hubs, so every negotiation step
// crosses a relay. A corruption case serves one leaf with wrong bytes and
// records what the requester's own verification does about it. Fully
// scripted, no language model; the artifact regenerates on every run and
// the assertions make a regression a test failure rather than a silent
// number change.
//
// Determinism notes, on the record:
//   - ICE is pinned to host candidates on loopback (rtc.Config.
//     LoopbackOnlyICE, the fabric harness's declared deviation); the
//     artifact states that STUN/TURN traversal is not exercised.
//   - The only randomness in the claim path is the server jitter, bounded
//     here at 30 ms and split wide (5 ms vs 300 ms) where a claim race
//     would matter; the corruption attempt removes the race entirely by
//     offering a single candidate.
//   - Phase timings come from per-leg signal tees (relayleg.Deps.
//     ManagerFactory, the documented harness seam): every handshake op is
//     outbound on exactly one side, so the two tees together timestamp the
//     whole negotiation without touching pkg/rtc.

// mediaStep mirrors the verification.json step convention.
type mediaStep struct {
	Step   string `json:"step"`
	Detail any    `json:"detail"`
}

// sigLog is one outbound signal, timestamped at emit.
type sigLog struct {
	At     time.Time `json:"at"`
	Op     string    `json:"op"`
	Handle string    `json:"handle"`
	SHA256 string    `json:"sha256"`
}

// signalTee wraps rtc.New with a forwarding goroutine that timestamps every
// outbound signal. Closing stop ends the tap.
type signalTee struct {
	mu      sync.Mutex
	entries []sigLog
	stop    chan struct{}
}

func (s *signalTee) snapshot() []sigLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]sigLog, len(s.entries))
	copy(out, s.entries)
	return out
}

// managerFactory aliases the relayleg.Deps.ManagerFactory field type.
type managerFactory = func(cfg rtc.Config, self func() string, opener rtc.BlobOpener, out chan<- rtc.Signal) *rtc.Manager

func teeFactory(tap *signalTee) managerFactory {
	return func(cfg rtc.Config, self func() string, opener rtc.BlobOpener, out chan<- rtc.Signal) *rtc.Manager {
		inner := make(chan rtc.Signal, 64)
		go func() {
			for {
				select {
				case s := <-inner:
					tap.mu.Lock()
					tap.entries = append(tap.entries, sigLog{At: time.Now(), Op: s.Op, Handle: s.Handle, SHA256: s.SHA256})
					tap.mu.Unlock()
					out <- s
				case <-tap.stop:
					return
				}
			}
		}()
		return rtc.New(cfg, self, opener, inner)
	}
}

// corruptingFactory tees AND serves tampered bytes: the opener the leg
// hands over is wrapped so one leaf's bytes flip after the store's own
// verified read. Size stays honest — the requester's leaf verification,
// not a size lie, is what must catch this.
func corruptingFactory(tap *signalTee, offset int) managerFactory {
	base := teeFactory(tap)
	return func(cfg rtc.Config, self func() string, opener rtc.BlobOpener, out chan<- rtc.Signal) *rtc.Manager {
		wrapped := func(ctx context.Context, sha string) (io.ReadCloser, int64, error) {
			rc, size, err := opener(ctx, sha)
			if err != nil {
				return nil, 0, err
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				return nil, 0, err
			}
			if offset < len(data) {
				data[offset] ^= 0xFF
			}
			return io.NopCloser(bytes.NewReader(data)), size, nil
		}
		return base(cfg, self, wrapped, out)
	}
}

// pieceCounter counts verified leaves per root blob (the chunked dialect's
// leaf count) and resets between attempts.
type pieceCounter struct {
	mu     sync.Mutex
	counts map[string]int
}

func (c *pieceCounter) add(root string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.counts == nil {
		c.counts = map[string]int{}
	}
	c.counts[root]++
}

func (c *pieceCounter) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counts = map[string]int{}
}

func (c *pieceCounter) count(root string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.counts[root]
}

// servedBytesVar carries the serve recorder's byte count into the artifact.
type servedBytesVar struct {
	mu sync.Mutex
	v  map[string]int64
}

func (v *servedBytesVar) add(sha string, n int64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.v == nil {
		v.v = map[string]int64{}
	}
	v.v[sha] += n
}

func (v *servedBytesVar) get(sha string) int64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.v[sha]
}

func waitPlanWidened(t *testing.T, p *Persona, want int) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		plan, _ := p.stack.plan()
		if len(plan) >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s control plan %v never widened to %d", p.Name, plan, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestWebrtcMediaVerificationRun measures the 4 MiB transfer and the
// corruption case. Writes runs/webrtc-media/verification.json.
func TestWebrtcMediaVerificationRun(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"holder":  0, // honest source, hub 0
			"fetcher": 1, // requester, hub 1: every step crosses a relay
			"rotten":  2, // corrupt source, hub 2
		},
		Personas: []PersonaConfig{
			{Name: "holder", Card: "media measurement holder"},
			{Name: "fetcher", Card: "media measurement requester"},
			{Name: "rotten", Card: "media corruption case source"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	holder, fetcher, rotten := w.Persona("holder"), w.Persona("fetcher"), w.Persona("rotten")
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	// The measured blob: 4 MiB, so the manifest/chunked dialect carries it
	// (256 leaves at the harness 16 KiB chunk size).
	blob := make([]byte, 4<<20)
	if _, err := rand.Read(blob); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(blob)
	sumHex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = rw.Write(blob)
	}))
	defer srv.Close()

	seed := func(p *Persona) {
		t.Helper()
		var seeded struct {
			Source string `json:"source"`
			SHA256 string `json:"sha256"`
		}
		if err := p.ActJSON(ctx, "media", "get", map[string]any{"sha256": sumHex, "url": srv.URL}, &seeded); err != nil {
			t.Fatalf("%s seed fetch: %v", p.Name, err)
		}
		if seeded.Source != "http" {
			t.Fatalf("%s seed came from %q, want http", p.Name, seeded.Source)
		}
	}
	seed(holder)
	seed(rotten)

	// The fetcher must reach both sources' hubs: follow both and seed both
	// outbox facts, so its plan spans hub 0 and hub 2 and every who-has is
	// heard where the holders listen.
	for _, target := range []*Persona{holder, rotten} {
		fetcher.seedOutbox(target)
		if err := fetcher.ActJSON(ctx, "follow", "add", map[string]any{"pubkey": target.Pubkey()}, nil); err != nil {
			t.Fatalf("fetcher follow %s: %v", target.Name, err)
		}
	}
	waitPlanWidened(t, fetcher, 3)

	// Measurement plumbing: a tee per leg, a piece counter on the fetcher,
	// and the serve recorder's byte totals captured per source.
	fetcherTee := &signalTee{stop: make(chan struct{})}
	holderTee := &signalTee{stop: make(chan struct{})}
	rottenTee := &signalTee{stop: make(chan struct{})}
	t.Cleanup(func() {
		close(fetcherTee.stop)
		close(holderTee.stop)
		close(rottenTee.stop)
	})
	pieces := &pieceCounter{}
	holderServed := &servedBytesVar{}
	rottenServed := &servedBytesVar{}

	honestCfg := fabricRTC()
	honestCfg.JitterMax = 300 * time.Millisecond // the honest source claims late: attempt 1 is deterministic
	rottenCfg := fabricRTC()
	rottenCfg.JitterMax = 5 * time.Millisecond

	const corruptLeaf = 3
	const corruptOffsetWithinLeaf = 7
	chunkSize := fabricRTC().ChunkSize
	corruptOffset := corruptLeaf*int(chunkSize) + corruptOffsetWithinLeaf

	// The honest holder's leg: serves through its store, never fetches.
	holderLeg := relayleg.Stand(relayleg.Deps{
		Conn:           holder.stack.conn,
		Signer:         holder.identity.Signer,
		SelfPubkey:     holder.Pubkey(),
		Media:          holder.media,
		Source:         holder.webrtcSrc,
		Candidates:     func(context.Context, string) []string { return nil },
		Config:         honestCfg,
		ManagerFactory: teeFactory(holderTee),
	})
	holderLeg.SetServeRecorder(func(requester, sha string, n int64) {
		holderServed.add(sha, n)
		if holder.netState != nil {
			holder.netState.RecordServed(requester, 1)
		}
	})
	t.Cleanup(holderLeg.Stop)

	// The rotten leg: same store bytes, one leaf flipped in flight.
	rottenLeg := relayleg.Stand(relayleg.Deps{
		Conn:           rotten.stack.conn,
		Signer:         rotten.identity.Signer,
		SelfPubkey:     rotten.Pubkey(),
		Media:          rotten.media,
		Source:         rotten.webrtcSrc,
		Candidates:     func(context.Context, string) []string { return nil },
		Config:         rottenCfg,
		ManagerFactory: corruptingFactory(rottenTee, corruptOffset),
	})
	rottenLeg.SetServeRecorder(func(requester, sha string, n int64) {
		rottenServed.add(sha, n)
	})
	t.Cleanup(rottenLeg.Stop)

	// The fetcher's candidate list is a switch: attempt 1 aims at the
	// corrupt source only (no claim race at all), attempt 2 at the honest
	// one — the extra round trip the corruption costs, measured.
	attempt := 1
	fetcherCfg := fabricRTC()
	fetcherCfg.OnPieceVerified = func(root string, piece chunking.Piece) {
		pieces.add(root)
	}
	fetcherLeg := relayleg.Stand(relayleg.Deps{
		Conn:           fetcher.stack.conn,
		Signer:         fetcher.identity.Signer,
		SelfPubkey:     fetcher.Pubkey(),
		Media:          fetcher.media,
		Source:         fetcher.webrtcSrc,
		Candidates: func(ctx context.Context, sha string) []string {
			if attempt == 1 {
				return []string{rotten.Pubkey()}
			}
			return []string{holder.Pubkey()}
		},
		Config:         fetcherCfg,
		ManagerFactory: teeFactory(fetcherTee),
	})
	fetcherLeg.SetServeRecorder(func(requester, sha string, n int64) {})
	t.Cleanup(fetcherLeg.Stop)
	time.Sleep(500 * time.Millisecond) // the legs' dial window

	var steps []mediaStep
	rec := func(name string, d any) { steps = append(steps, mediaStep{Step: name, Detail: d}) }

	// ---- Attempt 1: the corruption case. The requester's own sha256
	// verification is the last word; the ladder's answer is recorded
	// verbatim, whatever shape it takes (webrtc failure walks on to HTTP,
	// and with no URL the get errors).
	start1 := time.Now()
	var got1 struct {
		Source string `json:"source"`
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	err1 := fetcher.ActJSON(ctx, "media", "get", map[string]any{"sha256": sumHex}, &got1)
	wall1 := time.Since(start1).Milliseconds()
	rejected := err1 != nil || got1.SHA256 != sumHex
	if !rejected {
		t.Fatal("the corrupt transfer was accepted — the requester's verification did not catch a flipped leaf")
	}
	rec("corruption_attempt", map[string]any{
		"candidates":      []string{rotten.Pubkey()},
		"corrupt_leaf":    corruptLeaf,
		"corrupt_offset":  corruptOffset,
		"wall_ms":         wall1,
		"rejected":        true,
		"engine_error":    errString(err1),
		"reported_source": got1.Source,
		"note":            "one leaf served with a flipped byte; the requester rejected the transfer and the ladder walked on",
	})

	// ---- Attempt 2: the same blob from the honest source — the extra
	// round trip the corruption costs. The failed attempt put the blob in
	// the source's retry cooldown (a post-claim failure rests a minute —
	// the shipped anti-storm rule), so the honest attempt starts after
	// the window; the wait is part of the measured cost and is recorded.
	attempt = 2
	time.Sleep(time.Minute + 2*time.Second)
	pieces.reset()
	start2 := time.Now()
	var got2 struct {
		Source string `json:"source"`
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	if err := fetcher.ActJSON(ctx, "media", "get", map[string]any{"sha256": sumHex}, &got2); err != nil {
		t.Fatalf("honest fetch after corruption: %v", err)
	}
	wall2 := time.Since(start2).Milliseconds()
	defer func() {
		if got2.Path != "" {
			_ = os.Remove(got2.Path)
		}
	}()
	if got2.Source != "webrtc" {
		t.Fatalf("honest fetch came from %q, want webrtc", got2.Source)
	}
	if got2.SHA256 != sumHex {
		t.Fatalf("honest fetch sha %s, want %s", got2.SHA256[:12], sumHex[:12])
	}
	onDisk, err := os.ReadFile(got2.Path)
	if err != nil || !bytes.Equal(onDisk, blob) {
		t.Fatalf("stored bytes differ from the served blob (err %v)", err)
	}
	leafCount := pieces.count(sumHex)
	dialect := "whole-file OPEN/OK/DATA/END"
	if leafCount > 1 {
		dialect = "chunked REQUEST/CHUNK over leaf CIDs"
	}
	rec("clean_transfer", map[string]any{
		"candidates":         []string{holder.Pubkey()},
		"blob_bytes":         len(blob),
		"sha256":             sumHex,
		"sha256_verified":    true,
		"wall_ms":            wall2,
		"dialect":            dialect,
		"chunk_size":         int(chunkSize),
		"leaf_count":         leafCount,
		"data_channel_bytes": holderServed.get(sumHex),
		"extra_round_trip":   "attempt 1 (rejection) + attempt 2 (clean) is the corruption's cost; both walls recorded",
		"note":               "holder on hub 0, fetcher on hub 1: every negotiation step crosses a relay",
	})

	// Phase timings from the two tees: every handshake op is outbound on
	// exactly one side, so the pair covers the whole ladder.
	rec("negotiation_step_timings", phaseTimings(fetcherTee.snapshot(), holderTee.snapshot(), sumHex))

	rec("topology_note", map[string]any{
		"hubs":               3,
		"requester_hub":      1,
		"holder_hub":         0,
		"corrupt_source_hub": 2,
		"ice":                "host candidates on loopback (LoopbackOnlyICE); STUN/TURN traversal not exercised",
		"jitter_bound":       fabricRTC().JitterMax.String(),
		"determinism":        "counts and byte figures reproduce exactly across runs; wall-clock fields jitter",
	})

	if err := os.MkdirAll(filepath.Join("..", "..", "runs", "webrtc-media"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	out := map[string]any{
		"generated": time.Now().Format(time.RFC3339),
		"topology": map[string]any{
			"hubs": 3,
			"pins": cfg.RelayPins,
			"note": "deterministic scripted measurement; the who-has/have/choose/offer/answer/ice ladder crosses relays between requester and holder",
		},
		"steps": steps,
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(filepath.Join("..", "..", "runs", "webrtc-media", "verification.json"), data, 0o644); err != nil {
		t.Fatalf("write evidence: %v", err)
	}
}

// phaseTimings pairs the handshake ops across the two tees and returns the
// step deltas in milliseconds. The tees log every attempt, so the pairing
// keys on the LATEST who-has's handle — each fetch mints its own — and the
// answer/ice frames match on the handle alone (they may not repeat the
// sha). An op missing from a quiet attempt reads null.
func phaseTimings(fetcher, holder []sigLog, sum string) map[string]any {
	handle := ""
	for _, e := range fetcher {
		if e.Op == "who-has" && e.SHA256 == sum {
			handle = e.Handle
		}
	}
	inHandle := func(e sigLog) bool { return e.Handle == handle }
	pick := func(logs []sigLog, op string) time.Time {
		for _, e := range logs {
			if e.Op == op && inHandle(e) {
				return e.At
			}
		}
		return time.Time{}
	}
	at := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t.UnixMilli()
	}
	whoHas := pick(fetcher, "who-has")
	have := pick(holder, "have")
	choose := pick(fetcher, "choose")
	// offer/answer/ice may not repeat the handle or the sha (the SDP and
	// candidate frames are keyed loosely), so they are picked
	// chronologically after the choose on their own side's tee — with one
	// transfer in flight per attempt the order is unambiguous.
	after := func(logs []sigLog, op string, since time.Time) time.Time {
		for _, e := range logs {
			if e.Op == op && (since.IsZero() || e.At.After(since)) {
				return e.At
			}
		}
		return time.Time{}
	}
	offer := after(holder, "offer", choose)
	answer := after(fetcher, "answer", offer)
	ice := after(holder, "ice", answer)
	out := map[string]any{
		"who_has_at": at(whoHas), "have_at": at(have), "choose_at": at(choose),
		"offer_at": at(offer), "answer_at": at(answer), "ice_at": at(ice),
	}
	ms := func(a, b time.Time) any {
		if a.IsZero() || b.IsZero() {
			return nil
		}
		return b.Sub(a).Milliseconds()
	}
	out["who_has_to_have_ms"] = ms(whoHas, have)
	out["have_to_choose_ms"] = ms(have, choose)
	out["choose_to_offer_ms"] = ms(choose, offer)
	out["offer_to_answer_ms"] = ms(offer, answer)
	out["answer_to_ice_ms"] = ms(answer, ice)
	return out
}

// errString renders an action error for the artifact.
func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
