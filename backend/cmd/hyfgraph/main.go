// Command hyfgraph turns a finished hyfsim run directory into graph files that
// Gephi (or any other network-analysis tool) can open: who interacted with
// whom, over which relay hub, how the wiki and the fact-check layer wired
// personas to content, and how the trust view moved across the run.
//
// It reads only the on-disk artifacts of a run - events.jsonl, run.yaml,
// state.json, snapshots/*.json and (optionally) metrics.json - so it works on
// a run that finished days ago and never boots an engine or opens a store.
//
// Run directly:
//
//	go run ./cmd/hyfgraph runs/relayfanout
//	go run ./cmd/hyfgraph -out /tmp/gephi runs/relayrun runs/relayfanout
//
// Each rundir yields, in <rundir>/gephi (or -out): a persona-interaction graph,
// a persona-to-content bipartite graph and a snapshot-derived trust graph, each
// as a CSV table pair plus a dynamic GEXF with per-turn timestamps, plus a
// README with the import steps and the counts it emitted.
//
// The CSVs come in two shapes: one row per answered act, and one row per node
// pair with the act count as weight. The GEXF files carry the folded shape,
// because that is what a tool that keys edges by endpoint pair will show anyway
// - see collapse.go.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

func main() {
	out := flag.String("out", "", "directory for the graph files (default: <rundir>/gephi; only valid for one rundir)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: hyfgraph [-out dir] <rundir> [<rundir> ...]")
		fmt.Fprintln(os.Stderr, "  reads <rundir>/{events.jsonl,run.yaml,state.json,snapshots/} and writes Gephi-importable graphs")
		flag.PrintDefaults()
	}
	flag.Parse()
	dirs := flag.Args()
	if len(dirs) == 0 || (len(dirs) > 1 && *out != "") {
		flag.Usage()
		os.Exit(2)
	}
	for _, dir := range dirs {
		if err := export(dir, *out); err != nil {
			fmt.Fprintf(os.Stderr, "hyfgraph: %s: %v\n", dir, err)
			os.Exit(1)
		}
	}
}

