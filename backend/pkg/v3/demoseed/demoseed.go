package demoseed

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// Options carries the only inputs a seed run needs. The caller owns
// both directories: SlotDir must already exist (it is the account slot
// the FFI layer names <dataDir>/<pubkey8>); WorkDir is a scratch dir
// for the scripted personas, deleted by the caller — only the demo
// persona's store survives a seed.
type Options struct {
	SlotDir string
	WorkDir string
}

// Result reports the seeded account and a flat counter table — the
// contract the FFI response and the seed tests read, and deliberately
// numbers rather than blobs: a counter is what "the feature is
// populated" means, and it is what stays comparable across seeds.
type Result struct {
	// Pubkey is the demo account's full npub-hex, derived from the cast
	// mnemonic — identical on every device.
	Pubkey string
	// Counters, e.g. "peerShareSenders", "notifications", "feedRows" —
	// extended by ticket 02's counter table, never by speculation.
	Counters map[string]int
}

// castEntry orders the seeded personas: the demo account first (its
// dir is SlotDir), then the scripted personas (their dirs live under
// WorkDir/stores/<name>).
type castEntry struct {
	name     string
	mnemonic string // pinned — deterministic pubkeys across devices
}

// Seed boots the cast, replays scenario batches, drains the async
// legs, and shuts everything down, leaving SlotDir/hyfae_v3.db as the
// seeded demo account's store. Synchronous FakeNetwork delivery makes
// every non-share ingest complete when its act's Handle returns; the
// debounced kind-8803 trust-share broadcast is the one async leg and
// is drained by polling the demo store's peer matrix — a counter, per
// doctrine, never a sleep.
//
// Clock: the rating module clock is stepped by whole days between
// batches so trust evidence carries real age variety (wot decay floors
// to days), then restored. trust shares fire TrustShareDebounce after
// a rating burst, so the var is shrunk BEFORE any engine boots and
// likewise restored — hy_demo_seed runs inside the app process and the
// next hy_init must find both vars at production values.
func Seed(ctx context.Context, opts Options) (Result, error) {
	if opts.SlotDir == "" || opts.WorkDir == "" {
		return Result{}, fmt.Errorf("demoseed: SlotDir and WorkDir are required")
	}

	origNow := rating.Now
	origDebounce := rating.TrustShareDebounce
	defer func() {
		rating.Now = origNow
		rating.TrustShareDebounce = origDebounce
	}()
	rating.TrustShareDebounce = 20 * time.Millisecond
	anchor := time.Now()
	// The earliest batch day must be the clock BEFORE the first engine
	// constructs: Provision wires SetNow from the var at boot
	// (rating.go:198/:214).
	batches := scenario()
	setClockDay(anchor, batches[0].DayOffset)

	net := &enginetest.FakeNetwork{}
	// The boot barrier (fakenetwork.go ArmBootBuffer): engines boot
	// sequentially, an early engine's boot publish must still reach the
	// later ones — buffer until the last registers, then release.
	net.ArmBootBuffer()
	defer net.ReleaseBoot() // no-op after the explicit release; harmless if booting failed early

	cast := map[string]*persona{}
	var order []*persona
	for _, e := range castEntries() {
		dir := filepath.Join(opts.WorkDir, "stores", e.name)
		if e.name == demoName {
			dir = opts.SlotDir
		}
		p, err := bootPersona(e.name, e.mnemonic, dir, net)
		if err != nil {
			for _, q := range order {
				q.close(ctx)
			}
			return Result{}, err
		}
		cast[e.name] = p
		order = append(order, p)
		net.Register(p.eng)
	}
	defer func() {
		// Reverse-order shutdown, engine before store per Persona.close.
		for i := len(order) - 1; i >= 0; i-- {
			order[i].close(ctx)
		}
	}()
	net.ReleaseBoot()

	reg := &registry{posts: map[string][]string{}}
	// The media fixtures' bytes pre-stage into the registry so a put
	// act's @png ref can expand without touching the filesystem.
	reg.pngs = map[string][]byte{}
	reg.media = map[string]map[string]any{}
	for _, f := range mediaFixtures {
		reg.pngs[f.name] = mediaPNG(f)
	}
	for _, b := range batches {
		setClockDay(anchor, b.DayOffset)
		if err := runBatch(ctx, cast, reg, b); err != nil {
			return Result{}, err
		}
	}
	// Reads during the drain and every read the app later performs
	// compute against real now — the same "decay to read-now" rule the
	// live engine applies (rating.go:496 area).
	setClockDay(anchor, 0)

	demo := cast[demoName]
	if err := seedDiscoveryRing(ctx, demo, cast); err != nil {
		return Result{}, err
	}
	if err := drainTrustShares(ctx, demo, expectShareSenders(cast)); err != nil {
		return Result{}, err
	}
	if err := drainProfiles(ctx, demo, cast); err != nil {
		return Result{}, err
	}

	counters, err := collectCounters(ctx, cast, demo)
	if err != nil {
		return Result{}, err
	}
	return Result{Pubkey: demo.pubkey(), Counters: counters}, nil
}

