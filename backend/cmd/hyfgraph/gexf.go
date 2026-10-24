package main

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// attrDef declares one attribute for the GEXF header. Every attribute is
// declared with the type Gephi should read it as, because a numeric-looking
// attribute declared as a string cannot drive a ranking in the layout.
type attrDef struct {
	id    string
	title string
	typ   string // "integer", "float", "string"
}

type gexfNode struct {
	id    string
	label string
	attrs map[string]string
}

type gexfEdge struct {
	id     string
	src    string
	dst    string
	kind   string
	t0     int
	t1     int
	weight float64
	attrs  map[string]string
}

// gexfGraph is a dynamic graph in the shape Gephi imports: static node
// attributes, edges carrying a [start, end) turn interval. Mode is always
// dynamic so the Timeline appears with no manual switch, and timeformat is
// "long" because a hyfsim turn is an integer, not a date.
type gexfGraph struct {
	title    string
	about    string
	nodeDefs []attrDef
	edgeDefs []attrDef
	nodes    []gexfNode
	edges    []gexfEdge
}

func writeGEXF(path string, graph *gexfGraph) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()

	b := &stringWriter{w: w}
	w.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	w.WriteString(`<gexf xmlns="http://gexf.net/1.3" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" version="1.3">` + "\n")
	w.WriteString("\t<meta>\n")
	w.WriteString("\t\t<creator>hyfgraph</creator>\n")
	fmt.Fprintf(b, "\t\t<description>%s</description>\n", esc(graph.about))
	w.WriteString("\t</meta>\n")
	w.WriteString(`	<graph mode="dynamic" defaultedgetype="directed" timeformat="long">` + "\n")

	writeAttrs(w, "node", graph.nodeDefs)
	writeAttrs(w, "edge", graph.edgeDefs)

	w.WriteString("\t\t<nodes>\n")
	for _, n := range graph.nodes {
		fmt.Fprintf(b, "\t\t\t<node id=%s label=%s>\n", attr(n.id), attr(n.label))
		for _, d := range graph.nodeDefs {
			if v := n.attrs[d.id]; v != "" {
				fmt.Fprintf(b, "\t\t\t\t<attvalue for=%s value=%s/>\n", attr(d.id), attr(v))
			}
		}
		w.WriteString("\t\t\t</node>\n")
	}
	w.WriteString("\t\t</nodes>\n")

	w.WriteString("\t\t<edges>\n")
	for _, e := range graph.edges {
		fmt.Fprintf(b, "\t\t\t<edge id=%s source=%s target=%s kind=\"directed\" weight=%s start=%s end=%s>\n",
			attr(e.id), attr(e.src), attr(e.dst), attr(strconv.FormatFloat(e.weight, 'g', -1, 64)),
			attr(strconv.Itoa(e.t0)), attr(strconv.Itoa(e.t1)))
		for _, d := range graph.edgeDefs {
			if v := e.attrs[d.id]; v != "" {
				fmt.Fprintf(b, "\t\t\t\t<attvalue for=%s value=%s/>\n", attr(d.id), attr(v))
			}
		}
		w.WriteString("\t\t\t</edge>\n")
	}
	w.WriteString("\t\t</edges>\n")
	w.WriteString("\t</graph>\n</gexf>\n")
	return w.Flush()
}

func writeAttrs(w *bufio.Writer, class string, defs []attrDef) {
	if len(defs) == 0 {
		return
	}
	fmt.Fprintf(w, "\t\t<attributes class=%q>\n", class)
	for _, d := range defs {
		fmt.Fprintf(w, "\t\t\t<attribute id=%s title=%s type=%s/>\n", attr(d.id), attr(d.title), attr(d.typ))
	}
	w.WriteString("\t\t</attributes>\n")
}

// stringWriter lets the fmt.Fprintf calls write straight into the buffered
// writer without each line paying for a sprintf and a copy.
type stringWriter struct{ w *bufio.Writer }

func (s *stringWriter) Write(p []byte) (int, error) { return s.w.Write(p) }

// attr renders a quoted, escaped XML attribute value. clean() runs first so a
// byte the run log carried but XML forbids cannot reach the file.
func attr(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	_ = xml.EscapeText(&b, []byte(clean(s)))
	b.WriteByte('"')
	return b.String()
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
