package hyfsim

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/rtc/relayleg"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// webrtc_test.go is ADR 0038's fabric proof: two personas on different
// hubs complete the whole relay-signaled media path — who-has over the
// hubs, a claim, an SDP pair through the leg's pumps, bytes on a pion
// data channel — and the get response names "webrtc" as the source. It
// runs the SAME relayleg the app root stands (the extraction change's
// whole purpose: the fabric proof must exercise the shipped wiring, not
// a copy), with only two harness deviations, both declared: ICE pinned
// loopback (Config.LoopbackOnlyICE, ticket 01's hairpin hazard) and
// fast who-has timings.
//
// The p-scoping negative rides the same fetch because it is the same
// traffic seen from the other side: the stranger hub watches, and the
// stranger gets nothing — not because a filter politely hides it, but
// because no signaling event is ever published where it could be read,
// and the one hub that does carry traffic drops the events it was not
// p-tagged to. Ephemeral kinds are not stored, so every hub-side
// assertion uses a live REQ attached before the traffic, never a ledger
// count (the signedcoord lesson, kept).

// fabricBlob is a random blob and its sha256 — the media ladder needs no
// post, no imeta row: GetRequest carries its own verification hash.
func fabricBlob(t *testing.T) ([]byte, string) {
	t.Helper()
	b := make([]byte, 300<<10) // straddles the test ChunkSize: multi-frame
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:])
}

// fabricRTC is the harness Config: loopback ICE and who-has at a quarter
// of the shipped window. Everything else — caps, ServeTTL, framing —
// is the shipped default, so the proof rides production behaviour.
func fabricRTC() rtc.Config {
	return rtc.Config{
		LoopbackOnlyICE: true,
		WhoHasWait:      2 * time.Second,
		JitterMax:       30 * time.Millisecond,
		FetchCap:        20 * time.Second,
		FirstByteCap:    8 * time.Second,
		ChunkSize:       16 << 10,
	}
}

// hubWatch is a live REQ subscriber on a hub. Attach it before any
// traffic: an ephemeral that crosses a hub before the hub has wired
// this subscription is gone from the observation forever.
type hubWatch struct {
	n   atomic.Int64
	rel *nostr.Relay
}

func watchHub(t *testing.T, ctx context.Context, url string, tags nostr.TagMap) *hubWatch {
	t.Helper()
	rel, err := nostr.RelayConnect(ctx, url)
	if err != nil {
		t.Fatalf("watch connect %s: %v", url, err)
	}
	w := &hubWatch{rel: rel}
	sub, err := rel.Subscribe(ctx, nostr.Filters{{Kinds: []int{network.KindMediaSignal}, Tags: tags}})
	if err != nil {
		t.Fatalf("watch subscribe on %s: %v", url, err)
	}
	go func() {
		defer sub.Close()
		for ev := range sub.Events {
			// go-nostr marks EOSE on the same channel; only a real
			// signaling event counts.
			if ev != nil && ev.Kind == network.KindMediaSignal {
				w.n.Add(1)
			}
		}
	}()
	t.Cleanup(func() { rel.Close() })
	return w
}

// standLeg wires one persona's media-signaling half through the same
// relayleg.Stand the ffi root calls — deps mirrored from
// wire_webrtc.go, config from the harness. Legs do not replan, so the
// caller must widen the persona's graph plan before standing.
func standLeg(t *testing.T, p *Persona, candidates func(context.Context, string) []string) *relayleg.Leg {
	t.Helper()
	leg := relayleg.Stand(relayleg.Deps{
		Conn:       p.stack.conn,
		Signer:     p.identity.Signer,
		SelfPubkey: p.Pubkey(),
		Media:      p.media,
		Source:     p.webrtcSrc,
		Candidates: candidates,
		Config:     fabricRTC(),
	})
	// The serve recorder mirrors engine.go's blob-plane wiring
	// (media-webrtc ticket 09): own-pubkey kind=blob row naming the
	// requester, one panel count on the same netState the wire budget
	// assertions read. The two wirings must stay the same shape — if
	// one changes, change both (see InitEngine's SetServeRecorder
	// block beside ful.SetServeRecorder).
	leg.SetServeRecorder(func(requester, sha256 string, bytes int64) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		raw, err := json.Marshal([]string{sha256})
		if err != nil {
			return
		}
		entry := repository.ContributionEntry{Peer: p.Pubkey(), NoteIDs: string(raw), Weight: 1,
			Kind: repository.ContributionKindBlob, Requester: requester}
		if err := p.store.Contributions().RecordContribution(ctx, entry); err != nil {
			t.Logf("contribution ledger write: %v", err)
		}
		if p.netState != nil {
			p.netState.RecordServed(requester, 1)
		}
	})
	t.Cleanup(leg.Stop)
	return leg
}

