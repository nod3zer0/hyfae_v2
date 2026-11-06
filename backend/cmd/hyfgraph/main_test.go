package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strconv"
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

	// One node per post and one per article, however many acts touched them - plus
	// one for the post id only an act names, so the edge pointing at it has a node
	// to point at.
	classes := map[string]int{}
	for _, row := range synthReadCSV(t, filepath.Join(dir, "gephi", "content_nodes.csv")) {
		classes[row["class"]]++
	}
	if classes["post"] != 2 || classes["topic"] != 1 || classes["persona"] != 2 || classes["unrecorded"] != 1 {
		t.Errorf("content node classes = %v, want 2 posts, 1 topic, 2 personas, 1 unrecorded", classes)
	}

	// Every node table row carries the lifetime the Timeline plays it in: a persona
	// for the whole run, a post from the turn it appeared to the end of it.
	for _, row := range synthReadCSV(t, filepath.Join(dir, "gephi", "nodes.csv")) {
		if row["Start"] != "0" || row["End"] != "200" {
			t.Errorf("persona %s lifetime = %s..%s, want the whole run 0..200", row["Id"], row["Start"], row["End"])
		}
	}
	for _, row := range synthReadCSV(t, filepath.Join(dir, "gephi", "content_nodes.csv")) {
		if row["End"] != "200" {
			t.Errorf("content node %s ends at %q, want the run's last turn", row["Id"], row["End"])
		}
		if row["Start"] == "" || synthTurn(t, "content_nodes.csv", row["Start"]) > synthTurn(t, "content_nodes.csv", row["End"]) {
			t.Errorf("content node %s has no usable lifetime: %q..%q", row["Id"], row["Start"], row["End"])
		}
	}

	// The trust score changed between snapshots, so it is two windows: 0.7 until
	// the turn before the snapshot that raised it, 0.9 from that snapshot to the
	// end of the timeline. They must not both claim turn 100 - an overlap on one
	// turn is enough for a dynamic importer to call the pair's intervals
	// unmergeable - so the first window stops at 99.
	trust := synthReadCSV(t, filepath.Join(dir, "gephi", "trust_edges.csv"))
	if len(trust) != 2 {
		t.Fatalf("trust intervals = %d, want 2: %+v", len(trust), trust)
	}
	if trust[0]["Weight"] != "0.7" || trust[0]["Start"] != "50" || trust[0]["End"] != "99" {
		t.Errorf("first trust window = %v, want weight 0.7 over 50..99", trust[0])
	}
	if trust[1]["Weight"] != "0.9" || trust[1]["Start"] != "100" || trust[1]["End"] != "200" {
		t.Errorf("second trust window = %v, want weight 0.9 over 100..200", trust[1])
	}

	// Five content acts - the two on Anna's note, the two on her article, and the
	// comment on a post this run never created. The last one has no author to
	// resolve, which is why it is absent from the persona graph and present here:
	// a content edge points at the post, and the post is named in the act.
	if got := synthReadCSV(t, filepath.Join(dir, "gephi", "content_edges.csv")); len(got) != 5 {
		t.Errorf("content acts = %d, want 5: %+v", len(got), got)
	}
	// Two acts on one post - the rating at turn 8 and the attach at turn 12 - are
	// two rows in content_edges.csv and one folded row in content_pairs.csv, with
	// both families still readable. This is the shape the GEXF files carry.
	pairs := synthReadCSV(t, filepath.Join(dir, "gephi", "content_pairs.csv"))
	if len(pairs) != 3 {
		t.Fatalf("content pairs = %d, want 3: %+v", len(pairs), pairs)
	}
	var onPost map[string]string
	for _, row := range pairs {
		if row["Target"] == "post-1" {
			onPost = row
		}
	}
	if onPost == nil {
		t.Fatalf("no folded row for post-1 in %+v", pairs)
	}
	if onPost["Weight"] != "2" || onPost["action"] != "mixed" || onPost["actions"] != "checked+rated" {
		t.Errorf("folded post-1 row = %v, want weight 2, action mixed, actions checked+rated", onPost)
	}
	if onPost["agreement"] != "-0.50" {
		t.Errorf("mean agreement = %q, want the mean over the two acts that carried it", onPost["agreement"])
	}
	if got := synthReadCSV(t, filepath.Join(dir, "gephi", "edges_pairs.csv")); len(got) != 2 {
		t.Errorf("interaction pairs = %d, want 2 (follow, rating): %+v", len(got), got)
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
		assertNoOverlappingIntervals(t, filepath.Join(dir, "gephi", name))
		assertNodeLifetimes(t, filepath.Join(dir, "gephi", name))
	}
}

