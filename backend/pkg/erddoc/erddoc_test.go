package erddoc

import (
	"strings"
	"testing"
)

// fixture is a schema in the shape the real files use (one clause per line,
// the opening paren alone at the end of the CREATE line, ");" alone at the
// start of its line) that exercises every construct the parser claims to
// understand, plus the two shapes it claims not to.
const fixture = `
PRAGMA foreign_keys=ON;

-- One author's posts.
CREATE TABLE IF NOT EXISTS nodes (
    pubkey  TEXT PRIMARY KEY,
    name    TEXT NOT NULL DEFAULT '',
    seen_at INTEGER -- last sighting, unix seconds
);

-- A post, and the tags it carries.
-- Tags are joined rather than stored on the row.
CREATE TABLE posts (
    id        TEXT    NOT NULL,
    author    TEXT    NOT NULL REFERENCES nodes(pubkey) ON DELETE CASCADE,
    body      TEXT,
    status    TEXT    NOT NULL DEFAULT 'live'
              CHECK(status IN ('live', 'deleted')),
    -- The ring flag: 1 when the post arrived through discovery.
    discovered INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (id)
);

CREATE TABLE IF NOT EXISTS post_tags (
    post_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (post_id, tag)
);

CREATE TABLE IF NOT EXISTS vectors (
    post_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    vector  TEXT NOT NULL,
    PRIMARY KEY (post_id)
);

CREATE TABLE ledger (
    who   TEXT NOT NULL, -- whose entry this is
    bytes INTEGER NOT NULL
);

CREATE TABLE aliases (
    a     TEXT NOT NULL,
    b     TEXT NOT NULL,
    declared_by TEXT,
    UNIQUE(a, b)
);

CREATE INDEX IF NOT EXISTS idx_posts_author ON posts(author);
`

func parseFixture(t *testing.T) *Schema {
	t.Helper()
	s, err := ParseSchema(fixture)
	if err != nil {
		t.Fatalf("ParseSchema: %v", err)
	}
	return s
}

func TestParseSchemaKeysAndColumns(t *testing.T) {
	s := parseFixture(t)

	if got := len(s.Tables); got != 6 {
		t.Fatalf("parsed %d tables, want 6", got)
	}
	if s.Table("idx_posts_author") != nil || s.Table("posts_index") != nil {
		t.Error("a CREATE INDEX line was read as a table")
	}

	posts := s.Table("posts")
	if posts == nil {
		t.Fatal("posts missing")
	}
	// The block above CREATE TABLE belongs to nodes; posts' own block is the
	// two-line one, and the ring-flag block inside the body is table prose
	// too (it explains the mechanism, not one attribute).
	if got := s.Table("nodes").Comment; !strings.HasPrefix(got, "One author's posts") {
		t.Errorf("nodes comment = %q", got)
	}
	if got := posts.Comment; !strings.Contains(got, "the tags it carries") {
		t.Errorf("posts comment = %q", got)
	}
	if got := strings.Join(posts.Prose, " "); !strings.Contains(got, "ring flag") {
		t.Errorf("posts in-body prose not kept: %q", got)
	}
	if len(posts.Prose) != 1 {
		t.Errorf("posts in-body prose = %d blocks, want 1", len(posts.Prose))
	}

	// A PRIMARY KEY declared as a table constraint must not be listed twice
	// (it once was, which made a one-column key read as composite).
	if got := posts.PrimaryKey; len(got) != 1 || got[0] != "id" {
		t.Errorf("posts primary key = %v, want [id]", got)
	}
	if got := s.Table("post_tags").PrimaryKey; len(got) != 2 {
		t.Errorf("post_tags primary key = %v, want both columns", got)
	}
	if got := s.Table("ledger").PrimaryKey; len(got) != 0 {
		t.Errorf("keyless ledger reported a key: %v", got)
	}

	author := posts.Column("author")
	if author == nil {
		t.Fatal("author column missing")
	}
	if author.References != "nodes" {
		t.Errorf("author references %q, want nodes (the target ends at the paren)", author.References)
	}
	if !author.NotNull || author.Unique {
		t.Errorf("author notnull=%v unique=%v, want true/false", author.NotNull, author.Unique)
	}
	body := posts.Column("body")
	if body == nil || body.NotNull {
		t.Errorf("body should read as nullable, got %+v", body)
	}
	// The wrapped CHECK belongs to status; reading its line as its own column
	// is the bug the classifier's paren split fixed.
	if posts.Column("status") == nil {
		t.Error("status column missing")
	}
	if c := posts.Column("IN"); c != nil {
		t.Errorf("a wrapped CHECK leaked in as column %q", c.Name)
	}
	if got := s.Table("nodes").Column("seen_at"); got == nil || got.Comment == "" {
		t.Errorf("end-of-line comment not attached to seen_at: %+v", got)
	}
	if got := posts.Column("discovered"); got != nil && strings.Contains(got.Comment, "ring flag") {
		t.Errorf("design prose attached to a column instead of the table: %q", got.Comment)
	}

	// A composite UNIQUE must not make either column unique on its own.
	aliases := s.Table("aliases")
	if aliases.Column("a").Unique {
		t.Error("UNIQUE(a, b) marked column a as unique by itself")
	}
	if aliases.UniqueFor([]string{"a"}) {
		t.Error("UNIQUE(a, b) read as identifying one row from a alone")
	}
	if !aliases.UniqueFor([]string{"a", "b"}) {
		t.Error("UNIQUE(a, b) not honoured as a key")
	}
}

