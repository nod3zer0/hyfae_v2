package main

import (
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// The exporter's own risk is quiet: a renamed op or a re-cased response key loses
// edges without failing anything. These tests pin the parts that decide who an
// edge points at, plus an end-to-end pass over a rundir small enough to read in
// one screen.

func TestHubAssignmentFollowsTheSimRule(t *testing.T) {
	names := []string{"anna", "bozena", "cyril", "danuse", "eda", "zed"}
	cfg := synthConfig(3, map[string]int{"zed": 2}, names...)
	m := metaFor("unused", cfg, names)
	want := map[string]int{"anna": 0, "bozena": 1, "cyril": 2, "danuse": 0, "eda": 1, "zed": 2}
	for name, hub := range want {
		if m.hub[name] != hub {
			t.Errorf("hub(%s) = %d, want %d (the pin if there is one, else cast index modulo relays)", name, m.hub[name], hub)
		}
	}
	if m.relayMode {
		t.Error("relayMode should be off for a config with no net: relay")
	}
}

func TestAggregateCollapsesRepeatedActs(t *testing.T) {
	edges := []*edge{
		{src: "a", dst: "b", kind: "rating", t0: 10, t1: 10, attrs: map[string]string{"agreement": "0.5"}},
		{src: "a", dst: "b", kind: "rating", t0: 40, t1: 40, attrs: map[string]string{}},
		{src: "b", dst: "a", kind: "rating", t0: 20, t1: 20, attrs: map[string]string{}},
		{src: "a", dst: "b", kind: "comment", t0: 30, t1: 30, attrs: map[string]string{}},
	}
	got := aggregate(edges, 100)
	if len(got) != 3 {
		t.Fatalf("aggregate gave %d rows, want 3: %+v", len(got), got)
	}
	var first *edge
	for _, e := range got {
		if e.kind == "rating" && e.src == "a" {
			first = e
		}
	}
	if first == nil {
		t.Fatalf("no a-> rating row in %+v", got)
	}
	if first.dst != "b" || first.weight != 2 {
		t.Errorf("collapsed row = %+v, want a->b rating weight 2", first)
	}
	if first.t0 != 10 || first.t1 != 40 {
		t.Errorf("span = %d..%d, want 10..40", first.t0, first.t1)
	}
	if first.attrs["agreement"] != "0.5" {
		t.Errorf("agreement = %q, want the value the first act carried", first.attrs["agreement"])
	}
}

func TestCleanMakesCellsSafe(t *testing.T) {
	// A post body with a truncated emoji and an embedded newline is what a real
	// run log contains, and Gephi's CSV reader rejects both.
	body := "fibers" + "\xf0\x9f\x9a" + " and\tsalts\nsecond line"
	got := clean(body)
	if strings.ContainsAny(got, "\n\t") {
		t.Errorf("clean left a control character in %q", got)
	}
	if !strings.Contains(got, "?") {
		t.Errorf("clean did not replace the invalid byte: %q", got)
	}
	if !strings.HasPrefix(got, "fibers") {
		t.Errorf("clean damaged the readable part: %q", got)
	}
}

// TestExtractOverASyntheticRun writes the four artifacts a run leaves behind and
// checks what the exporter makes of them. The rows use the shapes the sim
// actually writes - a note marshalled from Go, hence capital keys - because a
// decoder that only accepted lower camel would silently find no posts at all.
func TestExtractOverASyntheticRun(t *testing.T) {
	dir := t.TempDir()
	snapDir := filepath.Join(dir, "snapshots")
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		t.Fatal(err)
	}

	const (
		annaPK = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		bozPK  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)

	synthWrite(t, filepath.Join(dir, "run.yaml"), `topics:
    - id: health
      stances: [alternative, evidence]
personas:
    - name: anna
      activityRate: 1
      stances:
        health: alternative
    - name: bozena
      activityRate: 0.5
      stances:
        health: evidence
relays: 2
relayPins:
    bozena: 1
snapshotEvery: 50
maxTurns: 200
net: relay
seedFollows:
    - [anna, bozena]
`)
	synthWrite(t, filepath.Join(dir, "state.json"), `{"turn":200,"personas":[{"name":"anna"},{"name":"bozena"}]}`)

	// One note, written twice: the act and the think row that preceded it. The
	// exporter must count the act once.
	note := `{"note":{"ID":"post-1","Content":"grains are poison","Author":{"Node":{"Pubkey":"` + annaPK + `"}}}}`
	// Bozena's own note is what makes her pubkey known to the exporter: a run's
	// state.json carries the seed phrase, a test's does not, so the fallback path
	// - learn a persona from the notes they posted - has to cover her here.
	herNote := `{"note":{"ID":"post-2","Content":"grains are fine","Author":{"Node":{"Pubkey":"` + bozPK + `"}}}}`
	events := []map[string]any{
		{"kind": "think", "turn": 5, "persona": "anna", "module": "post", "op": "create", "response": json.RawMessage(note)},
		{"kind": "act", "turn": 5, "persona": "anna", "module": "post", "op": "create", "response": json.RawMessage(note)},
		{"kind": "act", "turn": 6, "persona": "bozena", "module": "post", "op": "create", "response": json.RawMessage(herNote)},
		{"kind": "seed", "turn": 0, "persona": "anna", "module": "follow", "op": "add", "request": json.RawMessage(`{"pubkey":"` + bozPK + `"}`)},
		{"kind": "act", "turn": 8, "persona": "bozena", "module": "rating", "op": "rate", "request": json.RawMessage(`{"postId":"post-1","agreement":-0.5,"quality":0.7}`)},
		{"kind": "act", "turn": 9, "persona": "bozena", "module": "rating", "op": "rate", "request": json.RawMessage(`{"postId":"post-1","agreement":-0.5,"quality":0.7}`), "err": "FOREIGN KEY constraint failed"},
		{"kind": "act", "turn": 12, "persona": "bozena", "module": "post", "op": "attachContext", "request": json.RawMessage(`{"postId":"post-1","authorPubkey":"` + bozPK + `","dTag":"grains-fact","revisionId":"rev-1"}`)},
		{"kind": "act", "turn": 13, "persona": "anna", "module": "wiki", "op": "publish", "request": json.RawMessage(`{"dTag":"grains-fact"}`), "response": json.RawMessage(`{"revision":{"id":"rev-1","dTag":"grains-fact"}}`)},
		{"kind": "act", "turn": 14, "persona": "anna", "module": "wiki", "op": "endorse", "request": json.RawMessage(`{"revisionId":"rev-1","verdict":"endorse"}`)},
		{"kind": "act", "turn": 15, "persona": "bozena", "module": "comment", "op": "create", "request": json.RawMessage(`{"rootId":"post-missing","content":"..."}`)},
	}
	var lines []byte
	for i := range events {
		events[i]["seq"] = i + 1
		raw, err := json.Marshal(events[i])
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, raw...)
		lines = append(lines, '\n')
	}
	synthWrite(t, filepath.Join(dir, "events.jsonl"), string(lines))

	// Anna's trust in Bozena rises between the two snapshots, which is the case
	// the interval encoding exists for.
	synthWrite(t, filepath.Join(snapDir, "snapshot-000050.json"),
		`{"turn":50,"personas":[{"name":"anna","feedTopIds":["post-1"],"trustTop":{"`+bozPK+`":0.7},"peerTrust":{"senders":2,"targets":1}},{"name":"bozena"}]}`)
	synthWrite(t, filepath.Join(snapDir, "snapshot-000100.json"),
		`{"turn":100,"personas":[{"name":"anna","feedTopIds":["post-1","post-2"],"trustTop":{"`+bozPK+`":0.9}},{"name":"bozena"}]}`)

	if err := export(dir, filepath.Join(dir, "gephi")); err != nil {
		t.Fatalf("export: %v", err)
	}

	edges := synthReadCSV(t, filepath.Join(dir, "gephi", "edges.csv"))
	byAction := map[string][]map[string]string{}
	for _, row := range edges {
		byAction[row["action"]] = append(byAction[row["action"]], row)
	}

	// The mirrored think row must not double the act, and the rejected rating
	// must not appear at all: one rating edge, for the act that succeeded.
	if got := byAction["rating"]; len(got) != 1 {
		t.Errorf("rating edges = %d, want 1 (a rejected act is not an interaction)", len(got))
	}
	// Both wiki acts were self-directed - Bozena attached her own article, Anna
	// endorsed her own revision - so they are counted in the README and absent
	// from the graph, where a self-loop would carry no relation.
	for _, action := range []string{"check", "wikiEndorse"} {
		if got := byAction[action]; len(got) != 0 {
			t.Errorf("self-directed %s produced an edge: %+v", action, got)
		}
	}
	// The comment names a post this run never created: no invented edge either.
	if got := byAction["comment"]; len(got) != 0 {
		t.Errorf("comment on an unknown post produced an edge: %+v", got)
	}

	// Bozena is pinned to hub 1 and Anna is homed on hub 0 by cast order, so the
	// seeded follow is a cross-hub edge.
	if follow := byAction["follow"]; len(follow) != 1 || follow[0]["crosshub"] != "1" {
		t.Errorf("seeded follow not seen as a cross-hub edge: %+v", follow)
	}
	// A content edge's head is a post, which has no home hub, so the attribute
	// stays empty rather than comparing against an unknown key's zero value.
	for _, row := range synthReadCSV(t, filepath.Join(dir, "gephi", "content_edges.csv")) {
		if row["crosshub"] != "" {
			t.Errorf("content edge %v carries a crosshub value", row)
		}
	}

	// One node per post and one per article, however many acts touched them.
	classes := map[string]int{}
	for _, row := range synthReadCSV(t, filepath.Join(dir, "gephi", "content_nodes.csv")) {
		classes[row["class"]]++
	}
	if classes["post"] != 2 || classes["topic"] != 1 || classes["persona"] != 2 {
		t.Errorf("content node classes = %v, want 2 posts, 1 topic, 2 personas", classes)
	}

	// The trust score changed between snapshots, so it is two windows: 0.7 until
	// the snapshot that raised it, 0.9 from there to the end of the timeline.
	trust := synthReadCSV(t, filepath.Join(dir, "gephi", "trust_edges.csv"))
	if len(trust) != 2 {
		t.Fatalf("trust intervals = %d, want 2: %+v", len(trust), trust)
	}
	if trust[0]["Weight"] != "0.7" || trust[0]["Start"] != "50" || trust[0]["End"] != "100" {
		t.Errorf("first trust window = %v, want weight 0.7 over 50..100", trust[0])
	}
	if trust[1]["Weight"] != "0.9" || trust[1]["Start"] != "100" || trust[1]["End"] != "200" {
		t.Errorf("second trust window = %v, want weight 0.9 over 100..200", trust[1])
	}

	// The README's own table is the export's accounting for itself.
	readme := string(synthRead(t, filepath.Join(dir, "gephi", "README.md")))
	for _, want := range []string{
		"| `check` | 1 | 0 | 0 | 1 | 0 |",
		"| `wikiEndorse` | 1 | 0 | 0 | 1 | 0 |",
		"| `comment` | 1 | 0 | 0 | 0 | 1 |",
		"| `rating` | 1 | 1 | 1 | 0 | 0 |",
		"| `comment` | 1 | 0 | 0 | 0 | 1 |",
		"| `follow` | 1 | 1 | 1 | 0 | 0 |",
		"Acts the engine rejected: 1",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("README lacks %q", want)
		}
	}

	for _, name := range []string{"interactions.gexf", "content.gexf", "trust.gexf"} {
		assertGEXFDynamic(t, filepath.Join(dir, "gephi", name))
	}
}

