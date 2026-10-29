// Package erddoc renders a mermaid erDiagram from a SQLite schema file,
// so a committed diagram can never describe a column the schema does not
// have.
//
// The diagrams this replaces went stale exactly the way docs/API.md used
// to: they were written by hand from a schema that kept moving, and
// nothing failed when they fell behind (docs/ERD.mmd documented the legacy
// swarm database as if it were the whole store, years after the v3 engine
// grew its own). The fix is the one pkg/v3/apidoc already applies to the
// API docs — derive the artifact from the thing it describes, and gate the
// committed copy against a fresh generation (see freshness_test.go).
//
// Two rules keep the output honest, and both are the reason there is no
// second input format here:
//
//   - Every column, type, key and foreign key comes from the DDL. Nothing
//     is inferred from names: a column called author_pubkey that carries
//     no REFERENCES clause is not a foreign key, and drawing an edge for
//     it would claim an integrity guarantee the database does not give.
//   - Prose that cannot be derived (what a table is FOR, which tables
//     belong together, which unenforced references are deliberate) comes
//     from a notes file, and every table-level comment in the diagram is
//     the schema's own DDL comment copied through verbatim. Prose the
//     schema already carries is never retyped, because retyped prose is
//     prose that drifts.
package erddoc

import (
	"fmt"
	"regexp"
	"strings"
)

// tableStart names the table a CREATE TABLE line introduces. It stops
// after the name on purpose: tableBody then checks what follows, so a
// statement shape this parser cannot read (a one-line table, a TEMP or
// VIEW variant) surfaces as an error instead of going unnoticed.
var tableStart = regexp.MustCompile(`(?i)^CREATE TABLE (?:IF NOT EXISTS )?"?([A-Za-z_][A-Za-z0-9_]*)"?(.*)$`)

// Column is one column as its CREATE TABLE clause declares it.
type Column struct {
	Name string
	// SQLType is the type keyword from the DDL, lowercased and with any
	// length/precision suffix dropped ("varchar(64)" -> "varchar").
	SQLType string
	Primary bool
	Unique  bool
	NotNull bool
	// References names the table an inline REFERENCES clause points at,
	// or "" when the column carries no enforced foreign key. An empty
	// value here is not a statement that the column never points at a
	// row elsewhere — most of this schema's pubkey and event-id columns
	// point at rows deliberately (see a Notes file's @softref lines); it
	// means SQLite will not enforce it.
	References string
	// Comment is the DDL's own end-of-line comment for the column, if it
	// wrote one. Comment blocks ABOVE a column are design prose and are
	// not attached to it: they describe the table's mechanism, not one
	// field, and would turn every entity box into a wall of text.
	Comment string
}

// Table is one CREATE TABLE statement.
type Table struct {
	Name    string
	Columns []Column
	// PrimaryKey is the table's column order: the PRIMARY KEY columns
	// (inline or table-level), falling back to a lone UNIQUE column, so
	// an edge can ask "can this child table hold more than one row per
	// parent?".
	PrimaryKey []string
	// Uniques holds each table-level UNIQUE column set, kept as sets rather
	// than flattened onto the columns because which columns share a
	// constraint is the fact that matters (see UniqueFor).
	Uniques [][]string
	// Comment is the contiguous DDL comment block above the statement, with
	// the leading "--" stripped and the lines joined.
	Comment string
	// Prose holds the comment blocks written INSIDE the body, one entry per
	// block. They sit beside individual columns but explain the table's
	// mechanism, so the diagram renders them as table prose (see
	// Column.Comment for what does attach to a column).
	Prose []string
}

// Column returns the named column, or nil.
func (t *Table) Column(name string) *Column {
	for i := range t.Columns {
		if strings.EqualFold(t.Columns[i].Name, name) {
			return &t.Columns[i]
		}
	}
	return nil
}

