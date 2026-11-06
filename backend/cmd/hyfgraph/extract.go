package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// contentNode is a post or a wiki topic in the bipartite export. Personas are
// not stored here: they come from the cast and its own attributes.
type contentNode struct {
	id      string
	class   string // "post" or "topic"
	author  string
	turn    int
	excerpt string
}

// edge is one interaction as exported: a directed, optionally time-boxed link
// with a family label and a sparse set of named attributes.
type edge struct {
	id     string
	src    string
	srcHub int
	dst    string
	dstHub int
	kind   string
	t0     int
	t1     int // openEnd while open; the last turn the edge held once written
	weight float64
	attrs  map[string]string
}

// openEnd marks an edge whose lifetime no later act has ended yet. It is -1 and
// not 0 because turn 0 is a real turn - the seeded follow graph lives there -
// and because a trust window can honestly be one turn long, which a sentinel
// that compared as "empty" would silently rewrite to the end of the run.
const openEnd = -1

// lastHeldTurn is the final turn at which a value first read at `from` and
// superseded by a newer reading at `at` still held. The snapshot at `at` already
// states the new score, so the old one stops a turn earlier: two windows that
// both claimed the boundary turn overlap, and a dynamic-graph importer folds an
// overlap it cannot merge into a warning per pair.
func lastHeldTurn(at, from int) int {
	if end := at - 1; end > from {
		return end
	}
	return from
}

// edgeSet is one exported graph plus the accounting for the acts that did not
// become an edge in it. The two ways an act produces no edge are counted apart
// because they mean different things: "self" is real behaviour the graph
// deliberately does not show (70 of relayfanout's 86 wiki endorsements are a
// checker vouching for their own article), while "unresolved" is the exporter
// declining to invent a counterparty it cannot name.
type edgeSet struct {
	name       string // prefixes the edge ids, so the CSV and GEXF rows agree
	edges      []*edge
	unresolved map[string]int
	self       map[string]int
}

func newEdgeSet(name string) *edgeSet {
	return &edgeSet{name: name, unresolved: map[string]int{}, self: map[string]int{}}
}

// answered is the honest denominator for one action family: the edges it
// produced plus the two ways its acts produced none.
func (s *edgeSet) answered(action string, edges int) int {
	return edges + s.unresolved[action] + s.self[action]
}

// addEdge records an interaction, dropping the two cases that carry no
// information: an endpoint that resolves to nobody, and an act on oneself.
// Cross-hub-ness is computed here because every family needs it and only this
// method knows both personas' homes.
func (g *extractedGraph) addEdge(list *edgeSet, t int, kind, src, dst string, kv ...string) {
	if src == "" || dst == "" {
		list.unresolved[kind]++
		return
	}
	if src == dst {
		list.self[kind]++
		return
	}
	attrs := map[string]string{"action": kind}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			attrs[kv[i]] = kv[i+1]
		}
	}
	// Cross-hub-ness is only meaningful between two personas: a content edge's
	// head is a post or an article, which has no home hub of its own, so the
	// attribute is omitted there rather than comparing a persona against the
	// zero value of an unknown key.
	if _, srcHome := g.hub[src]; srcHome {
		if _, dstHome := g.hub[dst]; dstHome {
			attrs["crosshub"] = boolAttr(g.hub[src] != g.hub[dst])
		}
	}
	list.edges = append(list.edges, &edge{
		src:    src,
		dst:    dst,
		kind:   kind,
		t0:     t,
		t1:     openEnd,
		weight: 1,
		attrs:  attrs,
	})
}