func TestMermaidCardinality(t *testing.T) {
	s := parseFixture(t)
	n := placeAll(t, s)
	out, err := Mermaid(s, n, Header{SchemaPath: "f.sql", NotesPath: "f.md", OutPath: "f.mmd"})
	if err != nil {
		t.Fatalf("Mermaid: %v", err)
	}

	// posts.id is vectors' whole key: one vector per post.
	if !strings.Contains(out, "Posts ||--o| Vectors : \"post_id\"") {
		t.Errorf("one-to-one edge missing from:\n%s", edgesOf(out))
	}
	// post_id is only half of post_tags' key: many tags per post. Reading the
	// column's own PK flag instead of the whole key once drew this as 1:1.
	if !strings.Contains(out, "Posts ||--o{ PostTags : \"post_id\"") {
		t.Errorf("one-to-many edge missing from:\n%s", edgesOf(out))
	}
	// A nullable FK may point at nothing; a NOT NULL one must name a parent.
	if !strings.Contains(out, "Nodes ||--o{ Posts : \"author\"") {
		t.Errorf("NOT NULL foreign key lost its mandatory parent side:\n%s", edgesOf(out))
	}
}

func TestMermaidRejectsDisagreement(t *testing.T) {
	for name, mutate := range map[string]func(*Schema, *Notes){
		"table placed by no group": func(_ *Schema, n *Notes) {
			n.Groups[0].Tables = n.Groups[0].Tables[1:]
		},
		"notes name a table the schema lacks": func(_ *Schema, n *Notes) {
			n.Groups[0].Tables = append(n.Groups[0].Tables, "ghosts")
		},
		"table placed twice": func(_ *Schema, n *Notes) {
			n.Groups[1].Tables = append(n.Groups[1].Tables, n.Groups[0].Tables[0])
		},
		"soft reference that is really enforced": func(_ *Schema, n *Notes) {
			n.SoftRefs = append(n.SoftRefs, SoftRef{Table: "posts", Column: "author", Target: "nodes", Label: "author"})
		},
		"soft reference naming no column": func(_ *Schema, n *Notes) {
			n.SoftRefs = append(n.SoftRefs, SoftRef{Table: "posts", Column: "nope", Target: "nodes", Label: "x"})
		},
		"foreign key to a table not in the file": func(s *Schema, _ *Notes) {
			s.Tables[0].Columns = append(s.Tables[0].Columns, Column{Name: "elsewhere", SQLType: "text", References: "elsewhere"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			schema := parseFixture(t)
			notes := placeAll(t, schema)
			mutate(schema, notes)
			if _, err := Mermaid(schema, notes, Header{}); err == nil {
				t.Fatal("expected an error, got a rendered diagram")
			}
		})
	}
}

func TestParseNotesErrors(t *testing.T) {
	for name, src := range map[string]string{
		"unknown directive":           "@group A\n@table nodes\n@pin nodes posts\n",
		"table before any group":      "@table nodes\n",
		"note about an unknown table": "@group A\n@table nodes\n@note ghosts prose\n",
		"softref without a label":     "@group A\n@table nodes\n@table posts\n@softref posts.author nodes\n",
		"softref without a column":    "@group A\n@table nodes\n@softref posts nodes label\n",
		"group without a title":       "@group\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseNotes(src); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestEntityNames(t *testing.T) {
	for table, want := range map[string]string{
		"nodes":     "Nodes",
		"post_tags": "PostTags",
		"wot_self":  "WotSelf",
		"p2p_block": "P2pBlock",
		"note":      "Note",
		// No table in either schema starts with a digit; the prefix keeps the
		// name legal if one ever does.
		"3d_thing":           "t3dThing",
		"wiki_merge_request": "WikiMergeRequest",
	} {
		if got := entity(table); got != want {
			t.Errorf("entity(%q) = %q, want %q", table, got, want)
		}
	}
}

func TestMermaidHeaderCountsAndProvenance(t *testing.T) {
	s := parseFixture(t)
	out, err := Mermaid(s, placeAll(t, s), Header{
		SchemaPath: "pkg/x/schema.sql",
		NotesPath:  "docs/X-notes.md",
		OutPath:    "docs/X.mmd",
	})
	if err != nil {
		t.Fatalf("Mermaid: %v", err)
	}
	if !strings.HasPrefix(out, "erDiagram\n") {
		t.Errorf("output must open with the diagram type, got %q", out[:20])
	}
	for _, want := range []string{
		"6 tables, 3 enforced foreign keys, 0 soft references.",
		"go run ./cmd/erddocgen -schema pkg/x/schema.sql -notes docs/X-notes.md -out docs/X.mmd",
		"GENERATED FILE - DO NOT EDIT BY HAND.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("header missing %q", want)
		}
	}
	if !strings.Contains(out, "(no PRIMARY KEY: a rowid table") {
		t.Error("the keyless table was not marked as one")
	}
}

// placeAll builds the minimal notes file that satisfies Mermaid's checks:
// every table placed, no prose. Two groups rather than one, because a test
// that moves a table between groups needs a second one to move it to.
func placeAll(t *testing.T, s *Schema) *Notes {
	t.Helper()
	lines := []string{"@group first"}
	for i, tbl := range s.Tables {
		if i == 1 {
			lines = append(lines, "@group second")
		}
		lines = append(lines, "@table "+tbl.Name)
	}
	n, err := ParseNotes(strings.Join(lines, "\n") + "\n")
	if err != nil {
		t.Fatalf("ParseNotes: %v", err)
	}
	return n
}

func edgesOf(diagram string) string {
	var out []string
	for _, line := range strings.Split(diagram, "\n") {
		if t := strings.TrimSpace(line); strings.Contains(t, "--") {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}