// UniqueFor reports whether the given columns, taken as a foreign key,
// can identify at most one row of this table: true only when some declared
// key fits inside them. note_embeddings' note_id is its whole primary key,
// so one vector per note; note_tags' note_id is half of its key, so a note
// has as many tag rows as it has tags. Containment runs this way on
// purpose — a column being PART of the key says nothing about uniqueness,
// and reading it the other way round once drew "at most one tag per note".
func (t *Table) UniqueFor(cols []string) bool {
	if len(cols) == 0 {
		return false
	}
	given := make(map[string]bool, len(cols))
	for _, c := range cols {
		given[strings.ToLower(c)] = true
	}
	if len(t.PrimaryKey) == len(cols) {
		whole := true
		for _, c := range t.PrimaryKey {
			if !given[strings.ToLower(c)] {
				whole = false
				break
			}
		}
		if whole {
			return true
		}
	}
	for _, set := range t.Uniques {
		inside := true
		for _, c := range set {
			if !given[strings.ToLower(c)] {
				inside = false
				break
			}
		}
		if inside {
			return true
		}
	}
	if len(cols) == 1 {
		if c := t.Column(cols[0]); c != nil && c.Unique {
			return true
		}
	}
	return false
}

// Schema is a parsed schema file: its tables in declaration order.
type Schema struct {
	Tables []Table
}

// Table returns the named table, or nil.
func (s *Schema) Table(name string) *Table {
	for i := range s.Tables {
		if strings.EqualFold(s.Tables[i].Name, name) {
			return &s.Tables[i]
		}
	}
	return nil
}

// ParseSchema reads CREATE TABLE statements out of a SQLite schema file.
//
// It understands the subset these two schema files are written in: one
// statement per table, its body one clause per line (a constraint may
// wrap), column-level constraints only, and "--" comments. Anything else
// is an error rather than a silent skip — a diagram that quietly stops
// listing a table is worse than a build that stops, which is the whole
// failure mode this package exists to close.
func ParseSchema(src string) (*Schema, error) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")

	var (
		s       Schema
		pending []string // contiguous comment lines above the next statement
	)
	for i := 0; i < len(lines); i++ {
		raw := strings.TrimSpace(lines[i])

		upper := strings.ToUpper(raw)
		switch {
		case raw == "":
			pending = nil
			continue

		case strings.HasPrefix(raw, "--"):
			pending = append(pending, strings.TrimSpace(strings.TrimPrefix(raw, "--")))
			continue

		case strings.HasPrefix(upper, "CREATE VIEW"), strings.HasPrefix(upper, "CREATE TRIGGER"),
			strings.HasPrefix(upper, "CREATE TEMP"), strings.HasPrefix(upper, "CREATE VIRTUAL"):
			return nil, fmt.Errorf("line %d: %s is not documented by this generator; either rewrite it as a plain table or say so here rather than shipping a diagram that omits it", i+1, raw)

		case tableStart.MatchString(raw):
			match := tableStart.FindStringSubmatch(raw)
			name, open := match[1], strings.TrimSpace(match[2])
			if open != "(" {
				return nil, fmt.Errorf("line %d: unsupported CREATE TABLE shape (%q): the parser expects the statement to open with a lone trailing \"(\"", i+1, raw)
			}
			body, next, err := tableBody(lines, i)
			if err != nil {
				return nil, fmt.Errorf("table %s: %w", name, err)
			}
			t, err := parseTable(name, body, pending)
			if err != nil {
				return nil, err
			}
			s.Tables = append(s.Tables, *t)
			pending = nil
			i = next
			continue
		}

		// Any other statement (PRAGMA, CREATE INDEX, ...) ends the comment
		// block above it: that prose describes the index, not the next
		// table, and attributing it forwards would put a rationale on the
		// wrong entity.
		pending = nil
	}
	if len(s.Tables) == 0 {
		return nil, fmt.Errorf("no CREATE TABLE statements found")
	}
	return &s, nil
}

// tableBody collects a CREATE TABLE's body lines, returning the index of
// the line that closed it, which is how both schema files are written. A
// statement this shape cannot describe is rejected by the caller rather than
// guessed at here.
func tableBody(lines []string, start int) (body []string, next int, err error) {
	// The CREATE line's own open paren puts the body at depth 1; the
	// statement ends on the line that brings it back to 0.
	depth := 1
	for i := start + 1; i < len(lines); i++ {
		body = append(body, lines[i])
		depth = depthAfter(lines[i], depth)
		if depth == 0 {
			return body[:len(body)-1], i, nil
		}
		if depth < 0 {
			return nil, 0, fmt.Errorf("unbalanced paren on line %d", i+1)
		}
	}
	return nil, 0, fmt.Errorf("statement is never closed")
}