// edgesFor turns one answered act into its edges. The module/op pairs mirror
// the engine's op surface; each comment notes who the counterparty is, because
// that is the only part of the row that is not self-evident.
func (g *extractedGraph) edgesFor(e *hyfsim.Event, ids *resolve, postAuthor, revAuthor, revTopic map[string]string) {
	who, t := e.Persona, int(e.Turn)
	req := rawMap(e.Request)

	switch e.Module + "." + e.Op {
	case "follow.add":
		// Only the seeded graph produces these - no persona in any run so far
		// called follow.add itself - so they arrive as kind:"seed" at turn 0.
		var r struct {
			Pubkey string `json:"pubkey"`
		}
		_ = json.Unmarshal(e.Request, &r)
		g.addEdge(g.interactions, t, "follow", who, ids.personOf(r.Pubkey))
		g.seedOut[who]++
		if n := ids.personOf(r.Pubkey); n != "" {
			g.seedIn[n]++
		}

	case "post.create":
		id, _, content := createdPost(e.Response)
		if id != "" {
			g.registerPost(id, who, t, content)
		}

	case "post.repost":
		post := str(req, "postId")
		g.addEdge(g.interactions, t, "repost", who, postAuthor[post], "subject", post)
		g.addEdge(g.content, t, "reposted", who, post)

	case "post.attachContext":
		// The attacher names the revision author by pubkey: that is the
		// persona-level edge. The post and the dTag are the content edges.
		post := str(req, "postId")
		dtag := str(req, "dTag")
		g.addEdge(g.interactions, t, "check", who, ids.personOf(str(req, "authorPubkey")),
			"dtag", dtag, "subject", post)
		g.addEdge(g.content, t, "checked", who, post, "dtag", dtag)
		g.registerTopic(dtag, "", t)

	case "comment.create":
		// rootId is the post the thread hangs on; parentId, when set, means this
		// is a reply inside the thread rather than a first response.
		root := str(req, "rootId")
		g.addEdge(g.interactions, t, "comment", who, postAuthor[root],
			"agreement", num(req, "agreement"), "quality", num(req, "quality"),
			"subject", root, "threaded", boolAttr(str(req, "parentId") != ""))
		g.addEdge(g.content, t, "commented", who, root,
			"agreement", num(req, "agreement"), "quality", num(req, "quality"))

	case "rating.rate":
		post := str(req, "postId")
		g.addEdge(g.interactions, t, "rating", who, postAuthor[post],
			"agreement", num(req, "agreement"), "quality", num(req, "quality"), "subject", post)
		g.addEdge(g.content, t, "rated", who, post,
			"agreement", num(req, "agreement"), "quality", num(req, "quality"))

	case "community.create":
		post := str(req, "postId")
		g.addEdge(g.interactions, t, "note", who, postAuthor[post], "subject", post)
		g.addEdge(g.content, t, "noted", who, post)

	case "community.vote":
		post := str(req, "postId")
		g.addEdge(g.interactions, t, "checkVote", who, ids.personOf(str(req, "checkAuthor")),
			"agree", boolAttr(truthy(req, "agree")), "subject", post,
			"subjectKind", str(req, "target"))

	case "moderation.flag":
		post := str(req, "postId")
		g.addEdge(g.interactions, t, "label", who, postAuthor[post],
			"value", str(req, "value"), "subject", post)
		g.addEdge(g.content, t, "labelled", who, post, "value", str(req, "value"))

	case "moderation.vote":
		g.addEdge(g.interactions, t, "labelVote", who, ids.personOf(str(req, "labeler")),
			"agree", boolAttr(truthy(req, "agree")), "value", str(req, "value"),
			"subject", str(req, "postId"))

	case "wiki.save":
		// The sim passes the article author's *name* in authorPubkey, so this
		// resolves against the cast directly. It reads as "read someone's
		// article", which is the weakest engagement edge in the set.
		dtag := str(req, "dTag")
		author := str(req, "authorPubkey")
		if _, ok := g.hub[author]; !ok {
			author = ids.personOf(author)
		}
		g.addEdge(g.interactions, t, "wikiRead", who, author, "dtag", dtag)
		g.registerTopic(dtag, "", t)
		g.addEdge(g.content, t, "read", who, "wiki:"+dtag, "dtag", dtag)

	case "wiki.publish":
		dtag := str(req, "dTag")
		g.registerTopic(dtag, who, t)
		g.addEdge(g.content, t, "published", who, "wiki:"+dtag, "dtag", dtag)

	case "wiki.fork":
		// Like wiki.save, the fork names the author of the article it forks by
		// name; the new revision belongs to the forker.
		dtag := str(req, "dTag")
		author := str(req, "author")
		if _, ok := g.hub[author]; !ok {
			author = ids.personOf(author)
		}
		g.addEdge(g.interactions, t, "wikiFork", who, author, "dtag", dtag)
		g.registerTopic(dtag, who, t)
		g.addEdge(g.content, t, "forked", who, "wiki:"+dtag, "dtag", dtag)

	case "wiki.endorse":
		// An endorsement names only a revision id, so the revision pass supplies
		// both the author (the persona edge) and the dTag (the topic edge).
		rev := str(req, "revisionId")
		verdict := str(req, "verdict")
		g.addEdge(g.interactions, t, "wikiEndorse", who, revAuthor[rev], "verdict", verdict, "dtag", revTopic[rev])
		if dtag := revTopic[rev]; dtag != "" {
			g.registerTopic(dtag, "", t)
			g.addEdge(g.content, t, "endorsed", who, "wiki:"+dtag, "dtag", dtag, "verdict", verdict)
		}
	}
}

