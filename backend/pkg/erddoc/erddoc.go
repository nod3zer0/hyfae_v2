package erddoc

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"
)

// Generate reads a schema and its notes from disk and renders the diagram.
//
// Both cmd/erddocgen and the freshness test go through this one function:
// a gate that reimplements half of the generation is a gate that passes
// while the committed file is wrong.
func Generate(schemaFile, notesFile string, h Header) (string, error) {
	schemaSQL, err := os.ReadFile(schemaFile)
	if err != nil {
		return "", fmt.Errorf("read schema: %w", err)
	}
	notesMD, err := os.ReadFile(notesFile)
	if err != nil {
		return "", fmt.Errorf("read notes: %w", err)
	}
	s, err := ParseSchema(string(schemaSQL))
	if err != nil {
		return "", fmt.Errorf("%s: %w", schemaFile, err)
	}
	n, err := ParseNotes(string(notesMD))
	if err != nil {
		return "", fmt.Errorf("%s: %w", notesFile, err)
	}
	return Mermaid(s, n, h)
}

// Header names the files a diagram was generated from, so the generated
// file can tell a reader how to regenerate it. A relative path is written
// out as given; keep it relative to backend/, which is where both the
// command and the freshness test are run from.
type Header struct {
	// SchemaPath, NotesPath and OutPath appear in the file's own
	// regeneration line.
	SchemaPath string
	NotesPath  string
	OutPath    string
}

// Mermaid renders a schema and its notes as a mermaid erDiagram.
//
// The layout is fixed rather than tuned per diagram: provenance header,
// then entities grouped by the notes file (each carrying the DDL's own
// comment), then every DB-enforced foreign key, then the notes file's
// hand-curated soft references. Sorting is by name, never by map order, so
// a regeneration that changes nothing produces a diff of nothing.
//
// Rendering validates the pair against each other and returns an error when
// they disagree: a table the notes never placed, a note about a table that
// no longer exists, or a soft reference that turns out to be an enforced
// foreign key after all.
func Mermaid(s *Schema, n *Notes, h Header) (string, error) {
	if err := check(s, n); err != nil {
		return "", err
	}

	rels := relationships(s)
	softs := softRefs(s, n)

	var b strings.Builder
	b.WriteString("erDiagram\n")
	for _, line := range provenance(h, s, len(rels), len(softs), n.Preamble) {
		writeComment(&b, line)
	}

	for _, g := range n.Groups {
		b.WriteString("\n")
		writeComment(&b, "=== "+g.Title+" ===")
		for _, name := range g.Tables {
			t := s.Table(name)
			for _, line := range prose(t, n.Note(t.Name)) {
				writeComment(&b, line)
			}
			if len(t.PrimaryKey) == 0 {
				// Derived from the DDL, not prose from either input: a keyless
				// box would otherwise read as this tool dropping a key.
				writeComment(&b, "(no PRIMARY KEY: a rowid table, so rows are distinct by rowid alone)")
			}
			fmt.Fprintf(&b, "\n    %s {\n", entity(t.Name))
			for _, c := range t.Columns {
				fmt.Fprintf(&b, "        %s %s%s%s\n", mermaidType(c.SQLType), c.Name,
					keyMarker(c), quoted(c.Comment))
			}
			b.WriteString("    }\n")
		}
	}

	b.WriteString("\n    %% === Foreign keys the database enforces ===\n")
	b.WriteString("    %% Each edge is one REFERENCES clause, labelled with the column that\n")
	b.WriteString("    %% carries it. No edge here means no enforced integrity, not no\n")
	b.WriteString("    %% relationship: see the soft references below.\n")
	for _, r := range rels {
		fmt.Fprintf(&b, "\n    %s %s--%s %s : %s\n", entity(r.parent), r.left, r.right, entity(r.child), label(r.label))
	}

	if len(softs) > 0 {
		b.WriteString("\n    %% === Soft references (no foreign key: deliberate, not missing) ===\n")
		for _, r := range softs {
			fmt.Fprintf(&b, "\n    %s |o..o{ %s : %s\n", entity(r.parent), entity(r.child), label(r.label))
		}
	}
	return b.String(), nil
}

// edge is one rendered relationship line.
type edge struct {
	parent, child, label string
	left, right          string
}

