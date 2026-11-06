package main

import (
	"sort"
	"strconv"
	"strings"
)

// Attribute declarations shared by the tables and the GEXF files. Titles are
// what Gephi shows in the Appearance panel, so they spell the term out.
var (
	personaAttrDefs = []attrDef{
		{"class", "Class", "string"},
		{"hub", "Home hub", "integer"},
		{"hub_url", "Home hub endpoint", "string"},
		{"stances", "Stances", "string"},
		{"activity_rate", "Activity rate", "float"},
		{"seeded_out", "Seeded follows cast", "integer"},
		{"seeded_in", "Seeded follows received", "integer"},
		{"acts", "Answered acts", "integer"},
		{"posts", "Posts authored", "integer"},
		{"first_turn", "First act (turn)", "integer"},
		{"last_turn", "Last act (turn)", "integer"},
		{"feed_max", "Feed seen (max rows)", "integer"},
		{"notifications_last", "Notification backlog (last snapshot)", "integer"},
		{"trust_senders_max", "Trust senders (max)", "integer"},
		{"trust_targets_max", "Trust targets (max)", "integer"},
		{"trust_in", "Trusted by (personas)", "integer"},
		{"edges", "Interaction edges", "integer"},
	}
	contentAttrDefs = []attrDef{
		{"class", "Class", "string"},
		{"hub", "Home hub", "integer"},
		{"author", "Author", "string"},
		{"dtag", "Wiki dTag", "string"},
		{"turn", "Created (turn)", "integer"},
		{"excerpt", "Excerpt", "string"},
		{"edges", "Edges", "integer"},
	}
	edgeAttrDefs = []attrDef{
		{"action", "Action", "string"},
		// actions lists every family folded into a pair edge, so a mixed edge can
		// still be read and partitioned on; action carries "mixed" in that case.
		{"actions", "Actions", "string"},
		{"crosshub", "Crosses a hub", "integer"},
		{"agreement", "Agreement", "float"},
		{"quality", "Quality", "float"},
		{"agree", "Agrees", "integer"},
		{"value", "Label value", "string"},
		{"dtag", "Wiki dTag", "string"},
		{"subject", "Subject post", "string"},
		{"subjectKind", "Subject kind", "string"},
		{"verdict", "Verdict", "string"},
		{"threaded", "In a thread", "integer"},
	}
	trustNodeDefs = []attrDef{
		{"class", "Class", "string"},
		{"hub", "Home hub", "integer"},
		{"hub_url", "Home hub endpoint", "string"},
		{"trust_senders_max", "Trust senders (max)", "integer"},
		{"trust_targets_max", "Trust targets (max)", "integer"},
		{"trust_in", "Trusted by (personas)", "integer"},
	}
	trustEdgeDefs = []attrDef{
		{"action", "Action", "string"},
		{"crosshub", "Crosses a hub", "integer"},
		{"score", "Trust score", "float"},
	}
)

// personaAttrs computes every node attribute from the per-persona aggregates.
// The three graphs share it so a persona carries the same identity attributes
// wherever it appears.
func (g *extractedGraph) personaAttrs(name string) map[string]string {
	rate := ""
	stances := ""
	for _, p := range g.cfg.Personas {
		if p.Name != name {
			continue
		}
		rate = strconv.FormatFloat(p.ActivityRate, 'g', -1, 64)
		stances = joinStances(p.Stances)
	}
	hub := g.hub[name]
	return map[string]string{
		"class":              "persona",
		"hub":                strconv.Itoa(hub),
		"hub_url":            g.hubURL(hub),
		"stances":            stances,
		"activity_rate":      rate,
		"seeded_out":         itoa(g.seedOut[name]),
		"seeded_in":          itoa(g.seedIn[name]),
		"acts":               itoa(g.acts[name]),
		"posts":              itoa(g.postsBy[name]),
		"first_turn":         itoa(g.firstTurn[name]),
		"last_turn":          itoa(g.lastActTurn[name]),
		"feed_max":           itoa(g.feedMax[name]),
		"notifications_last": itoa(g.notLast[name]),
		"trust_senders_max":  itoa(g.sendersMax[name]),
		"trust_targets_max":  itoa(g.targetsMax[name]),
		"trust_in":           itoa(g.trustIn[name]),
	}
}

func (g *extractedGraph) hubURL(hub int) string {
	if hub < 0 || hub >= len(g.hubURLs) {
		return ""
	}
	return g.hubURLs[hub]
}

// personaNodes is the persona table: every persona in the cast, including one
// that never acted, so a Gephi layout shows the silent members rather than
// quietly dropping them.
//
// The `edges` column counts folded pairs, not acts: it is the number of arrows
// the persona will actually have in the GEXF, which is what a reader comparing
// the table against the picture needs.
func (g *extractedGraph) personaNodes() *table {
	degree := map[string]int{}
	for _, e := range g.interactionPairs {
		degree[e.src]++
		degree[e.dst]++
	}
	t := newTable(personaColumns)
	for _, name := range g.personas {
		attrs := g.personaAttrs(name)
		attrs["edges"] = itoa(degree[name])
		t.set(name, name, attrs)
	}
	return t
}

