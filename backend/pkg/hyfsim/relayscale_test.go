package hyfsim

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestRelayScaleResilience is the showcase's scale sibling: ONE HUNDRED
// hubs, ONE HUNDRED personas, every persona on its own hub, and a mixed
// follow graph — some users follow one author, some five, some follow
// nobody at all — so the resilience question is asked at a size where the
// answers stop being anecdotes. The run is on-demand (HYFSIM_SCALE=1)
// because a boot of a hundred engines is minutes, not the seconds the
// default suite budgets; the exports land in runs/relayscale/ as a
// dynamic GEXF and a report JSON with the per-beat timings, the
// recovery table, and the memory the run paid.
//
// The mix, deterministic (an LCG, seeded): personas 0-19 are authors,
// 20-99 are readers. Reader i follows 1+(i%5) authors chosen round-robin
// from the author block, and every 17th reader follows nobody — the
// loners whose recovery rides the ladder alone. The beats: boot, the
// reconciliation wave, the authors' posts and the readers' holds, then
// five hubs killed in a stagger — the victims are five readers (never
// authors), each pre-seeded with two spare-hub rungs from the hub block
// nobody lives on — and the report counts who recovered and how long it
// took, bucketed by follow count.
func TestRelayScaleResilience(t *testing.T) {
	if os.Getenv("HYFSIM_SCALE") == "" {
		t.Skip("scale run: set HYFSIM_SCALE=1 (a hundred engines boot in minutes, not the suite's seconds)")
	}

	const hubs = 100
	const users = 100
	const authors = 20
	const kills = 5

	// The deterministic mix: an LCG over a fixed seed keeps the follow
	// graph identical between runs, so two reports differ only by timing.
	lcgSeed := uint32(20261119)
	lcg := func(n int) int {
		lcgSeed = lcgSeed*1664525 + 1013904223
		return int(lcgSeed>>16) % n
	}

	cfg := &Config{
		Net:           "relay",
		Relays:        hubs,
		BackfillSweep: 200 * time.Millisecond,
	}
	relayPins := map[string]int{}
	var personas []PersonaConfig
	for i := 0; i < users; i++ {
		_ = i
		name := "u" + fmt.Sprintf("%03d", i)
		relayPins[name] = i
		personas = append(personas, PersonaConfig{Name: name, Card: "relay scale"})
	}
	cfg.RelayPins = relayPins
	cfg.Personas = personas

	var memBefore runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&memBefore)
	bootStart := time.Now()

	w, err := NewWorld(cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewWorld(%d hubs, %d personas): %v", hubs, users, err)
	}
	defer w.Shutdown()
	bootSeconds := time.Since(bootStart).Seconds()

	ctx := context.Background()
	started := time.Now()
	elapsed := func() float64 { return time.Since(started).Seconds() }

	type event struct {
		At     float64 `json:"at"`
		Name   string  `json:"event"`
		Detail any     `json:"detail,omitempty"`
	}
	var mu sync.Mutex
	var events []event
	record := func(name string, detail any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, event{At: elapsed(), Name: name, Detail: detail})
	}
	record("booted", map[string]any{
		"hubs": hubs, "personas": users, "boot_seconds": bootSeconds,
	})

	// The sampler: one pass a second over every persona's connection
	// state — at this size the per-second cadence still yields several
	// samples per beat while keeping the export bounded.
	var samples []scaleSample
	stop := make(chan struct{})
	samplerDone := make(chan struct{})
	go func() {
		defer close(samplerDone)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				now := elapsed()
				mu.Lock()
				for _, p := range w.Personas() {
					if p.stack == nil {
						continue
					}
					connected := map[string]bool{}
					for _, id := range p.stack.conn.ConnectedRelayIDs() {
						connected[id] = true
					}
					for _, r := range w.fabric.relays {
						if !connected[r.ID] {
							continue
						}
						samples = append(samples, scaleSample{
							at: now, persona: p.Name, relayID: r.ID,
							connected: true,
							temporary: p.stack.view.IsTemporary(r.ID),
							degraded:  p.stack.view.Health(r.ID).Degraded,
						})
					}
				}
				mu.Unlock()
			}
		}
	}()

	personaOf := func(i int) *Persona {
		name := "u" + fmt.Sprintf("%03d", i)
		p := w.Persona(name)
		if p == nil {
			t.Fatalf("persona %q missing", name)
		}
		return p
	}

	// ── The mixed follow graph. ──
	// Authors 0-19 publish; readers 20-99 follow 1-5 of them round-robin
	// with an LCG shuffle, and every 17th reader follows nobody. The mix
	// is the point: the report buckets the recovery by follow count, so
	// the same run answers "does resilience depend on how connected you
	// were" with numbers.
	var follows [][2]string
	readerFollowCounts := map[string]int{}
	for i := authors; i < users; i++ {
		reader := personaOf(i)
		if i%17 == 0 {
			readerFollowCounts[reader.Name] = 0
			continue // the loner: no follows, one hub, the ladder's own client
		}
		count := 1 + lcg(5)
		readerFollowCounts[reader.Name] = count
		for n := 0; n < count; n++ {
			authorIdx := (i*7 + n*13 + lcg(authors)) % authors
			author := personaOf(authorIdx)
			edge(t, reader, author)
			follows = append(follows, [2]string{reader.Name, author.Name})
		}
	}
	record("follows_seeded", map[string]any{
		"edges": len(follows),
		"mix":   "readers follow 1-5 authors; every 17th reader follows nobody",
	})

	// The loners and the victims need ladder rungs: two spare-hub lists
	// each (hubs users..hubs-1 — the block nobody lives on), seeded
	// view-side so the plan stays blind to them until the whole plan
	// fails. Every non-author gets the rungs; the kills pick five
	// readers, whose recovery then rides the ladder deterministically.
	for i := authors; i < users; i++ {
		p := personaOf(i)
		p.seedOutbox(personaOf(users - 1 - (i % 10)))
		p.seedOutbox(personaOf(users - 1 - ((i + 5) % 10)))
	}

	// ── The reconciliation wave. ──
	// The followers' plans gain the authors' hubs; the sampler catches
	// the green edges appearing. The wait is on a sample: two passes in
	// which the reconciled count stops growing.
	reconcileStart := time.Now()
	stable := 0
	prev := -1
	for elapsed() < 45 && stable < 2 {
		time.Sleep(2 * time.Second)
		connected := 0
		for i := authors; i < users; i++ {
			p := personaOf(i)
			for _, id := range p.stack.conn.ConnectedRelayIDs() {
				if hubIndex := hubIndexOf(w, id); hubIndex < authors {
					connected++
					break
				}
			}
		}
		if connected == prev {
			stable++
		} else {
			stable = 0
		}
		prev = connected
	}
	reconciled := prev
	record("reconciled", map[string]any{
		"readers_on_author_hubs": reconciled,
		"of":                     users - authors,
		"seconds":                time.Since(reconcileStart).Seconds(),
	})

	// ── The content wave. ──
	// Twenty authors, two roots each; the readers' holds are counted,
	// not waited for one-by-one — at this size the wave is a percentile,
	// not a certainty.
	postStart := time.Now()
	rootIDs := make([][]string, authors)
	for i := 0; i < authors; i++ {
		author := personaOf(i)
		for n := 0; n < 2; n++ {
			rootIDs[i] = append(rootIDs[i], posted(t, author,
				fmt.Sprintf("scale root %d by %s", n, author.Name)))
		}
	}
	holdsSeen := 0
	for _, ids := range rootIDs {
		for _, id := range ids {
			for i := authors; i < users; i++ {
				if holdsPost(t, personaOf(i), id) {
					holdsSeen++
				}
			}
		}
	}
	record("content_flowed", map[string]any{
		"posts":        authors * 2,
		"reader_holds": holdsSeen,
		"seconds":      time.Since(postStart).Seconds(),
	})

	// ── The kills: five readers' hubs, staggered. ──
	// Each victim's whole plan dies with its hub; the ladder lands them
	// on their seeded spare rungs. The report counts the recoveries and
	// the seconds each took, bucketed by the victim's follow count.
	type recovery struct {
		Persona     string  `json:"persona"`
		Follows     int     `json:"follows"`
		FromHub     int     `json:"from_hub"`
		Recovered   bool    `json:"recovered"`
		Seconds     float64 `json:"seconds"`
		FallbackHub int     `json:"fallback_hub"`
	}
	var recoveries []recovery
	killedHubs := map[int]bool{}
	for k := 0; k < kills; k++ {
		victimIdx := authors + 3 + k*11 // spread across the reader block
		victim := personaOf(victimIdx)
		victimHub := victimIdx
		killedHubs[victimHub] = true
		killAt := time.Now()
		record("kill_hub", map[string]any{"hub": victimHub, "persona": victim.Name})
		if err := w.ApplyRelayCommand(RelayCommand{Operation: "stop", Hub: victimHub}); err != nil {
			t.Fatalf("stop hub %d: %v", victimHub, err)
		}
		// Two publishes give the failover service its two failed dials;
		// the ladder lands the victim on a spare rung.
		for n := 0; n < 2; n++ {
			if _, err := victim.Act(ctx, "post", "create", jsonBytes(t, map[string]any{
				"content": fmt.Sprintf("%s's post while hub %d is down %d", victim.Name, victimHub, n),
				"tags":    []string{"scale"},
			})); err != nil {
				t.Fatalf("%s publish while home is down: %v", victim.Name, err)
			}
		}
		recovered := false
		fallback := -1
		for wait := 0; wait < 30; wait += 2 {
			time.Sleep(2 * time.Second)
			for _, id := range victim.stack.conn.ConnectedRelayIDs() {
				if hubIndexOf(w, id) != victimHub {
					recovered = true
					fallback = hubIndexOf(w, id)
				}
			}
			if recovered {
				break
			}
		}
		recoveries = append(recoveries, recovery{
			Persona:     victim.Name,
			Follows:     readerFollowCounts[victim.Name],
			FromHub:     victimHub,
			Recovered:   recovered,
			Seconds:     time.Since(killAt).Seconds(),
			FallbackHub: fallback,
		})
	}
	recoveredCount := 0
	for _, r := range recoveries {
		if r.Recovered {
			recoveredCount++
		}
	}
	record("kill_wave_complete", map[string]any{
		"kills":     kills,
		"recovered": recoveredCount,
	})

	// The control group: the untouched authors keep posting and their
	// readers keep reading while the kills run — the network around the
	// failure never stopped.
	controlPost := posted(t, personaOf(0), "scale control post, published during the kill wave")
	controlReads := 0
	for i := authors; i < users; i++ {
		if holdsPost(t, personaOf(i), controlPost) {
			controlReads++
		}
	}
	record("control_wave", map[string]any{
		"control_reads": controlReads,
	})

	// ── The export. ──
	time.Sleep(2 * time.Second)
	close(stop)
	<-samplerDone

	var memAfter runtime.MemStats
	runtime.ReadMemStats(&memAfter)

	report := map[string]any{
		"scale":         map[string]any{"hubs": hubs, "personas": users, "authors": authors},
		"boot_seconds":  bootSeconds,
		"follows":       follows,
		"reconciled":    reconciled,
		"reader_holds":  holdsSeen,
		"recoveries":    recoveries,
		"recovered":     recoveredCount,
		"control_reads": controlReads,
		"memory": map[string]any{
			"heap_before_mb": float64(memBefore.HeapAlloc) / 1e6,
			"heap_after_mb":  float64(memAfter.HeapAlloc) / 1e6,
			"sys_mb":         float64(memAfter.Sys) / 1e6,
		},
		"note": "times are seconds from world boot; topology.gexf renders the same run",
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}

	dir := filepath.Join("..", "..", "runs", "relayscale")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir export: %v", err)
	}
	gexf := buildScaleGEXF(w, follows, samples, killedHubs, elapsed())
	if err := os.WriteFile(filepath.Join(dir, "topology.gexf"), []byte(gexf), 0o644); err != nil {
		t.Fatalf("write gexf: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), data, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	t.Logf("exported runs/relayscale/topology.gexf and report.json: boot %.1fs, reconciled %d/%d, holds %d, recoveries %d/%d",
		bootSeconds, reconciled, users-authors, holdsSeen, recoveredCount, kills)
}