// export builds every graph for one rundir and writes the files, printing a
// one-line-per-file summary so a regeneration is self-documenting in a shell.
func export(runDir, outDir string) error {
	if outDir == "" {
		outDir = filepath.Join(runDir, "gephi")
	}
	g, err := extract(runDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	written := []string{}
	write := func(name string, fn func(string) error) error {
		path := filepath.Join(outDir, name)
		if err := fn(path); err != nil {
			return err
		}
		written = append(written, name)
		return nil
	}

	if err := write("nodes.csv", func(p string) error { return writeNodeTable(p, g.personaNodes()) }); err != nil {
		return err
	}
	if err := write("edges.csv", func(p string) error { return writeEdgeTable(p, g.interactions.edges) }); err != nil {
		return err
	}
	if err := write("edges_aggregated.csv", func(p string) error {
		return writeEdgeTable(p, aggregate(g.interactions.edges, g.lastTurn))
	}); err != nil {
		return err
	}
	if err := write("edges_pairs.csv", func(p string) error {
		return writeEdgeTable(p, g.interactionPairs)
	}); err != nil {
		return err
	}
	if err := write("interactions.gexf", func(p string) error {
		return writeGEXF(p, g.interactionGraph())
	}); err != nil {
		return err
	}

	if err := write("content_nodes.csv", func(p string) error { return writeNodeTable(p, g.contentNodes()) }); err != nil {
		return err
	}
	if err := write("content_edges.csv", func(p string) error { return writeEdgeTable(p, g.content.edges) }); err != nil {
		return err
	}
	if err := write("content_pairs.csv", func(p string) error { return writeEdgeTable(p, g.contentPairs) }); err != nil {
		return err
	}
	if err := write("content.gexf", func(p string) error { return writeGEXF(p, g.contentGraph()) }); err != nil {
		return err
	}

	if err := write("trust_edges.csv", func(p string) error { return writeEdgeTable(p, g.trust) }); err != nil {
		return err
	}
	if err := write("trust.gexf", func(p string) error { return writeGEXF(p, g.trustGraph()) }); err != nil {
		return err
	}
	if err := write("README.md", func(p string) error { return os.WriteFile(p, []byte(g.readme(outDir)), 0o644) }); err != nil {
		return err
	}

	fmt.Printf("%s -> %s\n", runDir, outDir)
	for _, name := range written {
		fmt.Printf("  %s\n", name)
	}
	fmt.Printf("  %d personas; %d interaction acts over %d pairs, %d content acts over %d pairs (%d content nodes), %d trust intervals\n",
		len(g.personas), len(g.interactions.edges), len(g.interactionPairs),
		len(g.content.edges), len(g.contentPairs), len(g.posts), len(g.trust))
	return nil
}

// runMeta is everything the exporter reads out of a rundir before it looks at
// any event: the cast and its home hubs, the pubkey roster and the snapshot
// cadence.
type runMeta struct {
	dir       string
	cfg       *hyfsim.Config
	personas  []string // cast order, as run.yaml lists it
	hub       map[string]int
	hubURLs   []string
	relayMode bool
	lastTurn  int
}

// extractedGraph is the full extraction for one run: identity maps plus the
// three edge families.
type extractedGraph struct {
	runMeta
	maxTurn      int
	interactions *edgeSet
	content      *edgeSet
	trust        []*edge
	// interactionPairs and contentPairs are the same acts folded to one edge per
	// directed pair, and are what the two GEXF files carry: Gephi keeps a single
	// edge per pair whatever the file offers it, so folding here is what decides
	// whether the act count survives the import or is lost to its own merge.
	interactionPairs []*edge
	contentPairs     []*edge
	// posts indexes the bipartite half: post ids and wiki dTags seen in the run.
	posts map[string]*contentNode
	// snapshots is how many snapshot files the run wrote, for the README.
	snapshots int
	// rejected is the count of acts the engine refused outright; they are in no
	// graph and the README says so.
	rejected int
	// per-persona aggregates for node attributes
	acts        map[string]int
	firstTurn   map[string]int
	lastActTurn map[string]int
	postsBy     map[string]int
	feedMax     map[string]int
	notLast     map[string]int
	trustIn     map[string]int
	sendersMax  map[string]int
	targetsMax  map[string]int
	seedOut     map[string]int
	seedIn      map[string]int
	topics      map[string]bool
	topicAuthor map[string]string
	topicFirst  map[string]int
}

func extract(runDir string) (*extractedGraph, error) {
	cfg, err := hyfsim.LoadConfig(filepath.Join(runDir, "run.yaml"))
	if err != nil {
		return nil, fmt.Errorf("load run.yaml: %w", err)
	}
	events, err := hyfsim.ReadEvents(runDir)
	if err != nil {
		return nil, fmt.Errorf("read events: %w", err)
	}
	if len(events) == 0 {
		return nil, fmt.Errorf("no events.jsonl rows")
	}
	personas, mnemonics, err := readState(runDir)
	if err != nil {
		return nil, err
	}

	g := &extractedGraph{
		runMeta:      metaFor(runDir, cfg, personas),
		acts:         map[string]int{},
		firstTurn:    map[string]int{},
		lastActTurn:  map[string]int{},
		postsBy:      map[string]int{},
		feedMax:      map[string]int{},
		notLast:      map[string]int{},
		trustIn:      map[string]int{},
		sendersMax:   map[string]int{},
		targetsMax:   map[string]int{},
		posts:        map[string]*contentNode{},
		interactions: newEdgeSet("i"),
		content:      newEdgeSet("c"),
		seedOut:      map[string]int{},
		seedIn:       map[string]int{},
		topics:       map[string]bool{},
		topicAuthor:  map[string]string{},
		topicFirst:   map[string]int{},
	}

	// Identity first: pubkeys come from the run's own mnemonics (every persona,
	// including one that never posted), with the post-create-derived map as the
	// fallback for any key the roster does not cover.
	nameOf := newResolver(mnemonics)

	// Posts and wiki revisions are the join keys of the annotation acts, so the
	// two identity maps have to be built in a pass of their own.
	postAuthor, postTurn := map[string]string{}, map[string]int{}
	revAuthor, revTopic := map[string]string{}, map[string]string{}
	for i := range events {
		e := &events[i]
		if !actionable(e) {
			continue
		}
		req, res := e.Request, e.Response
		switch {
		case e.Module == "post" && e.Op == "create":
			if id, pk, _ := createdPost(res); id != "" {
				postAuthor[id] = e.Persona
				postTurn[id] = int(e.Turn)
				// The mnemonic roster is primary; this covers a pubkey it somehow
				// missed, so an annotation naming that post still resolves.
				nameOf.add(pk, e.Persona)
			}
		case e.Module == "wiki" && (e.Op == "publish" || e.Op == "fork"):
			if id, dtag := revisionOf(res); id != "" {
				revAuthor[id] = e.Persona
				revTopic[id] = dtag
			}
		case e.Module == "post" && e.Op == "attachContext":
			// The attach names the revision it points at, so it teaches the same
			// mapping even for revisions published before this run's log began.
			var r struct {
				RevisionID   string `json:"revisionId"`
				AuthorPubkey string `json:"authorPubkey"`
				DTag         string `json:"dTag"`
			}
			_ = json.Unmarshal(req, &r)
			if r.RevisionID != "" {
				// Only the article author is recorded: the attacher is who
				// attached, not who wrote, so an unresolvable pubkey leaves the
				// revision unauthored here rather than misattributed to the
				// persona that merely cited it.
				if n := nameOf.personOf(r.AuthorPubkey); n != "" {
					revAuthor[r.RevisionID] = n
				}
				if r.DTag != "" {
					revTopic[r.RevisionID] = r.DTag
				}
			}
		}
	}

	// Second pass: the edges, plus the tally of acts the engine refused, so the
	// export can say what it left out.
	for i := range events {
		e := &events[i]
		if e.Kind == hyfsim.EventAct && strings.TrimSpace(e.Err) != "" {
			g.rejected++
			continue
		}
		if !actionable(e) {
			continue
		}
		g.note(e)
		g.edgesFor(e, nameOf, postAuthor, revAuthor, revTopic)
	}
	snapshots, err := readSnapshots(runDir)
	if err != nil {
		return nil, err
	}
	// A scheduling sweep grants every active persona its turns before the driver
	// checks the budget, so the last snapshot can sit a little past the last
	// recorded act. The timeline has to cover both.
	for _, s := range snapshots {
		if t := int(s.Turn); t > g.maxTurn {
			g.maxTurn = t
		}
	}
	// A run that ended on its turn budget recorded its last turn in state.json
	// rather than in an act, and the timeline should reach that far too.
	if g.lastTurn > g.maxTurn {
		g.maxTurn = g.lastTurn
	}
	g.applySnapshots(snapshots, nameOf)
	if g.maxTurn == 0 {
		g.maxTurn = 1
	}
	g.closeEdges()
	// After closeEdges, because a folded edge inherits the run-wide End its
	// members were just given, and a pair whose acts are all still open should
	// read as living to the last turn like each of them does.
	g.interactionPairs = collapsePairs(g.interactions.edges, "ip")
	g.contentPairs = collapsePairs(g.content.edges, "cp")
	return g, nil
}

// actionable reports whether an event row is one answered action of an agent.
// The log writes an act alongside every think that preceded it (identical
// module/op/request) and keeps errored rows next to answered ones, so without
// this filter each act would be counted two or three times over.
func actionable(e *hyfsim.Event) bool {
	if e.Kind != hyfsim.EventAct && e.Kind != hyfsim.EventSeed && e.Kind != hyfsim.EventBeat {
		return false
	}
	if strings.TrimSpace(e.Err) != "" {
		return false
	}
	return e.Module != "" && e.Op != "" && e.Persona != ""
}

// note accumulates the per-persona node attributes.
func (g *extractedGraph) note(e *hyfsim.Event) {
	t := int(e.Turn)
	g.acts[e.Persona]++
	if e.Module == "post" && e.Op == "create" {
		g.postsBy[e.Persona]++
	}
	if _, ok := g.firstTurn[e.Persona]; !ok {
		g.firstTurn[e.Persona] = t
	}
	g.lastActTurn[e.Persona] = t
	if t > g.maxTurn {
		g.maxTurn = t
	}
}

// metaFor reproduces the sim's persona-home-hub rule from the config alone:
// relayPins wins, otherwise the persona's index in the cast modulo the relay
// count, exactly as pkg/hyfsim's relay fabric homed them.
func metaFor(runDir string, cfg *hyfsim.Config, personas []string) runMeta {
	if cfg == nil {
		cfg = &hyfsim.Config{}
	}
	relays := cfg.Relays
	if relays <= 0 {
		relays = 1
	}
	m := runMeta{
		dir:       runDir,
		cfg:       cfg,
		personas:  personas,
		hub:       map[string]int{},
		relayMode: strings.EqualFold(cfg.Net, "relay"),
	}
	for i, name := range personas {
		if hub, ok := cfg.RelayPins[name]; ok {
			m.hub[name] = hub % relays
			continue
		}
		m.hub[name] = i % relays
	}
	if urls, err := hubURLs(filepath.Join(runDir, "metrics.json")); err == nil {
		m.hubURLs = urls
	}
	if t, err := lastTurn(filepath.Join(runDir, "state.json")); err == nil {
		m.lastTurn = t
	}
	return m
}

// hubURLs reads the relay section of metrics.json for the hub endpoints, purely
// so the hub attribute can carry a human-usable label.
func hubURLs(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m struct {
		Relay struct {
			Hubs []struct {
				URL string `json:"url"`
			} `json:"hubs"`
		} `json:"relay"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	urls := make([]string, 0, len(m.Relay.Hubs))
	for _, h := range m.Relay.Hubs {
		urls = append(urls, h.URL)
	}
	return urls, nil
}

// readState returns the cast in order plus its mnemonics; state.json is the
// only artifact that carries the seed phrase, and run.yaml deliberately does
// not, so this is the pubkey source.
func readState(runDir string) ([]string, map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(runDir, "state.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("read state.json: %w", err)
	}
	var st struct {
		Turn     int64 `json:"turn"`
		Personas []struct {
			Name     string `json:"name"`
			Mnemonic string `json:"mnemonic"`
		} `json:"personas"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, nil, fmt.Errorf("parse state.json: %w", err)
	}
	names := make([]string, 0, len(st.Personas))
	mnemonics := map[string]string{}
	for _, p := range st.Personas {
		if p.Name == "" {
			continue
		}
		names = append(names, p.Name)
		if p.Mnemonic != "" {
			mnemonics[p.Name] = p.Mnemonic
		}
	}
	if len(names) == 0 {
		return nil, nil, fmt.Errorf("state.json lists no personas")
	}
	return names, mnemonics, nil
}

func lastTurn(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var st struct {
		Turn int64 `json:"turn"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return 0, err
	}
	return int(st.Turn), nil
}

// createdPost pulls the note id, author pubkey and body out of a post.create
// response.
// The sim marshals the note struct directly, so its keys are Go-cased (ID,
// Author.Node.Pubkey) while every request key is lower camel; unmarshalling into
// a typed struct gets both right where a hand-rolled map lookup silently misses.
func createdPost(res json.RawMessage) (id, pubkey, content string) {
	var r struct {
		Note struct {
			ID      string `json:"id"`
			Content string `json:"content"`
			Author  struct {
				Node struct {
					Pubkey string `json:"pubkey"`
				} `json:"node"`
			} `json:"author"`
		} `json:"note"`
	}
	_ = json.Unmarshal(res, &r)
	return r.Note.ID, r.Note.Author.Node.Pubkey, r.Note.Content
}

// revisionOf pulls a wiki revision id and its dTag out of a wiki.publish or
// wiki.fork response.
func revisionOf(res json.RawMessage) (id, dtag string) {
	var r struct {
		Revision struct {
			ID   string `json:"id"`
			DTag string `json:"dTag"`
		} `json:"revision"`
	}
	_ = json.Unmarshal(res, &r)
	return r.Revision.ID, r.Revision.DTag
}

// resolve maps a pubkey seen in an event to a persona name.
type resolve struct {
	byPK map[string]string
}

func newResolver(mnemonics map[string]string) *resolve {
	r := &resolve{byPK: map[string]string{}}
	for name, mnemonic := range mnemonics {
		id, err := identity.RestoreMnemonic(mnemonic)
		if err != nil || id == nil {
			continue
		}
		r.byPK[id.Signer.Pubkey()] = name
	}
	return r
}

func (r *resolve) add(pk, name string) {
	if pk != "" && name != "" {
		if _, ok := r.byPK[pk]; !ok {
			r.byPK[pk] = name
		}
	}
}

func (r *resolve) personOf(pk string) string { return r.byPK[pk] }

func (r *resolve) pubkeyOf(name string) string {
	for pk, n := range r.byPK {
		if n == name {
			return pk
		}
	}
	return ""
}