// check verifies the notes file and the schema describe the same set of
// tables, in both directions, and that every soft reference is really soft.
func check(s *Schema, n *Notes) error {
	placed := map[string]bool{}
	for _, g := range n.Groups {
		for _, t := range g.Tables {
			if s.Table(t) == nil {
				return fmt.Errorf("notes place table %q (group %q), which the schema does not have", t, g.Title)
			}
			if placed[strings.ToLower(t)] {
				return fmt.Errorf("table %q is placed in more than one group", t)
			}
			placed[strings.ToLower(t)] = true
		}
	}
	seen := map[string]string{}
	for _, t := range s.Tables {
		if !placed[strings.ToLower(t.Name)] {
			return fmt.Errorf("table %q is in the schema but placed by no @group in the notes file", t.Name)
		}
		name := entity(t.Name)
		if name == "" {
			return fmt.Errorf("table %q has no entity name", t.Name)
		}
		if prev, ok := seen[name]; ok {
			return fmt.Errorf("tables %s and %s would render as the same entity %q", prev, t.Name, name)
		}
		seen[name] = t.Name
		for _, c := range t.Columns {
			if c.References == "" || s.Table(c.References) != nil {
				continue
			}
			// Legal SQLite (the target can live in an attached file), but
			// there is nothing to draw an edge to, so stop rather than emit
			// a relationship that points at nothing.
			return fmt.Errorf("table %s.%s references %q, which no CREATE TABLE in this schema defines", t.Name, c.Name, c.References)
		}
	}
	for _, sr := range n.SoftRefs {
		t := s.Table(sr.Table)
		if t == nil {
			return fmt.Errorf(`@softref names table %q, which the schema does not have`, sr.Table)
		}
		if s.Table(sr.Target) == nil {
			return fmt.Errorf("@softref %s.%s points at %q, which the schema does not have", sr.Table, sr.Column, sr.Target)
		}
		c := t.Column(sr.Column)
		if c == nil {
			return fmt.Errorf("@softref %s.%s names no column", sr.Table, sr.Column)
		}
		if c.References != "" {
			return fmt.Errorf("@softref %s.%s is already an enforced foreign key to %s; it belongs in the foreign-key section, not the soft one", sr.Table, sr.Column, c.References)
		}
	}
	return nil
}

// relationships derives an edge per enforced foreign key column. A
// multi-column REFERENCES clause would need its own shape and is rejected at
// parse time, so one column is always the whole key here.
func relationships(s *Schema) []edge {
	var out []edge
	for _, t := range s.Tables {
		for _, c := range t.Columns {
			if c.References == "" {
				continue
			}
			// Child side: at most one row per parent only when the FK column
			// is the child's whole key (note_embeddings holds one vector per
			// note). Being PART of a composite key is not enough - note_tags
			// holds many tags per note, which is why this asks the table
			// rather than reading the column's own PK flag.
			right := "o{"
			if t.UniqueFor([]string{c.Name}) {
				right = "o|"
			}
			// Parent side: a NOT NULL FK must name a parent, a nullable one
			// may point at nothing.
			left := "||"
			if !c.NotNull {
				left = "|o"
			}
			out = append(out, edge{
				parent: c.References, child: t.Name, label: c.Name,
				left: left, right: right,
			})
		}
	}
	sortEdges(out)
	return out
}

// softRefs renders the notes file's curated list; dashed because nothing in
// the database guarantees them.
func softRefs(s *Schema, n *Notes) []edge {
	var out []edge
	for _, sr := range n.SoftRefs {
		c := s.Table(sr.Table).Column(sr.Column)
		label := sr.Label
		if c != nil && !c.NotNull {
			// Say so on the line: "may point at nothing" is the reader's
			// question for a nullable reference either way.
			label += " (nullable)"
		}
		out = append(out, edge{parent: sr.Target, child: sr.Table, label: label})
	}
	sortEdges(out)
	return out
}

func sortEdges(es []edge) {
	sort.SliceStable(es, func(i, j int) bool {
		if !strings.EqualFold(es[i].parent, es[j].parent) {
			return strings.ToLower(es[i].parent) < strings.ToLower(es[j].parent)
		}
		if !strings.EqualFold(es[i].child, es[j].child) {
			return strings.ToLower(es[i].child) < strings.ToLower(es[j].child)
		}
		return strings.ToLower(es[i].label) < strings.ToLower(es[j].label)
	})
}