// TestCollapsePairsFoldsRepeatedActs pins the folded shape a dynamic Gephi import
// needs: one edge per directed pair, the act count kept as weight, and the action
// families of a mixed pair all still listed.
func TestCollapsePairsFoldsRepeatedActs(t *testing.T) {
	edges := []*edge{
		{src: "a", dst: "b", kind: "rating", t0: 10, t1: 100, attrs: map[string]string{"agreement": "0.5", "subject": "post-1"}},
		{src: "a", dst: "b", kind: "rating", t0: 40, t1: 100, attrs: map[string]string{"agreement": "-0.5", "subject": "post-2"}},
		{src: "a", dst: "b", kind: "comment", t0: 30, t1: 100, attrs: map[string]string{}},
		{src: "b", dst: "a", kind: "rating", t0: 20, t1: 100, attrs: map[string]string{}},
	}
	got := collapsePairs(edges, "ip")
	if len(got) != 2 {
		t.Fatalf("collapsePairs gave %d edges, want 2: %+v", len(got), got)
	}
	var forward *edge
	for _, e := range got {
		if e.src == "a" {
			forward = e
		}
	}
	if forward == nil {
		t.Fatalf("no a->b edge in %+v", got)
	}
	if forward.weight != 3 {
		t.Errorf("weight = %v, want 3 acts folded into it", forward.weight)
	}
	if forward.t0 != 10 || forward.t1 != 100 {
		t.Errorf("span = %d..%d, want the earliest act to the end of the run", forward.t0, forward.t1)
	}
	if forward.kind != "mixed" || forward.attrs["actions"] != "comment+rating" {
		t.Errorf("family = %q with actions %q, want mixed over comment+rating", forward.kind, forward.attrs["actions"])
	}
	if forward.attrs["agreement"] != "0.00" {
		t.Errorf("agreement = %q, want the mean of the two acts that carried it", forward.attrs["agreement"])
	}
	if _, ok := forward.attrs["subject"]; ok {
		t.Error("a folded edge kept a per-act subject; it belongs in the per-act table")
	}
	if forward.id != "ip1" {
		t.Errorf("id = %q, want the family prefix plus an index (ids must not collide with the per-act file's)", forward.id)
	}
}

// assertNoOverlappingIntervals is the regression test for the wall Gephi reports
// as "Cannot completely merge overlapping interval sets": its graph model holds
// one edge per ordered node pair, so two edges of one pair with overlapping
// intervals get folded into one, each fold costing a WARNING line and the second
// act's attributes. A file with no overlap per pair imports silently, which is
// the whole point of folding the acts in the exporter instead.
func assertNoOverlappingIntervals(t *testing.T, path string) {
	t.Helper()
	type interval struct {
		id         string
		src, dst   string
		start, end int
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	var edges []interval
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "edge" {
			continue
		}
		row := interval{}
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "id":
				row.id = a.Value
			case "source":
				row.src = a.Value
			case "target":
				row.dst = a.Value
			case "start":
				row.start = synthTurn(t, path, a.Value)
			case "end":
				row.end = synthTurn(t, path, a.Value)
			}
		}
		edges = append(edges, row)
	}
	if len(edges) == 0 {
		t.Fatalf("%s declares no edges to check", path)
	}
	byPair := map[[2]string][]interval{}
	for _, e := range edges {
		k := [2]string{e.src, e.dst}
		byPair[k] = append(byPair[k], e)
	}
	for pair, list := range byPair {
		for i := range list {
			for j := i + 1; j < len(list); j++ {
				if list[i].start <= list[j].end && list[j].start <= list[i].end {
					t.Errorf("%s: %s->%s has overlapping intervals %d..%d and %d..%d, which Gephi folds with a warning per edge",
						path, pair[0], pair[1], list[i].start, list[i].end, list[j].start, list[j].end)
				}
			}
		}
	}
}

// assertGEXFDynamic checks the two things Gephi's importer cares about: the file
// parses, and the graph announces itself as dynamic over numeric time. It has to
// be "double": under "long" those same turn numbers are milliseconds since the
// epoch, and the Timeline's axis becomes 1970-01-01 plus three seconds.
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
		if attrs["mode"] != "dynamic" || attrs["timeformat"] != "double" {
			t.Errorf("%s: graph attrs %v, want mode=dynamic timeformat=double", path, attrs)
		}
		return
	}
}

// assertNodeLifetimes is the regression test for the Timeline's "I need an
// interval to play": in a dynamic document a node with no start/end is one the
// animation never brings on stage, and an edge whose endpoints do not exist for
// its whole span is one the importer has no stage to put it on. So every node
// carries a lifetime, every edge names a declared node, and the edge's span sits
// inside both of its endpoints'.
func assertNodeLifetimes(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	spans := map[string][2]int{}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "node":
			id, start, end := "", -1, -1
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "id":
					id = a.Value
				case "start":
					start = synthTurn(t, path, a.Value)
				case "end":
					end = synthTurn(t, path, a.Value)
				}
			}
			if start < 0 || end < 0 {
				t.Errorf("%s: node %q has no lifetime (start=%d end=%d); a node the Timeline cannot place is a node it plays no frame of",
					path, id, start, end)
				continue
			}
			if start > end {
				t.Errorf("%s: node %q spans %d..%d, which is empty", path, id, start, end)
			}
			spans[id] = [2]int{start, end}
		case "edge":
			var src, dst string
			var start, end = -1, -1
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "source":
					src = a.Value
				case "target":
					dst = a.Value
				case "start":
					start = synthTurn(t, path, a.Value)
				case "end":
					end = synthTurn(t, path, a.Value)
				}
			}
			for _, endp := range [2]string{src, dst} {
				span, declared := spans[endp]
				if !declared {
					t.Errorf("%s: edge %s->%s names %q, which the file declares no node for; the importer drops such an edge",
						path, src, dst, endp)
					continue
				}
				if start < span[0] || end > span[1] {
					t.Errorf("%s: edge %s->%s runs %d..%d, outside %q's own lifetime %d..%d",
						path, src, dst, start, end, endp, span[0], span[1])
				}
			}
		}
	}
	if len(spans) == 0 {
		t.Fatalf("%s declares no nodes to check", path)
	}
}

// synthTurn reads a start/end value the way Gephi's double timeformat reads it,
// and fails the test on anything that is not a number: a value Atoi would
// silently turn into 0 would hide a missing interval behind a passing test.
func synthTurn(t *testing.T, path, value string) int {
	t.Helper()
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		t.Fatalf("%s: interval value %q is not a number: %v", path, value, err)
	}
	return int(v)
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