func (g *extractedGraph) registerPost(id, author string, turn int, content string) {
	if _, ok := g.posts[id]; ok {
		return
	}
	g.posts[id] = &contentNode{
		id:      id,
		class:   "post",
		author:  author,
		turn:    turn,
		excerpt: excerpt(content),
	}
}

func (g *extractedGraph) registerTopic(dtag, publisher string, turn int) {
	if dtag == "" {
		return
	}
	id := "wiki:" + dtag
	if node, ok := g.posts[id]; ok {
		if node.author == "" && publisher != "" {
			node.author = publisher
			node.turn = turn
		}
		return
	}
	g.posts[id] = &contentNode{id: id, class: "topic", author: publisher, turn: turn, excerpt: dtag}
}

// snapshotFile is the exporter's own projection of snapshots/snapshot-*.json.
// pkg/hyfsim reads a narrower projection for the report and keeps both the type
// and its reader unexported, so the shape is restated here rather than widened
// in the package for a tool's benefit.
type snapshotFile struct {
	Turn     int64 `json:"turn"`
	Personas []struct {
		Name                string             `json:"name"`
		FeedTopIDs          []string           `json:"feedTopIds"`
		ComposedTag         string             `json:"composedTag"`
		TrustTop            map[string]float64 `json:"trustTop"`
		PeerTrust           *peerSummary       `json:"peerTrust"`
		NotificationBacklog int                `json:"notificationBacklog"`
	} `json:"personas"`
}

type peerSummary struct {
	Senders int                `json:"senders"`
	Targets int                `json:"targets"`
	Top     map[string]float64 `json:"top"`
}