// hubIndexOf resolves a relay URL to its hub index, or -1.
func hubIndexOf(w *World, relayID string) int {
	for i, r := range w.fabric.relays {
		if r.ID == relayID {
			return i
		}
	}
	return -1
}

// scaleSample is the sampler's per-persona-relay row for the scale run.
type scaleSample struct {
	at        float64
	persona   string
	relayID   string
	connected bool
	temporary bool
	degraded  bool
}

// buildScaleGEXF renders the scale run as a dynamic GEXF: the same shape
// the showcase uses, sized for a hundred islands knitting themselves
// together and five of them dying.
func buildScaleGEXF(w *World, follows [][2]string, samples []scaleSample,
	kills map[int]bool, endTime float64) string {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<gexf xmlns="http://gexf.net/1.2" version="1.2" xmlns:viz="http://gexf.net/1.2/viz">` + "\n")
	b.WriteString(fmt.Sprintf("  <meta lastmodifieddate=\"%s\">\n", time.Now().UTC().Format("2006-01-02")))
	b.WriteString("    <creator>hyfae relay-resilience sim</creator>\n")
	b.WriteString("    <description>Relay resilience at scale: a hundred hubs, a hundred users on a hundred of them, a mixed follow graph, five hubs killed in a stagger. Edge spells are the sim's real connection intervals.</description>\n")
	b.WriteString("  </meta>\n")
	b.WriteString(fmt.Sprintf("  <graph defaultedgetype=\"directed\" mode=\"dynamic\" timeformat=\"double\" start=\"0\" end=\"%s\">\n", strconv.FormatFloat(endTime, 'f', 2, 64)))

	b.WriteString("    <attributes class=\"node\">\n")
	b.WriteString("      <attribute id=\"0\" title=\"type\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"1\" title=\"alive\" type=\"boolean\"/>\n")
	b.WriteString("      <attribute id=\"2\" title=\"home hub\" type=\"string\"/>\n")
	b.WriteString("    </attributes>\n")
	b.WriteString("    <attributes class=\"edge\">\n")
	b.WriteString("      <attribute id=\"0\" title=\"kind\" type=\"string\"/>\n")
	b.WriteString("      <attribute id=\"1\" title=\"temporary fallback\" type=\"boolean\"/>\n")
	b.WriteString("      <attribute id=\"2\" title=\"degraded\" type=\"boolean\"/>\n")
	b.WriteString("    </attributes>\n")

	b.WriteString("    <nodes>\n")
	hubIndex := func(relayID string) int { return hubIndexOf(w, relayID) }
	for _, p := range w.Personas() {
		b.WriteString(fmt.Sprintf("      <node id=\"p:%s\" label=\"%s\">\n", p.Name, p.Name))
		b.WriteString("        <attvalues>\n")
		b.WriteString("          <attvalue for=\"0\" value=\"persona\"/>\n")
		b.WriteString(fmt.Sprintf("          <attvalue for=\"2\" value=\"hub%d\"/>\n", hubIndex(p.home.ID)))
		b.WriteString("        </attvalues>\n")
		b.WriteString("        <viz:color r=\"84\" g=\"110\" b=\"122\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	for i := range w.fabric.relays {
		b.WriteString(fmt.Sprintf("      <node id=\"r:%d\" label=\"hub%d\">\n", i, i))
		b.WriteString("        <attvalues>\n")
		b.WriteString("          <attvalue for=\"0\" value=\"relay\"/>\n")
		if kills[i] {
			b.WriteString("          <attvalue for=\"1\" value=\"false\"/>\n")
		} else {
			b.WriteString("          <attvalue for=\"1\" value=\"true\"/>\n")
		}
		b.WriteString("        </attvalues>\n")
		b.WriteString("        <viz:color r=\"249\" g=\"168\" b=\"37\" a=\"1\"/>\n")
		b.WriteString("      </node>\n")
	}
	b.WriteString("    </nodes>\n")

	b.WriteString("    <edges>\n")
	edgeID := 0
	nextEdge := func() string { edgeID++; return fmt.Sprintf("e%d", edgeID) }
	for _, f := range follows {
		b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"p:%s\" weight=\"1\">\n", nextEdge(), f[0], f[1]))
		b.WriteString("        <attvalues><attvalue for=\"0\" value=\"follows\"/></attvalues>\n")
		b.WriteString("        <viz:color r=\"158\" g=\"158\" b=\"158\" a=\"0.5\"/>\n")
		b.WriteString("      </edge>\n")
	}
	for _, p := range w.Personas() {
		if i := hubIndex(p.home.ID); i >= 0 {
			b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"r:%d\" weight=\"0.5\">\n", nextEdge(), p.Name, i))
			b.WriteString("        <attvalues><attvalue for=\"0\" value=\"pinned\"/></attvalues>\n")
			b.WriteString("        <viz:color r=\"192\" g=\"192\" b=\"192\" a=\"0.4\"/>\n")
			b.WriteString("      </edge>\n")
		}
	}

	type scalePair struct{ persona, relayID string }
	byPair := map[scalePair][]scaleSample{}
	for _, s := range samples {
		if hubIndex(s.relayID) < 0 {
			continue
		}
		k := scalePair{s.persona, s.relayID}
		byPair[k] = append(byPair[k], s)
	}
	keys := make([]scalePair, 0, len(byPair))
	for k := range byPair {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].persona != keys[j].persona {
			return keys[i].persona < keys[j].persona
		}
		return keys[i].relayID < keys[j].relayID
	})
	for _, k := range keys {
		pair := byPair[k]
		sort.Slice(pair, func(i, j int) bool { return pair[i].at < pair[j].at })
		relayIdx := hubIndex(k.relayID)
		// One spell per maximal connected run: the sampler's per-second
		// cadence makes a two-second gap the drop boundary.
		var spells [][2]float64
		start, last := pair[0].at, pair[0].at
		for _, s := range pair[1:] {
			if s.at-last > 2.5 {
				spells = append(spells, [2]float64{start, last})
				start = s.at
			}
			last = s.at
		}
		spells = append(spells, [2]float64{start, last})
		b.WriteString(fmt.Sprintf("      <edge id=\"%s\" source=\"p:%s\" target=\"r:%d\" weight=\"2\">\n", nextEdge(), k.persona, relayIdx))
		b.WriteString("        <attvalues><attvalue for=\"0\" value=\"connected\"/></attvalues>\n")
		b.WriteString("        <spells>\n")
		for _, sp := range spells {
			b.WriteString(fmt.Sprintf("          <spell start=\"%.2f\" end=\"%.2f\"/>\n", sp[0], sp[1]))
		}
		b.WriteString("        </spells>\n")
		b.WriteString("        <viz:color r=\"46\" g=\"125\" b=\"50\" a=\"0.7\"/>\n")
		b.WriteString("      </edge>\n")
	}
	b.WriteString("    </edges>\n")
	b.WriteString("  </graph>\n</gexf>\n")
	return b.String()
}
