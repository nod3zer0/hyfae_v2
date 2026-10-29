package erddoc

import (
	"fmt"
	"strings"
)

// Notes carries the parts of a diagram that no schema can state: which
// tables belong to which part of the system, what a table is for when its
// DDL comment does not say, and which unenforced references are deliberate
// rather than an oversight.
//
// It is a separate file rather than flags or in-code literals because it is
// prose a reader of the diagram needs, and because keeping it markdown
// means the diagram's explanation lives with the diagram instead of in a Go
// string nobody opens.
//
// Format: markdown, with line-oriented directives.
//
//	@group <Title>                   starts a section; entities render in
//	                                 this order
//	@table <name>                    places a table in the current section
//	@note <name> <text...>           extra prose for a table, continuing on
//	                                 the following lines until a blank line
//	                                 or the next directive
//	@softref <tbl>.<col> <t> <text>  an unenforced reference worth drawing
//
// Everything before the first directive is the preamble, reproduced at the
// top of the diagram; markdown headings are dropped. Every table must be
// placed in exactly one group, and every directive must name something the
// schema actually has, in both directions: a notes file that no longer
// matches its schema fails the gate rather than quietly dropping an entity
// from the picture.
type Notes struct {
	// Preamble is the markdown above the first directive.
	Preamble []string
	// Groups are the sections, in the order the diagram presents them.
	Groups []Group
	// SoftRefs are the hand-curated, unenforced references.
	SoftRefs []SoftRef

	// noteFor/noteText hold each table's @note block, keyed by the table's
	// real name as placed by an @table line.
	noteFor  []string
	noteText [][]string
}

// Group is one section of the diagram and the tables it explains.
type Group struct {
	Title  string
	Tables []string
}

// SoftRef is a reference the DDL does not enforce, named by the child's
// column and the table it points at.
type SoftRef struct {
	Table  string
	Column string
	Target string
	Label  string
}

// ParseNotes reads a notes file. An unknown directive or a malformed line
// is an error: a silently ignored directive is a piece of the diagram going
// missing with nothing failing.
func ParseNotes(src string) (*Notes, error) {
	var (
		n       Notes
		inGroup bool
		// openNote is the table whose @note block the next free-text line
		// continues, the same way a comment block belongs to the statement
		// below it.
		openNote = ""
	)
	for i, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		text := strings.TrimSpace(line)

		switch {
		case text == "":
			openNote = ""
			continue

		case strings.HasPrefix(text, "#"):
			// A markdown heading documents the notes file, not the diagram.
			openNote = ""
			continue

		case strings.HasPrefix(text, "@"):
			openNote = ""
			verb := strings.Fields(text)[0]
			rest := strings.TrimSpace(strings.TrimPrefix(text, verb))
			switch strings.ToLower(verb) {
			case "@group":
				if rest == "" {
					return nil, fmt.Errorf("notes line %d: @group needs a title", i+1)
				}
				n.Groups = append(n.Groups, Group{Title: rest})
				inGroup = true
			case "@table":
				if !inGroup {
					return nil, fmt.Errorf("notes line %d: @table %s appears before any @group", i+1, rest)
				}
				if rest == "" {
					return nil, fmt.Errorf("notes line %d: @table needs a table name", i+1)
				}
				g := &n.Groups[len(n.Groups)-1]
				if containsFold(g.Tables, rest) {
					return nil, fmt.Errorf("notes line %d: table %s is placed twice in group %q", i+1, rest, g.Title)
				}
				g.Tables = append(g.Tables, rest)
			case "@note":
				target, body, ok := strings.Cut(rest, " ")
				if target == "" {
					return nil, fmt.Errorf("notes line %d: @note needs a table name", i+1)
				}
				if !ok {
					body = ""
				}
				if !n.knownTable(target) {
					return nil, fmt.Errorf("notes line %d: @note %s names no table placed by an @table line", i+1, target)
				}
				idx := n.noteSlot(target)
				n.noteText[idx] = append(n.noteText[idx], body)
				openNote = target
			case "@softref":
				ref, err := parseSoftRef(rest)
				if err != nil {
					return nil, fmt.Errorf("notes line %d: %w", i+1, err)
				}
				n.SoftRefs = append(n.SoftRefs, ref)
			default:
				return nil, fmt.Errorf("notes line %d: unknown directive %q", i+1, verb)
			}
			continue

		case openNote != "":
			idx := n.noteSlot(openNote)
			n.noteText[idx] = append(n.noteText[idx], text)
			continue
		}

		if len(n.Groups) > 0 {
			return nil, fmt.Errorf("notes line %d: free text outside a directive block (put it in the preamble above the first @group, or under an @note)", i+1)
		}
		n.Preamble = append(n.Preamble, strings.TrimRight(line, " "))
	}
	return &n, nil
}

// noteSlot returns the index of a table's note block, opening one on first
// use so @note may come before or after its @table line.
func (n *Notes) noteSlot(table string) int {
	for i, t := range n.noteFor {
		if strings.EqualFold(t, table) {
			return i
		}
	}
	// Store the name as the schema spells it, so a notes file written in a
	// different case still renders.
	real := table
	if placed, ok := n.findTable(table); ok {
		real = placed
	}
	n.noteFor = append(n.noteFor, real)
	n.noteText = append(n.noteText, nil)
	return len(n.noteFor) - 1
}

// knownTable reports whether an @table line has placed the table.
func (n *Notes) knownTable(table string) bool {
	_, ok := n.findTable(table)
	return ok
}

func (n *Notes) findTable(table string) (string, bool) {
	for _, g := range n.Groups {
		for _, t := range g.Tables {
			if strings.EqualFold(t, table) {
				return t, true
			}
		}
	}
	return "", false
}

// Note returns a table's extra prose, or "" when the notes file wrote none.
func (n *Notes) Note(table string) string {
	for i, t := range n.noteFor {
		if strings.EqualFold(t, table) {
			return strings.Join(nonEmpty(n.noteText[i]), " ")
		}
	}
	return ""
}

func parseSoftRef(rest string) (SoftRef, error) {
	src, targetAndLabel, _ := strings.Cut(rest, " ")
	target, label, _ := strings.Cut(strings.TrimSpace(targetAndLabel), " ")
	before, col, _ := strings.Cut(src, ".")
	if src == "" || col == "" {
		return SoftRef{}, fmt.Errorf(`@softref wants "<table>.<column> <target> <label>", got %q`, rest)
	}
	if strings.TrimSpace(target) == "" || strings.TrimSpace(label) == "" {
		return SoftRef{}, fmt.Errorf("@softref %s needs a target table and a label", src)
	}
	return SoftRef{Table: before, Column: col, Target: target, Label: strings.TrimSpace(label)}, nil
}

func containsFold(hay []string, needle string) bool {
	for _, s := range hay {
		if strings.EqualFold(s, needle) {
			return true
		}
	}
	return false
}

func nonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