// contentNodes is the bipartite half: personas plus every post and every wiki
// topic the run touched.
func (g *extractedGraph) contentNodes() *table {
	degree := map[string]int{}
	for _, e := range g.contentPairs {
		degree[e.src]++
		degree[e.dst]++
	}
	t := newTable(contentColumns)
	for _, name := range g.personas {
		attrs := g.personaAttrs(name)
		attrs["edges"] = itoa(degree[name])
		t.set(name, name, attrs)
	}
	ids := make([]string, 0, len(g.posts))
	for id := range g.posts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		node := g.posts[id]
		attrs := map[string]string{
			"class":   node.class,
			"author":  node.author,
			"dtag":    strings.TrimPrefix(node.id, "wiki:"),
			"turn":    itoa(node.turn),
			"excerpt": node.excerpt,
			"edges":   itoa(degree[node.id]),
		}
		if node.class == "post" {
			attrs["dtag"] = ""
			attrs["excerpt"] = node.excerpt
		}
		label := node.excerpt
		if node.class == "topic" {
			label = strings.TrimPrefix(node.id, "wiki:")
		}
		t.set(node.id, label, attrs)
	}
	return t
}

func (g *extractedGraph) interactionGraph() *gexfGraph {
	graph := &gexfGraph{
		title:    "persona interactions",
		about:    g.about("persona-interaction"),
		nodeDefs: personaAttrDefs,
		edgeDefs: edgeAttrDefs,
	}
	for _, name := range g.personas {
		graph.nodes = append(graph.nodes, gexfNode{id: name, label: name, attrs: g.personaAttrs(name)})
	}
	// Folded to one edge per pair: see collapse.go for why the per-act list is
	// not what this file should contain.
	for _, e := range g.interactionPairs {
		graph.edges = append(graph.edges, toGexfEdge(e))
	}
	return graph
}

func (g *extractedGraph) contentGraph() *gexfGraph {
	graph := &gexfGraph{
		title:    "personas and content",
		about:    g.about("persona-to-content"),
		nodeDefs: contentAttrDefs,
		edgeDefs: edgeAttrDefs,
	}
	for _, name := range g.personas {
		graph.nodes = append(graph.nodes, gexfNode{id: name, label: name, attrs: g.personaAttrs(name)})
	}
	ids := make([]string, 0, len(g.posts))
	for id := range g.posts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		node := g.posts[id]
		label := node.excerpt
		if node.class == "topic" {
			label = strings.TrimPrefix(node.id, "wiki:")
		}
		graph.nodes = append(graph.nodes, gexfNode{id: node.id, label: label, attrs: g.contentAttrs(node)})
	}
	// Folded per (persona, post-or-article) pair, so a persona who both rated and
	// commented one post has a single edge there with both families listed.
	for _, e := range g.contentPairs {
		graph.edges = append(graph.edges, toGexfEdge(e))
	}
	return graph
}

func (g *extractedGraph) trustGraph() *gexfGraph {
	graph := &gexfGraph{
		title:    "trust views over time",
		about:    g.about("trust"),
		nodeDefs: trustNodeDefs,
		edgeDefs: trustEdgeDefs,
	}
	for _, name := range g.personas {
		graph.nodes = append(graph.nodes, gexfNode{id: name, label: name, attrs: g.personaAttrs(name)})
	}
	for _, e := range g.trust {
		graph.edges = append(graph.edges, toGexfEdge(e))
	}
	return graph
}

// contentAttrs is the node attribute set of a post or topic: only the author's
// home hub is inherited, since the rest of personaAttrs describes a person.
func (g *extractedGraph) contentAttrs(node *contentNode) map[string]string {
	attrs := map[string]string{
		"class":   node.class,
		"author":  node.author,
		"turn":    itoa(node.turn),
		"excerpt": node.excerpt,
	}
	if hub, ok := g.hub[node.author]; ok {
		attrs["hub"] = strconv.Itoa(hub)
		attrs["hub_url"] = g.hubURL(hub)
	}
	if node.class == "topic" {
		attrs["dtag"] = strings.TrimPrefix(node.id, "wiki:")
		attrs["excerpt"] = attrs["dtag"]
	}
	return attrs
}

func toGexfEdge(e *edge) gexfEdge {
	return gexfEdge{
		id:     e.id,
		src:    e.src,
		dst:    e.dst,
		kind:   e.kind,
		t0:     e.t0,
		t1:     e.t1,
		weight: e.weight,
		attrs:  e.attrs,
	}
}

// joinStances flattens a persona's stance map into one sortable string, so the
// attribute is stable across runs and can drive a partition in Gephi.
func joinStances(stances map[string]string) string {
	if len(stances) == 0 {
		return ""
	}
	keys := make([]string, 0, len(stances))
	for k := range stances {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+stances[k])
	}
	return strings.Join(parts, ";")
}

func itoa(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (g *extractedGraph) about(kind string) string {
	return "hyfsim run " + g.dir + " - " + kind + " graph, " +
		strconv.Itoa(len(g.personas)) + " personas, last turn " + strconv.Itoa(g.maxTurn)
}