func readSnapshots(runDir string) ([]snapshotFile, error) {
	entries, err := filepath.Glob(filepath.Join(runDir, "snapshots", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(entries)
	out := make([]snapshotFile, 0, len(entries))
	for _, path := range entries {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", filepath.Base(path), err)
		}
		var snap snapshotFile
		if err := json.Unmarshal(raw, &snap); err != nil {
			return nil, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
		}
		out = append(out, snap)
	}
	return out, nil
}

// applySnapshots turns the per-persona trust views into a temporal edge set.
// A snapshot states who a persona currently trusts at what score, so an edge is
// open from the snapshot that first showed that score until the snapshot that
// changed or dropped it: consecutive windows with the same rounded score merge
// into one interval instead of 48 identical ones.
func (g *extractedGraph) applySnapshots(snaps []snapshotFile, ids *resolve) {
	g.snapshots = len(snaps)
	type open struct {
		edge  *edge
		score float64
	}
	openEdges := map[[2]string]*open{}
	// closeAll ends whatever the last snapshot still asserted, and unlike the two
	// mid-run closes that score is still current at `turn`, so it runs to the last
	// turn of the timeline rather than a turn before it.
	closeAll := func(turn int) {
		for key, o := range openEdges {
			o.edge.t1 = turn
			if o.edge.t1 < o.edge.t0 {
				o.edge.t1 = o.edge.t0
			}
			delete(openEdges, key)
		}
	}

	for i, snap := range snaps {
		turn := int(snap.Turn)
		next := g.maxTurn
		if i+1 < len(snaps) {
			next = int(snaps[i+1].Turn)
		}
		seenThisRound := map[[2]string]bool{}
		for _, p := range snap.Personas {
			if _, ok := g.hub[p.Name]; !ok {
				continue
			}
			if n := len(p.FeedTopIDs); n > g.feedMax[p.Name] {
				g.feedMax[p.Name] = n
			}
			g.notLast[p.Name] = p.NotificationBacklog
			if p.PeerTrust != nil {
				if p.PeerTrust.Senders > g.sendersMax[p.Name] {
					g.sendersMax[p.Name] = p.PeerTrust.Senders
				}
				if p.PeerTrust.Targets > g.targetsMax[p.Name] {
					g.targetsMax[p.Name] = p.PeerTrust.Targets
				}
			}
			scores := map[string]float64{}
			for pk, score := range p.TrustTop {
				scores[pk] = score
			}
			if p.PeerTrust != nil {
				for pk, score := range p.PeerTrust.Top {
					if _, ok := scores[pk]; !ok {
						scores[pk] = score
					}
				}
			}
			for pk, score := range scores {
				dst := ids.personOf(pk)
				if dst == "" || dst == p.Name {
					continue
				}
				key := [2]string{p.Name, dst}
				seenThisRound[key] = true
				rounded := float64(int(score*100+0.5)) / 100
				if cur, ok := openEdges[key]; ok && cur.score == rounded {
					continue
				}
				if cur, ok := openEdges[key]; ok {
					cur.edge.t1 = lastHeldTurn(turn, cur.edge.t0)
					delete(openEdges, key)
				}
				e := &edge{
					src:    p.Name,
					dst:    dst,
					kind:   "trust",
					t0:     turn,
					// Provisional: the next snapshot either extends this window by
					// re-reading the same score or closes it here.
					t1:     lastHeldTurn(next, turn),
					weight: rounded,
					attrs: map[string]string{
						"action":   "trust",
						"crosshub": boolAttr(g.hub[p.Name] != g.hub[dst]),
						"score":    strconv.FormatFloat(rounded, 'g', -1, 64),
					},
				}
				g.trust = append(g.trust, e)
				openEdges[key] = &open{edge: e, score: rounded}
			}
		}
		for key := range openEdges {
			if !seenThisRound[key] {
				openEdges[key].edge.t1 = lastHeldTurn(turn, openEdges[key].edge.t0)
				delete(openEdges, key)
			}
		}
	}
	closeAll(g.maxTurn)

	// Distinct in-degree, for a node attribute that separates "trusted by many"
	// from "trusted often".
	counted := map[[2]string]bool{}
	for _, e := range g.trust {
		key := [2]string{e.src, e.dst}
		if counted[key] {
			continue
		}
		counted[key] = true
		g.trustIn[e.dst]++
	}
}

// rawMap decodes a request payload into a lookup map. hyfsim records requests
// as raw JSON, and every request in the run is an object, so anything else is
// treated as empty rather than being an error worth failing the export over.
func rawMap(raw json.RawMessage) map[string]any {
	var m map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m)
	}
	if m == nil {
		return map[string]any{}
	}
	return m
}

func str(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return v
	case float64:
		return num(m, key)
	case bool:
		return boolAttr(v)
	}
	return ""
}

// num formats a JSON number without Go's trailing zeros, so -0.5 stays -0.5 and
// 1 stays 1 in the CSV and GEXF output alike.
func num(m map[string]any, key string) string {
	v, ok := m[key].(float64)
	if !ok {
		return ""
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func truthy(m map[string]any, key string) bool {
	switch v := m[key].(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return strings.EqualFold(v, "true")
	}
	return false
}

func boolAttr(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

// excerpt collapses whitespace and truncates, so a post node's label stays
// readable in Gephi's data laboratory without dragging a whole article with it.
func excerpt(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(s, `"`, "'")
	const keep = 120
	if len(s) > keep {
		return s[:keep] + "..."
	}
	return s
}
