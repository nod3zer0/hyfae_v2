// The freshness contract for the committed ERDs, the same arrangement
// pkg/v3/apidoc_freshness_test.go gives the API docs: the diagram is
// regenerated here and compared byte for byte against the committed file,
// so a migration that is not followed by a regeneration fails the suite
// instead of leaving a diagram describing a database that no longer exists.
//
// That failure mode is not hypothetical. docs/ERD.mmd documented the legacy
// swarm schema for months as though it were the whole store, with nothing
// saying the v3 engine's own 44-table database had no diagram at all.
package erddoc

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// diagram names one committed output and the two inputs it comes from.
type diagram struct {
	name, schema, notes, out string
}

// diagrams lists what gets generated from what. Paths are relative to this
// package, matching how the freshness test for API.md resolves its own, and
// identical to the flags cmd/erddocgen is documented to be run with.
var diagrams = []diagram{
	{
		name:   "v3 engine database (hyfae_v3.db)",
		schema: "../../pkg/v3/repository/sql/schema.sql",
		notes:  "../../docs/ERD-notes.md",
		out:    "../../docs/ERD.mmd",
	},
	{
		name:   "legacy swarm database (hyfae.db)",
		schema: "../../pkg/store/sql/schema.sql",
		notes:  "../../docs/ERD-swarm-notes.md",
		out:    "../../docs/ERD-swarm.mmd",
	},
}

func TestERD_IsUpToDate(t *testing.T) {
	for _, d := range diagrams {
		t.Run(d.name, func(t *testing.T) {
			want, err := Generate(d.schema, d.notes, Header{
				SchemaPath: rel(d.schema),
				NotesPath:  rel(d.notes),
				OutPath:    rel(d.out),
			})
			if err != nil {
				t.Fatalf("generate %s: %v", d.out, err)
			}
			got, err := os.ReadFile(d.out)
			if err != nil {
				t.Fatalf("read %s: %v", d.out, err)
			}
			if string(got) != want {
				t.Fatalf("%s is out of date with %s - regenerate via `go run ./cmd/erddocgen -schema %s -notes %s -out %s` (from backend/) and commit the result",
					rel(d.out), rel(d.schema), rel(d.schema), rel(d.notes), rel(d.out))
			}
		})
	}
}

// TestERD_MermaidShape is a stand-in for a renderer, which this machine
// cannot run (mmdc needs a browser; see the Makefile's docs target). It
// cannot prove the diagram looks right, and says nothing about layout or
// legibility. What it does prove is that every line the renderer reads is
// one of the four forms mermaid expects, so a generator bug that emits a
// half-formed statement - a target table that never resolved, a stray
// separator - fails here instead of showing up as an unrenderable file.
func TestERD_MermaidShape(t *testing.T) {
	var (
		entityOpen = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9]*) \{$`)
		attribute  = regexp.MustCompile(`^[a-z][a-z0-9]* [A-Za-z_][A-Za-z0-9_]*( (PK|FK|UK))?( "[^"]*")?$`)
		edge       = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9]*) (\|\||\|o|\}o|\|\})--(\|\||\|o|\}o|\|\}|o\||o\{|\|\{|\}\||\}\})( [A-Za-z][A-Za-z0-9]*) : ("[^"]+"|[A-Za-z_][A-Za-z0-9_]*)$`)
		softEdge   = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9]*) (\|\||\|o|\}o|\|\})\.\.(\|\||\|o|\}o|\|\}|o\||o\{|\|\{|\}\||\}\})( [A-Za-z][A-Za-z0-9]*) : ("[^"]+"|[A-Za-z_][A-Za-z0-9_]*)$`)
	)
	for _, d := range diagrams {
		t.Run(rel(d.out), func(t *testing.T) {
			raw, err := os.ReadFile(d.out)
			if err != nil {
				t.Fatalf("read %s: %v", d.out, err)
			}
			lines := strings.Split(string(raw), "\n")
			if len(lines) == 0 || strings.TrimSpace(lines[0]) != "erDiagram" {
				t.Fatalf("first line must be the diagram type, got %q", lines[0])
			}
			inEntity := false
			entities, edges := 0, 0
			for i, line := range lines[1:] {
				text := strings.TrimSpace(line)
				switch {
				case text == "" || strings.HasPrefix(text, "%%"):
					// Blank or comment: mermaid never reads these.
				case text == "}":
					if !inEntity {
						t.Errorf("line %d: closing brace outside an entity", i+2)
					}
					inEntity = false
				case inEntity:
					if !attribute.MatchString(text) {
						t.Errorf("line %d: %q is not a mermaid attribute", i+2, text)
					}
				case strings.HasSuffix(text, "{"):
					if !entityOpen.MatchString(text) {
						t.Errorf("line %d: %q is not a mermaid entity header", i+2, text)
					}
					inEntity = true
					entities++
				default:
					if edge.MatchString(text) || softEdge.MatchString(text) {
						edges++
						continue
					}
					t.Errorf("line %d: %q is neither an entity, an attribute, nor a relationship", i+2, text)
				}
			}
			if inEntity {
				t.Error("file ends inside an entity block")
			}
			// A diagram that quietly shrank to nothing would pass every check
			// above, so the counts from the file are compared against the
			// counts the schema and notes actually describe.
			s, n, err := load(t, d)
			if err != nil {
				t.Fatal(err)
			}
			if entities != len(s.Tables) {
				t.Errorf("%d entities rendered, %d tables in the schema", entities, len(s.Tables))
			}
			var enforced int
			for _, tbl := range s.Tables {
				for _, c := range tbl.Columns {
					if c.References != "" {
						enforced++
					}
				}
			}
			if want := enforced + len(n.SoftRefs); edges != want {
				t.Errorf("%d relationships rendered, %d expected (%d enforced foreign keys + %d soft references)",
					edges, want, enforced, len(n.SoftRefs))
			}
		})
	}
}

// load re-parses a diagram's inputs so a shape check can compare what the
// committed file shows against what the schema says.
func load(t *testing.T, d diagram) (*Schema, *Notes, error) {
	t.Helper()
	schemaSQL, err := os.ReadFile(d.schema)
	if err != nil {
		return nil, nil, err
	}
	notesMD, err := os.ReadFile(d.notes)
	if err != nil {
		return nil, nil, err
	}
	s, err := ParseSchema(string(schemaSQL))
	if err != nil {
		return nil, nil, err
	}
	n, err := ParseNotes(string(notesMD))
	if err != nil {
		return nil, nil, err
	}
	return s, n, nil
}

// rel shortens a package-relative path to the backend/-relative form the
// generator's own header prints, so a failure message can be pasted as-is.
func rel(p string) string {
	return strings.TrimPrefix(strings.TrimPrefix(p, "../../"), "../")
}