// drainTrustShares waits until the demo store's peer matrix holds rows
// from every persona the scenario expects to have shared, bounded by a
// hard deadline: the broadcast fires on a (now short) timer after each
// rating burst, so the wait is genuine but must never hang a seed.
func drainTrustShares(ctx context.Context, demo *persona, senders []string) error {
	want := map[string]bool{}
	for _, s := range senders {
		want[s] = true
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		cells, err := demo.store.WoT().LoadPeerCells(ctx)
		if err != nil {
			return fmt.Errorf("demoseed: drain: read peer matrix: %w", err)
		}
		got := map[string]bool{}
		for _, cell := range cells {
			got[cell.Sender] = true
		}
		missing := []string{}
		for s := range want {
			if !got[s] {
				missing = append(missing, s)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("demoseed: trust shares never arrived from: %s", strings.Join(missing, ", "))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// drainProfiles waits until the demo store holds a name for every cast
// member, bounded by a hard deadline. profile.set saves the AUTHOR's
// own row synchronously but signs and publishes the kind-0 event on a
// goroutine (profile.go's enqueue-not-send rule), so a peer's ingest -
// where the demo learns the names - is real-but-async, and reading the
// demo store cold after the batches could beat it. Same settle-window
// discipline as drainTrustShares: genuine wait, never a hang. With no
// names the demo's cards render pubkey prefixes (ticket 08 found them
// in the first seeded run's home feed).
func drainProfiles(ctx context.Context, demo *persona, cast map[string]*persona) error {
	deadline := time.Now().Add(30 * time.Second)
	for {
		missing := []string{}
		for name, p := range cast {
			payload, err := json.Marshal(map[string]any{"pubkey": p.pubkey()})
			if err != nil {
				return fmt.Errorf("demoseed: drain profiles: marshal profile.get: %w", err)
			}
			out, err := demo.eng.Handle(ctx, "profile", "get", payload)
			if err != nil {
				return fmt.Errorf("demoseed: drain profiles: profile.get: %w", err)
			}
			var resp struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(out, &resp); err != nil {
				return fmt.Errorf("demoseed: drain profiles: read profile.get: %w", err)
			}
			if resp.Name == "" {
				missing = append(missing, name)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("demoseed: profiles never arrived for: %s", strings.Join(missing, ", "))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// collectCounters reads the seeded demo store (through its own
// repository handles — the same source the app's reads will hit after
// boot) and turns "populated" into numbers.
func collectCounters(ctx context.Context, cast map[string]*persona, demo *persona) (map[string]int, error) {
	cells, err := demo.store.WoT().LoadPeerCells(ctx)
	if err != nil {
		return nil, fmt.Errorf("demoseed: counters: read peer matrix: %w", err)
	}
	senders := map[string]bool{}
	for _, cell := range cells {
		senders[cell.Sender] = true
	}

	nots, err := demo.store.Notifications().List(ctx, demo.pubkey(), false, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("demoseed: counters: list notifications: %w", err)
	}

	// Read-op counters go through the demo engine's own Handle — the
	// exact dispatch the app's reads will take after boot, so a counter
	// here means the surface renders, not just that rows exist.
	feedRows, err := readFeed(ctx, demo)
	if err != nil {
		return nil, err
	}
	reposts, repostedBySelf := 0, 0
	for _, row := range feedRows {
		if row.RepostCount > 0 {
			reposts++
		}
		if row.RepostedBySelf {
			repostedBySelf++
		}
	}

	postIDs := make([]string, 0, len(feedRows))
	for _, row := range feedRows {
		postIDs = append(postIDs, row.ID)
	}
	labeled, err := countLabeledPosts(ctx, demo, postIDs)
	if err != nil {
		return nil, err
	}

	// The objects feature's counters (grilling Q1-Q3): link posts carry
	// r tags (note_urls), media posts carry imeta hashes
	// (media_attachments) — what "the feature populated" means here,
	// read through the same repository reads the app performs.
	var linkPosts, mediaPosts int
	for _, id := range postIDs {
		note, err := demo.store.Notes().Get(ctx, id)
		if err != nil {
			continue
		}
		if len(note.URLs) > 0 {
			linkPosts++
		}
		if len(note.Media) > 0 {
			mediaPosts++
		}
	}

	var dmConversations int
	if out, err := demo.eng.Handle(ctx, "dm", "conversations", []byte("{}")); err != nil {
		return nil, fmt.Errorf("demoseed: counters: dm.conversations: %w", err)
	} else {
		var resp struct {
			Conversations []json.RawMessage `json:"conversations"`
		}
		if err := json.Unmarshal(out, &resp); err != nil {
			return nil, fmt.Errorf("demoseed: counters: read dm.conversations: %w", err)
		}
		dmConversations = len(resp.Conversations)
	}

	return map[string]int{
		"peerShareSenders": len(senders),
		"notifications":    len(nots),
		"feedRows":         len(feedRows),
		"reposts":          reposts,
		"repostedBySelf":   repostedBySelf,
		"labeledPosts":     labeled,
		"dmConversations":  dmConversations,
		"linkPosts":        linkPosts,
		"mediaPosts":       mediaPosts,
	}, nil
}

// feedRow mirrors PostWithEngagement's engagement fields just far
// enough for the counters (post.go:632).
type feedRow struct {
	ID             string `json:"-"`
	RepostCount    int    `json:"repostCount"`
	RepostedBySelf bool   `json:"repostedBySelf"`
}

// readFeed runs the demo's own feed read — trust-ranked, all held
// notes — and returns its rows.
func readFeed(ctx context.Context, demo *persona) ([]feedRow, error) {
	// The unscoped "All" feed is gone (materialized-pools spec, owner
	// decision 2026-12-02). The home surface's contract is the union of
	// followed authors and subscribed tags; post.feed composes Authors
	// with Tag as an intersection, so the union is two reads merged
	// client-side — exactly what the app's home provider does.
	// Authors: the scenario's follow graph. Tags: the acts' own create
	// payloads, walked once per counters run (cheap, and it cannot
	// drift from the scenario the way a hand-copied tag list would).
	list, err := demo.eng.Handle(ctx, "follow", "list", []byte("{}"))
	if err != nil {
		return nil, fmt.Errorf("demoseed: counters: follow.list: %w", err)
	}
	var follows struct {
		Pubkeys []string `json:"pubkeys"`
	}
	if err := json.Unmarshal(list, &follows); err != nil {
		return nil, fmt.Errorf("demoseed: counters: read follow.list: %w", err)
	}

	tags := ScenarioTags()

	type feedRead struct {
		Posts []struct {
			Note struct {
				ID string
			}
			RepostCount    int  `json:"repostCount"`
			RepostedBySelf bool `json:"repostedBySelf"`
		} `json:"posts"`
	}
	read := func(payload map[string]any) ([]feedRow, error) {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("demoseed: counters: marshal feed request: %w", err)
		}
		out, err := demo.eng.Handle(ctx, "post", "feed", raw)
		if err != nil {
			return nil, fmt.Errorf("demoseed: counters: post.feed: %w", err)
		}
		var resp feedRead
		if err := json.Unmarshal(out, &resp); err != nil {
			return nil, fmt.Errorf("demoseed: counters: read post.feed: %w", err)
		}
		rows := make([]feedRow, 0, len(resp.Posts))
		for _, p := range resp.Posts {
			rows = append(rows, feedRow{ID: p.Note.ID, RepostCount: p.RepostCount, RepostedBySelf: p.RepostedBySelf})
		}
		return rows, nil
	}

	byID := map[string]feedRow{}
	var rows []feedRow
	merge := func(batch []feedRow) {
		for _, row := range batch {
			if _, dup := byID[row.ID]; dup {
				continue
			}
			byID[row.ID] = row
			rows = append(rows, row)
		}
	}
	if len(follows.Pubkeys) > 0 {
		batch, err := read(map[string]any{"limit": 200, "authors": follows.Pubkeys})
		if err != nil {
			return nil, err
		}
		merge(batch)
	}
	if len(tags) > 0 {
		batch, err := read(map[string]any{"limit": 200, "tags": tags})
		if err != nil {
			return nil, err
		}
		merge(batch)
	}
	return rows, nil
}

// countLabeledPosts runs the report sweep over the feed's post ids and
// counts posts the moderation verdict gives any tier to.
func countLabeledPosts(ctx context.Context, demo *persona, postIDs []string) (int, error) {
	if len(postIDs) == 0 {
		return 0, nil
	}
	payload, err := json.Marshal(map[string]any{"postIds": postIDs})
	if err != nil {
		return 0, fmt.Errorf("demoseed: counters: marshal postLabelsBatch: %w", err)
	}
	out, err := demo.eng.Handle(ctx, "moderation", "postLabelsBatch", payload)
	if err != nil {
		return 0, fmt.Errorf("demoseed: counters: moderation.postLabelsBatch: %w", err)
	}
	var resp struct {
		Posts []struct {
			Applied []json.RawMessage `json:"applied"`
			Prompt  []json.RawMessage `json:"prompt"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return 0, fmt.Errorf("demoseed: counters: read postLabelsBatch: %w", err)
	}
	n := 0
	for _, p := range resp.Posts {
		if len(p.Applied)+len(p.Prompt) > 0 {
			n++
		}
	}
	return n, nil
}

// workdirEmpty is used by tests to assert Seed leaves no state outside
// the two directories it was handed.
func workdirStores(workDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(workDir, "stores"))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

// SeedVersion stamps the showcase content's shape — the same constant
// the FFI seeder stamps beside the born-purged marker and reads to
// answer "is this slot current for this build". It lives here because
// two writers own it: the in-app seeders (native and js) and the
// demoseed-ship build tool that produces the shippable artifact. Bump
// it when the scenario changes in a way an old slot cannot grow into
// (removed modules, retired content): a slot whose marker is missing
// or old is rewritten on the next tap of the picker row.
const SeedVersion = 3

// SeedMarkerName is the slot file carrying SeedVersion.
const SeedMarkerName = "hyfae-demo-seed"