// TestWebrtcSameRelayStrangersAuthorHint pins the no-follow discovery
// path the live two-client test hit: two Hyfae clients share one relay,
// neither follows the other, and the attachment's post author is the
// holder. The who-has must still cross, because the media source asks
// the author even before a kind-11004 capability document arrives.
func TestWebrtcSameRelayStrangersAuthorHint(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 1,
		RelayPins: map[string]int{
			"holder":  0,
			"fetcher": 0,
		},
		Personas: []PersonaConfig{
			{Name: "holder", Card: "webrtc same-relay holder"},
			{Name: "fetcher", Card: "webrtc same-relay fetcher"},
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

	var seeded struct {
		Source string `json:"source"`
		SHA256 string `json:"sha256"`
	}
	if err := holder.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum, "url": srv.URL}, &seeded); err != nil {
		t.Fatalf("holder seed fetch: %v", err)
	}
	if seeded.Source != "http" || seeded.SHA256 != sum {
		t.Fatalf("seed get came from %q, want http for %s", seeded.Source, sum[:12])
	}

	standLeg(t, holder, func(context.Context, string) []string { return nil })
	standLeg(t, fetcher, func(context.Context, string) []string {
		return []string{holder.Pubkey()}
	})
	time.Sleep(500 * time.Millisecond)

	var got struct {
		Source string `json:"source"`
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	if err := fetcher.ActJSON(ctx, "media", "get", map[string]any{
		"sha256": sum,
		"author": holder.Pubkey(),
	}, &got); err != nil {
		t.Fatalf("fetcher media.get: %v", err)
	}
	defer func() {
		if got.Path != "" {
			_ = os.Remove(got.Path)
		}
	}()
	if got.Source != "webrtc" {
		t.Fatalf("fetcher fetched from %q, want webrtc from the author on the shared relay", got.Source)
	}
	if got.SHA256 != sum {
		t.Fatalf("get response names %s, want %s", got.SHA256[:12], sum[:12])
	}
	if onDisk, err := os.ReadFile(got.Path); err != nil || !bytes.Equal(onDisk, data) {
		t.Fatalf("stored bytes differ from served bytes (err %v)", err)
	}
}

