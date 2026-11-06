package main

import (
	"encoding/csv"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// edgeColumns is the union of attributes the three edge families produce. The
// first eight are the columns Gephi's edge-table importer recognises on its own
// (Id, Source, Target, Type, Label, Weight and the Start/End interval), so
// opening a CSV here needs no manual column mapping; the rest land as edge
// attributes. Sparse by design - a follow row leaves agreement empty.
var edgeColumns = []string{
	"Id", "Source", "Target", "Type", "Label", "Weight", "Start", "End",
	"action", "actions", "crosshub", "agreement", "quality", "agree", "value",
	"dtag", "subject", "subjectKind", "verdict", "threaded", "score",
}

// personaColumns and contentColumns lead with Gephi's recognised Id/Label pair,
// and carry the node's own Start/End turn interval next to them: a node table
// imported into a dynamic workspace needs those two, or the Timeline has no
// lifetime to place the node in - the same reason the GEXF nodes carry them.
var (
	personaColumns = []string{
		"Id", "Label", "Start", "End", "class", "hub", "hub_url", "stances", "activity_rate",
		"seeded_out", "seeded_in", "acts", "posts", "first_turn", "last_turn",
		"feed_max", "notifications_last", "trust_senders_max",
		"trust_targets_max", "trust_in", "edges",
	}
	contentColumns = []string{
		"Id", "Label", "Start", "End", "class", "hub", "author", "dtag", "turn", "excerpt", "edges",
	}
)

// table is a CSV-shaped node table: a fixed column order plus rows keyed by
// node id, so the same rows can drive the GEXF writer too.
type table struct {
	columns []string
	rows    [][]string
}

func newTable(columns []string) *table {
	return &table{columns: columns}
}

// set appends a row, mapping attribute names onto the declared columns and
// leaving the ones the row does not carry empty.
func (t *table) set(id, label string, attrs map[string]string) {
	row := make([]string, len(t.columns))
	for i, col := range t.columns {
		switch col {
		case "Id":
			row[i] = id
		case "Label":
			row[i] = label
		default:
			row[i] = attrs[col]
		}
	}
	t.rows = append(t.rows, row)
}

func writeNodeTable(path string, t *table) error {
	return writeCSV(path, append([]string{"Id", "Label"}, t.columns[2:]...), t.rows)
}

func writeCSV(path string, header []string, rows [][]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if err := w.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = clean(cell)
		}
		if err := w.Write(cells); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// clean makes a value safe to write into a CSV cell. Post bodies in a run log
// can carry bytes that are not valid UTF-8 - an emoji truncated mid-sequence by
// a token limit shows up here - and Gephi's CSV reader rejects such a file
// outright, so an invalid byte becomes "?" and a control character, including a
// newline that would split the row, becomes a space.
func clean(s string) string {
	s = strings.ToValidUTF8(s, "?")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// writeEdgeTable emits one row per edge. Start/End carry the lifetime in turns,
// which is what makes the CSV usable for a dynamic Gephi workspace as well as a
// static one.
func writeEdgeTable(path string, edges []*edge) error {
	header := append([]string{}, edgeColumns...)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if err := w.Write(header); err != nil {
		return err
	}
	for _, e := range edges {
		row := make([]string, 0, len(header))
		for _, col := range header {
			row = append(row, edgeCell(e, col))
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func edgeCell(e *edge, col string) string {
	switch col {
	case "Id":
		return e.id
	case "Source":
		return e.src
	case "Target":
		return e.dst
	case "Type":
		return "directed"
	case "Label":
		return e.kind
	case "Weight":
		return strconv.FormatFloat(e.weight, 'g', -1, 64)
	case "Start":
		return strconv.Itoa(e.t0)
	case "End":
		return strconv.Itoa(e.t1)
	case "action":
		return e.kind
	default:
		return e.attrs[col]
	}
}

// aggregate collapses the per-act edge list to one row per
// (source, target, action) with the act count as weight and the observed span
// as Start/End. This is the shape a static layout wants: edge thickness means
// relationship strength instead of one hairline per act.
func aggregate(edges []*edge, lastTurn int) []*edge {
	type key struct{ src, dst, kind string }
	byKey := map[key]*edge{}
	order := []key{}
	for _, e := range edges {
		k := key{e.src, e.dst, e.kind}
		cur, ok := byKey[k]
		if !ok {
			merged := &edge{
				src:    e.src,
				dst:    e.dst,
				kind:   e.kind,
				t0:     e.t0,
				t1:     e.t1,
				weight: 0,
				attrs:  map[string]string{},
			}
			byKey[k] = merged
			order = append(order, k)
			cur = merged
		}
		cur.weight += 1
		if e.t0 < cur.t0 {
			cur.t0 = e.t0
		}
		if e.t1 > cur.t1 {
			cur.t1 = e.t1
		}
		for name, v := range e.attrs {
			if name == "action" {
				continue
			}
			if _, seen := cur.attrs[name]; !seen && v != "" {
				cur.attrs[name] = v
			}
		}
	}
	out := make([]*edge, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].kind != out[j].kind {
			return out[i].kind < out[j].kind
		}
		return out[i].weight > out[j].weight
	})
	for i, e := range out {
		e.id = "a" + strconv.Itoa(i+1)
	}
	_ = lastTurn
	return out
}

// closeEdges stamps the still-open lifetimes onto the run's last turn and hands
// out stable ids, so the CSV, the GEXF and a re-import all agree on which row is
// which edge.
func (g *extractedGraph) closeEdges() {
	sets := map[string][]*edge{
		g.interactions.name: g.interactions.edges,
		g.content.name:      g.content.edges,
		"t":                 g.trust,
	}
	for family, list := range sets {
		for i, e := range list {
			if e.t1 == openEnd {
				e.t1 = g.maxTurn
				if e.t1 < e.t0 {
					e.t1 = e.t0
				}
			}
			e.id = family + strconv.Itoa(i+1)
			e.srcHub, e.dstHub = g.hub[e.src], g.hub[e.dst]
		}
	}
}