// assertGEXFDynamic checks the two things Gephi's importer cares about: the file
// parses, and the graph announces itself as dynamic with integer time.
func assertGEXFDynamic(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	dec := xml.NewDecoder(f)
	for {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("%s: no <graph> element parsed (%v)", path, err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "graph" {
			continue
		}
		attrs := map[string]string{}
		for _, a := range se.Attr {
			attrs[a.Name.Local] = a.Value
		}
		if attrs["mode"] != "dynamic" || attrs["timeformat"] != "long" {
			t.Errorf("%s: graph attrs %v, want mode=dynamic timeformat=long", path, attrs)
		}
		return
	}
}

func synthConfig(relays int, pins map[string]int, names ...string) *hyfsim.Config {
	cfg := &hyfsim.Config{Relays: relays, RelayPins: pins}
	for _, name := range names {
		cfg.Personas = append(cfg.Personas, hyfsim.PersonaConfig{Name: name})
	}
	return cfg
}

func synthReadCSV(t *testing.T, path string) []map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	records, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(records) < 1 {
		t.Fatalf("%s has no header", path)
	}
	header := records[0]
	out := make([]map[string]string, 0, len(records)-1)
	for _, row := range records[1:] {
		rec := map[string]string{}
		for i, cell := range row {
			rec[header[i]] = cell
		}
		out = append(out, rec)
	}
	return out
}

func synthWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func synthRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}