func TestWebrtcFabricFetchAndPScoping(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"mira": 0, // the holder: her hub carries the handshake
			"ivo":  1, // the fetcher: his hub sees only his own who-has
			"nils": 2, // the stranger: must see nothing at all
		},
		Personas: []PersonaConfig{
			{Name: "mira", Card: "webrtc fabric holder"},
			{Name: "ivo", Card: "webrtc fabric fetcher"},
			{Name: "nils", Card: "webrtc fabric stranger"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	mira, ivo := w.Persona("mira"), w.Persona("ivo")
	nils := w.Persona("nils")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	data, sum := fabricBlob(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = rw.Write(data)
	}))
	defer srv.Close()

	// The holder seeds through her own HTTP tier: serving reads the v3
	// media store, so "holds the blob" and "can serve it over webrtc"
	// become the same verified fact, produced by a shipped code path.
	var seeded struct {
		Source string `json:"source"`
		SHA256 string `json:"sha256"`
	}
	if err := mira.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum, "url": srv.URL}, &seeded); err != nil {
		t.Fatalf("mira seed fetch: %v", err)
	}
	if seeded.Source != "http" || seeded.SHA256 != sum {
		t.Fatalf("seed get came from %q, want http for %s", seeded.Source, sum[:12])
	}

	// Watchers first — before widening, before standing, long before
	// any traffic — so no observation can lose the registration race.
	hubs := w.fabric.live
	w0 := watchHub(t, ctx, hubs[0].URL, nil)
	w1 := watchHub(t, ctx, hubs[1].URL, nil)
	w2 := watchHub(t, ctx, hubs[2].URL, nil)
	// The p-filter watcher sits on the busy hub and asks for the
	// stranger by name: every event on this hub passes through the
	// hub-side tag filter, and none of them is addressed to nils.
	wNil := watchHub(t, ctx, hubs[0].URL, nostr.TagMap{"p": {nils.Pubkey()}})

	// Widen ivo's graph plan BEFORE standing his leg: seeding the outbox
	// fact first (the documented order — the replan then already plans
	// with the fact), then the follow that triggers it.
	ivo.seedOutbox(mira)
	if err := ivo.ActJSON(ctx, "follow", "add", map[string]any{"pubkey": mira.Pubkey()}, nil); err != nil {
		t.Fatalf("ivo follow mira: %v", err)
	}
	waitForPlan := func(p *Persona, want int) []string {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for {
			control, _ := p.stack.plan()
			if len(control) == want || time.Now().After(deadline) {
				return control
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	if plan := waitForPlan(ivo, 2); len(plan) != 2 {
		t.Fatalf("ivo control plan %v never widened to the holder's hub — the fabric precondition (ticket 05's graph plan) failed, not webrtc", plan)
	}

	standLeg(t, mira, func(context.Context, string) []string { return nil }) // holder: serves, never fetches
	standLeg(t, ivo, func(context.Context, string) []string { return []string{mira.Pubkey()} })
	// Legs subscribe asynchronously (the non-blocking-Start contract);
	// a who-has into an unopened subscription is muted, so give both
	// legs their dial window before any fetch depends on ears being up.
	time.Sleep(500 * time.Millisecond)

	var got struct {
		Source string `json:"source"`
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	if err := ivo.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum}, &got); err != nil {
		t.Fatalf("ivo media.get: %v", err)
	}
	defer func() {
		if got.Path != "" {
			_ = os.Remove(got.Path)
		}
	}()
	if got.Source != "webrtc" {
		t.Fatalf("ivo fetched the blob from %q, want webrtc — the direct tier declined and the ladder walked on", got.Source)
	}
	if got.SHA256 != sum {
		t.Fatalf("get response names %s, want %s", got.SHA256[:12], sum[:12])
	}
	if onDisk, err := os.ReadFile(got.Path); err != nil || !bytes.Equal(onDisk, data) {
		t.Fatalf("stored bytes differ from served bytes (err %v)", err)
	}

	// Media-webrtc ticket 09's persona assertion: the served fetch
	// session left the blob-plane contribution trail on the holder —
	// exactly one kind=blob row on mira's own ledger naming ivo and
	// the served sha256 (one session, one row, one item), and the same
	// fact visible on her coordination panel.
	ledgerRows, err := mira.Store().Contributions().ListContributions(ctx)
	if err != nil {
		t.Fatalf("mira contribution ledger: %v", err)
	}
	blob := 0
	for _, row := range ledgerRows {
		if row.Kind != repository.ContributionKindBlob {
			continue
		}
		blob++
		if row.Peer != mira.Pubkey() {
			t.Fatalf("blob row names peer %s, want the holder's own pubkey (own serving)", row.Peer)
		}
		if row.Requester != ivo.Pubkey() {
			t.Fatalf("blob row names requester %s, want the fetcher %s", row.Requester, ivo.Pubkey())
		}
		if !strings.Contains(row.NoteIDs, sum) {
			t.Fatalf("blob row ids %s, want the served sha256 %s", row.NoteIDs, sum[:12])
		}
	}
	if blob != 1 {
		t.Fatalf("holder recorded %d blob rows after one served fetch, want exactly 1", blob)
	}
	if mira.netState == nil {
		t.Fatal("holder netState not stood — the relay fabric sets one, so this is a harness regression")
	}
	panel := mira.netState.Snapshot(ctx).Providing
	if panel.ServedItems < 1 || panel.ServedPeers < 1 {
		t.Fatalf("holder panel shows %d items to %d peers after the served fetch, want at least 1 each", panel.ServedItems, panel.ServedPeers)
	}

	// The p-scoping verdict, read off the watchers:
	//   - nils's home hub saw NOTHING: no leg ever published to a hub
	//     outside the two peers' plans, so the stranger is out not by
	//     filtering but by address;
	//   - ivo's own hub saw his who-has fan-out (the control that the
	//     watchers work at all — a broken watcher and an empty hub
	//     would otherwise look identical);
	//   - on the hub that carries the whole handshake, the watcher
	//     addressed to nils saw nothing pass the hub's #p filter, so
	//     even traffic on a stranger-reachable hub is not delivered
	//     to a stranger's subscription.
	if n := w2.n.Load(); n != 0 {
		t.Fatalf("stranger hub saw %d kind-%d events; signaling leaked outside the peers' plans", n, network.KindMediaSignal)
	}
	if n := w1.n.Load(); n == 0 {
		t.Fatal("no 21006 observed on the fetcher's own hub — watcher or fan-out is dead, positive assertions unproven")
	}
	if n := wNil.n.Load(); n != 0 {
		t.Fatalf("hub delivered %d events p-tagged to the stranger — p-scoping on the wire is broken", n)
	}
	if n := w0.n.Load(); n == 0 {
		t.Fatal("the holder's hub carried no signaling traffic; the positive path is unproven")
	}
}

func TestWebrtcNoResponderFallsThroughToHTTP(t *testing.T) {
	cfg := &Config{
		Net:       "relay",
		Relays:    1,
		RelayPins: map[string]int{"ivo": 0},
		Personas:  []PersonaConfig{{Name: "ivo", Card: "webrtc fallthrough probe"}},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	ivo := w.Persona("ivo")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	data, sum := fabricBlob(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = rw.Write(data)
	}))
	defer srv.Close()

	// A wired leg asking a peer that does not exist on the fabric: the
	// who-has window closes unanswered — the same decline shape as an
	// ICE failure at the ladder (a webrtc decline, then the walk), and
	// the honest reach of this harness: a real ICE timeout cannot be
	// produced deterministically on one host, and the lying-server case
	// is already owned by rtc's TestLyingServerFailsHashGate.
	standLeg(t, ivo, func(context.Context, string) []string {
		return []string{strings.Repeat("ab", 32)}
	})
	time.Sleep(500 * time.Millisecond) // the leg's dial window, as above

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))
	defer slog.SetDefault(prev)

	var got struct {
		Source string `json:"source"`
		Path   string `json:"path"`
	}
	if err := ivo.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum, "url": srv.URL}, &got); err != nil {
		t.Fatalf("ivo media.get: %v", err)
	}
	defer func() {
		if got.Path != "" {
			_ = os.Remove(got.Path)
		}
	}()
	if got.Source != "http" {
		t.Fatalf("no-responder fetch reported %q, want the http fallthrough", got.Source)
	}

	// ADR 0038's promise about the silent fall-through: silent to the
	// user, not to the operator — exactly one diagnostics entry per
	// failed attempt, classified. The fetch closure runs inside this
	// very call, so the buffer needs no lock.
	const marker = "media: webrtc tier failed"
	if n := strings.Count(logs.String(), marker); n != 1 {
		t.Fatalf("got %d %q entries, want exactly 1 (log: %s)", n, marker, logs.String())
	}
	if !strings.Contains(logs.String(), "phase=signaling") {
		t.Fatalf("fall-through entry is not classified signaling: %s", logs.String())
	}
}