// depthAfter reports the paren depth after one line, ignoring parens inside
// a string literal or a comment (DEFAULT '(' is a value, not a clause).
func depthAfter(line string, depth int) int {
	inString := false
	code, _ := splitComment(line)
	for _, r := range code {
		switch {
		case r == '\'':
			inString = !inString
		case inString:
		case r == '(':
			depth++
		case r == ')':
			depth--
		}
	}
	return depth
}

// splitComment separates a line's SQL from its "--" comment, ignoring a
// "--" that appears inside a single-quoted string literal.
func splitComment(line string) (code, comment string) {
	inString := false
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\'':
			inString = !inString
		case !inString && i+1 < len(line) && line[i] == '-' && line[i+1] == '-':
			return line[:i], strings.TrimSpace(line[i+2:])
		}
	}
	return line, ""
}

// parseTable turns a table's body lines into a Table.
func parseTable(name string, body []string, doc []string) (*Table, error) {
	t := &Table{Name: name, Comment: strings.Join(doc, " ")}

	var (
		clause   strings.Builder
		trailing string // end-of-line comment(s) belonging to the open clause
		depth    int
		inString bool
		// block accumulates a run of comment-only lines inside the body.
		block []string
	)
	endBlock := func() {
		if len(block) > 0 {
			t.Prose = append(t.Prose, strings.Join(block, " "))
			block = nil
		}
	}
	flushClause := func() error {
		c := strings.TrimSpace(clause.String())
		comment := trailing
		clause.Reset()
		trailing = ""
		if c == "" {
			return nil
		}
		return applyClause(t, c, comment)
	}

	for _, line := range body {
		code, comment := splitComment(line)
		if strings.TrimSpace(code) == "" {
			// A comment-only line inside a body is design prose. It sits
			// next to one column but explains the mechanism the whole table
			// implements (why the flag exists, what evicts it), so it joins
			// the table's paragraph rather than a single attribute's comment;
			// an attribute comment could only ever be one short line.
			if comment == "" {
				endBlock()
			} else {
				block = append(block, comment)
			}
			continue
		}
		endBlock()
		trailing = strings.TrimSpace(trailing + " " + comment)

		for _, r := range code {
			switch {
			case r == '\'':
				inString = !inString
			case inString:
			case r == '(':
				depth++
			case r == ')':
				depth--
			case r == ',' && depth == 0:
				if err := flushClause(); err != nil {
					return nil, fmt.Errorf("table %s: %w", name, err)
				}
				continue
			}
			clause.WriteRune(r)
		}
		clause.WriteRune(' ')
		// A complete clause ends the line when parens are balanced; a
		// wrapped constraint (a CHECK that continues below) stays open
		// until its paren closes, so its text never splits across clauses.
		if depth == 0 && !inString {
			if err := flushClause(); err != nil {
				return nil, fmt.Errorf("table %s: %w", name, err)
			}
		}
	}
	endBlock()
	if err := flushClause(); err != nil {
		return nil, fmt.Errorf("table %s: %w", name, err)
	}
	if len(t.Columns) == 0 {
		return nil, fmt.Errorf("table %s: no columns parsed", name)
	}
	// PrimaryKey was filled while parsing: by each column's own PRIMARY KEY
	// clause, and by a table-level one in its declared order. Collecting it
	// again here would list every key column twice and make a one-column key
	// look composite.
	//
	// A table with no PRIMARY KEY is legal SQLite (contribution_ledger is
	// one: an append-only ledger identified by rowid alone) and worth
	// showing as such, so it is not an error here. The renderer says it out
	// loud rather than letting an empty key read as an oversight.
	return t, nil
}