// provenance writes the header lines that make the file self-explaining.
func provenance(h Header, s *Schema, nRels, nSofts int, preamble []string) []string {
	out := []string{
		"GENERATED FILE - DO NOT EDIT BY HAND.",
		"Rendered from " + h.SchemaPath + " by cmd/erddocgen: every column, type,",
		"key and foreign key below is that DDL, and each entity's prose is the",
		"schema's own comment copied through verbatim. Regenerate (from backend/):",
		"",
		fmt.Sprintf("  go run ./cmd/erddocgen -schema %s -notes %s -out %s",
			h.SchemaPath, h.NotesPath, h.OutPath),
		"",
		"Gate: TestERD_IsUpToDate in pkg/erddoc/freshness_test.go fails the suite",
		"when this file and the schema disagree, the same way pkg/v3/API.md is",
		"gated against the module registry.",
		"",
		fmt.Sprintf("%d tables, %d enforced foreign keys, %d soft references.",
			len(s.Tables), nRels, nSofts),
	}
	if len(preamble) > 0 {
		out = append(out, "")
		for _, p := range preamble {
			if strings.TrimSpace(p) == "" {
				out = append(out, "")
				continue
			}
			out = append(out, wrap(p, 92)...)
		}
	}
	return out
}

// writeComment emits one mermaid comment line. Mermaid ignores everything
// after "%%", so the diagram a renderer draws stays a picture of boxes and
// edges while the file itself carries the explanation.
func writeComment(b *strings.Builder, line string) {
	if strings.TrimSpace(line) == "" {
		b.WriteString("    %%\n")
		return
	}
	b.WriteString("    %% " + line + "\n")
}

// prose lays out a table's explanation: the DDL comments first (they are the
// closest to the code and the ones that cannot lie about columns), then any
// extra prose the notes file added.
func prose(t *Table, extra string) []string {
	var out []string
	paras := append(append([]string{t.Comment}, t.Prose...), extra)
	for _, para := range paras {
		if strings.TrimSpace(para) == "" {
			continue
		}
		out = append(out, wrap(para, 92)...)
		out = append(out, "")
	}
	if len(out) > 0 {
		out = out[:len(out)-1]
	}
	return out
}

// wrap folds one paragraph to comment width on word boundaries. Schema
// comments are written as folded prose, so this keeps the diagram's reading
// width rather than the schema's.
func wrap(paragraph string, width int) []string {
	words := strings.Fields(paragraph)
	if len(words) == 0 {
		return nil
	}
	var (
		lines []string
		cur   strings.Builder
	)
	for _, w := range words {
		if cur.Len() > 0 && cur.Len()+1+len(w) > width {
			lines = append(lines, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 {
			cur.WriteString(" ")
		}
		cur.WriteString(w)
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines
}

// entity turns a table name into the diagram's entity name: PascalCase, one
// to one with the real table, so a reader can grep what they see. The first
// version of docs/ERD.mmd used abstracted names instead (Rating for the
// post_rating table, NodeNode for a relationship) and people read them as if
// they were types in the code.
func entity(table string) string {
	var b strings.Builder
	word := false
	for _, r := range table {
		switch {
		case r == '_' || r == ' ':
			word = false
		case unicode.IsDigit(r) && b.Len() == 0:
			// Mermaid entity names cannot start with a digit.
			b.WriteString("t")
			b.WriteRune(r)
			word = true
		default:
			if b.Len() == 0 || !word {
				b.WriteRune(unicode.ToUpper(r))
			} else {
				b.WriteRune(r)
			}
			word = true
		}
	}
	return b.String()
}

// mermaidType maps a SQLite type keyword to the short word the diagram uses.
// An unmapped type is passed through rather than dropped: an unfamiliar
// declaration is worth seeing, not hiding.
func mermaidType(sqlType string) string {
	switch strings.ToLower(sqlType) {
	case "text", "varchar", "char", "clob":
		return "string"
	case "integer", "int", "tinyint", "smallint", "bigint", "boolean", "bool":
		return "int"
	case "real", "double", "float", "numeric", "decimal":
		return "float"
	case "blob":
		return "blob"
	default:
		return strings.ToLower(sqlType)
	}
}

// label renders a relationship's label: the same escaping as an attribute
// comment, without the leading space the attribute form needs.
func label(s string) string { return strings.TrimSpace(quoted(s)) }

// keyMarker marks a column's key role. Mermaid's combined "PK, FK" form is
// avoided on purpose: a single token parses on every renderer version, and
// every enforced foreign key already appears by name on its own relationship
// line, so nothing is lost.
func keyMarker(c Column) string {
	switch {
	case c.Primary:
		return " PK"
	case c.References != "":
		return " FK"
	case c.Unique:
		return " UK"
	}
	return ""
}

// quoted renders a mermaid attribute/label comment, or nothing when the text
// is empty. Mermaid comments are single-line and cannot contain a quote, so
// both are neutralised rather than assumed absent.
func quoted(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, `"`, "'")
	return ` "` + s + `"`
}