// TestWebrtcSeedPropagation pins the swarm's growth step — the second
// half of "share what you fetch": a watcher that fetched the blob
// serves the NEXT watcher. ivo's webrtc fetch lands the blob in his own
// media store (the same store OpenServe reads), so the moment it lands
// ivo is as serveable as the original holder; nils's who-has aims at
// IVO and nobody else, so a webrtc-sourced get can only be second-hand
// serving. The ledgers close the loop from both ends: ivo records a
// served session naming nils, and mira's ledger names ivo — the
// original holder never touched the second watcher.
func TestWebrtcSeedPropagation(t *testing.T) {
	cfg := &Config{
		Net:    "relay",
		Relays: 3,
		RelayPins: map[string]int{
			"mira": 0, // the original holder: seeds via her own HTTP tier
			"ivo":  1, // the first watcher: fetches from mira, then serves
			"nils": 2, // the second watcher: may ask IVO only
		},
		Personas: []PersonaConfig{
			{Name: "mira", Card: "webrtc propagation origin"},
			{Name: "ivo", Card: "webrtc first watcher"},
			{Name: "nils", Card: "webrtc second watcher"},
		},
	}
	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer w.Shutdown()

	mira, ivo, nils := w.Persona("mira"), w.Persona("ivo"), w.Persona("nils")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	data, sum := fabricBlob(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = rw.Write(data)
	}))
	defer srv.Close()

	// The holder seeds through her own HTTP tier (the shipped produce
	// path: serving reads the v3 media store, so holding and serving
	// are the same verified fact).
	var seeded struct {
		Source string `json:"source"`
		SHA256 string `json:"sha256"`
	}
	if err := mira.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum, "url": srv.URL}, &seeded); err != nil {
		t.Fatalf("mira seed fetch: %v", err)
	}
	if seeded.Source != "http" {
		t.Fatalf("seed get came from %q, want http", seeded.Source)
	}

	waitForPlan := func(p *Persona, want int) []string {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for {
			control, _ := p.stack.plan()
			if len(control) == want || time.Now().After(deadline) {
				return control
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	// ivo watches: follows the holder, widens his plan, stands his leg
	// aimed at mira, and fetches over webrtc.
	ivo.seedOutbox(mira)
	if err := ivo.ActJSON(ctx, "follow", "add", map[string]any{"pubkey": mira.Pubkey()}, nil); err != nil {
		t.Fatalf("ivo follow mira: %v", err)
	}
	if plan := waitForPlan(ivo, 2); len(plan) != 2 {
		t.Fatalf("ivo control plan %v never widened (fabric precondition)", plan)
	}
	standLeg(t, mira, func(context.Context, string) []string { return nil })
	standLeg(t, ivo, func(context.Context, string) []string { return []string{mira.Pubkey()} })
	time.Sleep(500 * time.Millisecond) // the legs' dial window

	var got struct {
		Source string `json:"source"`
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	hop1Start := time.Now()
	if err := ivo.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum}, &got); err != nil {
		t.Fatalf("ivo media.get: %v", err)
	}
	hop1Ms := time.Since(hop1Start).Milliseconds()
	defer func() {
		if got.Path != "" {
			_ = os.Remove(got.Path)
		}
	}()
	if got.Source != "webrtc" {
		t.Fatalf("ivo fetched from %q, want webrtc — the propagation's first hop never happened", got.Source)
	}

	// nils watches: follows IVO (not the holder), widens his plan to
	// ivo's hub, stands his leg aimed at IVO ONLY. Whatever answers his
	// who-has is the first watcher serving second-hand.
	nils.seedOutbox(ivo)
	if err := nils.ActJSON(ctx, "follow", "add", map[string]any{"pubkey": ivo.Pubkey()}, nil); err != nil {
		t.Fatalf("nils follow ivo: %v", err)
	}
	if plan := waitForPlan(nils, 2); len(plan) != 2 {
		t.Fatalf("nils control plan %v never widened (fabric precondition)", plan)
	}
	standLeg(t, nils, func(context.Context, string) []string { return []string{ivo.Pubkey()} })
	time.Sleep(500 * time.Millisecond)

	var got2 struct {
		Source string `json:"source"`
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	hop2Start := time.Now()
	if err := nils.ActJSON(ctx, "media", "get", map[string]any{"sha256": sum}, &got2); err != nil {
		t.Fatalf("nils media.get: %v", err)
	}
	hop2Ms := time.Since(hop2Start).Milliseconds()
	defer func() {
		if got2.Path != "" {
			_ = os.Remove(got2.Path)
		}
	}()
	if got2.Source != "webrtc" {
		t.Fatalf("nils fetched from %q, want webrtc — the first watcher never became a seeder", got2.Source)
	}
	if got2.SHA256 != sum {
		t.Fatalf("nils get names %s, want %s", got2.SHA256[:12], sum[:12])
	}
	if onDisk, err := os.ReadFile(got2.Path); err != nil || !bytes.Equal(onDisk, data) {
		t.Fatalf("nils's stored bytes differ from served bytes (err %v)", err)
	}

	// The ledgers close the loop from both ends: ivo's own ledger
	// records the served session naming nils (the first watcher served
	// the second), and mira's names ivo — the origin never served the
	// second watcher directly.
	for _, tc := range []struct {
		name      string
		p         *Persona
		requester string
	}{
		{"ivo served nils", ivo, nils.Pubkey()},
		{"mira served ivo", mira, ivo.Pubkey()},
	} {
		rows, err := tc.p.Store().Contributions().ListContributions(ctx)
		if err != nil {
			t.Fatalf("%s contribution ledger: %v", tc.name, err)
		}
		found := false
		for _, row := range rows {
			if row.Kind == repository.ContributionKindBlob && row.Requester == tc.requester && strings.Contains(row.NoteIDs, sum) {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: no blob contribution row naming %s with the served sha — the serve recorder never fired", tc.name, tc.requester[:8])
		}
	}

	// The thesis export: one JSON that reproduces the swarm-growth figure —
	// each hop's watcher, who served it, the transfer wall time, and the
	// serve-ledger rows that close the loop from both ends. Regenerated on
	// every run; the notebook and the charts read it as-is.
	type propHop struct {
		Hop          int    `json:"hop"`
		Watcher      string `json:"watcher"`
		SeededBy     string `json:"seeded_by"`
		Source       string `json:"source"`
		Bytes        int    `json:"bytes"`
		Milliseconds int64  `json:"milliseconds"`
		SHA256       string `json:"sha256"`
	}
	out := struct {
		Generated string    `json:"generated"`
		BlobBytes int       `json:"blob_bytes"`
		ChunkSize int       `json:"chunk_size"`
		Hops      []propHop `json:"hops"`
		Ledgers   []struct {
			Server    string `json:"server"`
			Requester string `json:"requester"`
		} `json:"served_sessions"`
	}{
		Generated: time.Now().Format(time.RFC3339),
		BlobBytes: len(data),
		Hops: []propHop{
			{Hop: 1, Watcher: ivo.Pubkey(), SeededBy: mira.Pubkey(), Source: got.Source, Bytes: len(data), Milliseconds: hop1Ms, SHA256: sum},
			{Hop: 2, Watcher: nils.Pubkey(), SeededBy: ivo.Pubkey(), Source: got2.Source, Bytes: len(data), Milliseconds: hop2Ms, SHA256: sum},
		},
	}
	for _, tc := range []struct {
		p         *Persona
		requester string
	}{
		{ivo, nils.Pubkey()},
		{mira, ivo.Pubkey()},
	} {
		out.Ledgers = append(out.Ledgers, struct {
			Server    string `json:"server"`
			Requester string `json:"requester"`
		}{tc.p.Pubkey(), tc.requester})
	}
	if err := os.MkdirAll(filepath.Join("..", "..", "runs", "webrtc-propagation"), 0o755); err != nil {
		t.Fatalf("mkdir runs/webrtc-propagation: %v", err)
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("marshal propagation export: %v", err)
	}
	if err := os.WriteFile(filepath.Join("..", "..", "runs", "webrtc-propagation", "propagation.json"), raw, 0o644); err != nil {
		t.Fatalf("write propagation export: %v", err)
	}
	t.Logf("webrtc-propagation export written: %d hops, blob %d bytes", len(out.Hops), len(data))
}