// applyClause records one body clause: a table-level constraint, or a
// column and the constraints declared on it inline.
func applyClause(t *Table, clause, comment string) error {
	head, rest := firstWord(clause)
	// "UNIQUE(a, b)" and "CHECK(a IN (...))" open their paren with no space,
	// so the keyword ends at the paren rather than the first blank. Without
	// this the whole constraint reads as a column named "UNIQUE(a,".
	if i := strings.IndexByte(head, '('); i >= 0 {
		rest = strings.TrimSpace(head[i:] + " " + rest)
		head = head[:i]
	}
	switch strings.ToUpper(head) {
	case "":
		return nil

	case "PRIMARY":
		if rest == "" || !strings.HasPrefix(strings.ToUpper(rest), "KEY") {
			return fmt.Errorf("unsupported constraint %q", clause)
		}
		cols, err := parenList(clause)
		if err != nil {
			return err
		}
		for _, c := range cols {
			col := t.Column(c)
			if col == nil {
				return fmt.Errorf("PRIMARY KEY names unknown column %q", c)
			}
			col.Primary = true
			t.PrimaryKey = append(t.PrimaryKey, c)
		}
		return nil

	case "UNIQUE":
		cols, err := parenList(clause)
		if err != nil {
			return err
		}
		t.Uniques = append(t.Uniques, cols)
		for _, c := range cols {
			col := t.Column(c)
			if col == nil {
				return fmt.Errorf("UNIQUE names unknown column %q", c)
			}
			// Only a one-column constraint makes that column alone
			// distinct; UNIQUE(a, b) does not make a unique.
			if len(cols) == 1 {
				col.Unique = true
			}
		}
		// A table with no PRIMARY KEY but a UNIQUE key still has an
		// identity for edge-cardinality purposes: that unique index is
		// what a one-to-one child would reference.
		if len(t.PrimaryKey) == 0 {
			t.PrimaryKey = cols
		}
		return nil

	case "CHECK", "FOREIGN", "CONSTRAINT":
		// A table-level CHECK says nothing about keys or edges; a table-
		// level FOREIGN KEY would, but neither schema uses one (every
		// reference here is column-level). Error loudly if that changes
		// rather than drawing an ERD that omits a real relationship.
		if strings.EqualFold(head, "FOREIGN") || strings.EqualFold(head, "CONSTRAINT") {
			return fmt.Errorf("table-level %s constraint is not supported: %q", head, clause)
		}
		return nil
	}

	// A column definition: "<name> <type> [constraints...]".
	name := unquote(head)
	typ, _ := firstWord(rest)
	if typ == "" {
		return fmt.Errorf("column %q declares no type", name)
	}
	col := Column{Name: name, SQLType: strings.ToLower(strings.SplitN(typ, "(", 2)[0])}
	upper := " " + strings.ToUpper(rest) + " "
	col.Primary = strings.Contains(upper, "PRIMARY KEY")
	col.Unique = strings.Contains(upper, "UNIQUE")
	// PRIMARY KEY implies NOT NULL in SQLite, so it counts even when the
	// DDL never writes the words; UNIQUE deliberately does not (a UNIQUE
	// column may hold NULL, and several here rely on that).
	col.NotNull = col.Primary || strings.Contains(upper, "NOT NULL")
	if col.Primary {
		t.PrimaryKey = append(t.PrimaryKey, name)
	}
	if ref := referencesTarget(rest); ref != "" {
		col.References = ref
	}
	col.Comment = strings.TrimSpace(comment)
	t.Columns = append(t.Columns, col)
	return nil
}

// referencesTarget pulls the table name out of an inline REFERENCES
// clause ("references notes(id) on delete cascade" -> "notes").
func referencesTarget(s string) string {
	upper := strings.ToUpper(s)
	i := strings.Index(upper, "REFERENCES")
	if i < 0 {
		return ""
	}
	_, rest := firstWord(s[i:])
	target, _ := firstWord(rest)
	// "references notes(id)" names the table and the column with no space
	// between them, so the target ends at the paren.
	target = strings.SplitN(strings.TrimSpace(target), "(", 2)[0]
	return strings.ToLower(unquote(target))
}

// firstWord splits off the leading whitespace-delimited word, keeping the
// remainder verbatim (parenthesised lists must survive intact).
func firstWord(s string) (head, rest string) {
	s = strings.TrimSpace(s)
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i+1:]
}

// parenList reads the comma-separated identifiers of a "(a, b)" suffix.
func parenList(clause string) ([]string, error) {
	open := strings.Index(clause, "(")
	close := strings.LastIndex(clause, ")")
	if open < 0 || close < open {
		return nil, fmt.Errorf("constraint %q has no parenthesised column list", clause)
	}
	var cols []string
	for _, part := range strings.Split(clause[open+1:close], ",") {
		name := unquote(strings.TrimSpace(part))
		if name == "" {
			continue
		}
		cols = append(cols, name)
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("constraint %q names no columns", clause)
	}
	return cols, nil
}

func unquote(s string) string {
	for _, q := range []string{`"`, "`", "'"} {
		s = strings.Trim(s, q)
	}
	return s
}
