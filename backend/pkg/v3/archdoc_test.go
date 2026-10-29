//go:build !nop2p

// The freshness contract for docs/v3-class-diagrams.md.
//
// That document cannot be GENERATED the way docs/ERD.mmd and pkg/v3/API.md
// are: a class diagram is a selection, and which seams are worth drawing is a
// judgement no generator has. What can be checked is the half that pretends to
// be fact — every symbol the boxes name, and every cell of the module census —
// so that is what these two tests pin. A type renamed in code now fails here
// instead of surviving as a confident-looking box, and so does a module that
// gains a Worker or drops a Validator.
//
// The !nop2p tag is apidoc_freshness_test.go's reason, unchanged: the census
// describes the DEFAULT build's registry, and under nop2p the swarm module is
// the announcing stub (swarm_stub.go), a different type carrying different
// capabilities. Comparing the doc against that registry would fail the doc for
// describing the build the doc is written about.
package v3_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

// docName is the checked document as a reader cites it, relative to backend/
// (the directory the Makefile and every failure message here speak from).
// fromHere is what turns such a path into one this package can open, since the
// test runs in pkg/v3.
const (
	docName  = "docs/v3-class-diagrams.md"
	fromHere = "../../"
	classDoc = fromHere + docName
)

// anchor is one `%% @src <path> <Symbol>...` line: a claim that the named
// declarations exist in the named file.
type anchor struct {
	line    int
	path    string
	symbols []string
}

// anchorLine matches an anchor in either comment form the doc uses: a mermaid
// `%%` comment inside a diagram (invisible when rendered, which is the whole
// trick) or an HTML comment in prose.
var anchorLine = regexp.MustCompile(`^\s*(?:%%|<!--)\s*@src\s+(\S+)\s+(.+?)\s*(?:-->)?\s*$`)

// fenceOpen and diagramType together check that a block announced as mermaid
// actually opens with a mermaid diagram type. A fence left at ```mermaid by an
// edit that turned its body into prose is unrenderable, and nothing but this
// says so — there is no browser on this machine to fail on it (see the
// Makefile's docs target).
var (
	fenceOpen   = regexp.MustCompile("^```(\\S*)\\s*$")
	diagramType = regexp.MustCompile(`^(erDiagram|classDiagram|sequenceDiagram|flowchart\s+\S+|graph\s+\S+|stateDiagram)`)

	// minAnchors keeps an edit that deletes the anchors from passing this
	// test by having nothing left to check.
	minAnchors = 15
)

func TestArchitectureDoc_AnchorsResolve(t *testing.T) {
	lines := strings.Split(readDoc(t), "\n")

	var (
		anchors []anchor
		inFence bool
		lang    string
		opened  int
	)
	for i, line := range lines {
		if m := anchorLine.FindStringSubmatch(line); m != nil {
			anchors = append(anchors, anchor{line: i + 1, path: m[1], symbols: strings.Fields(m[2])})
		}

		m := fenceOpen.FindStringSubmatch(strings.TrimRight(line, " \t"))
		if m == nil {
			// Only the first non-blank line of a mermaid block carries the
			// diagram type; everything after it is the body, unchecked here
			// because a classDiagram body has far more legal shapes than this
			// regex could name without becoming the parser mermaid already is.
			continue
		}
		switch {
		case !inFence && m[1] == "":
			t.Errorf("line %d: unlabelled code fence - write ```mermaid or ```go, so a reader knows whether the block is a diagram", i+1)
			inFence, lang = true, ""
		case !inFence:
			inFence, lang, opened = true, m[1], i+1
			if lang == "mermaid" {
				body := ""
				for j := i + 1; j < len(lines); j++ {
					if strings.TrimSpace(lines[j]) != "" {
						body = strings.TrimSpace(lines[j])
						break
					}
				}
				if !diagramType.MatchString(body) {
					t.Errorf("line %d: a ```mermaid block opens with %q, not a diagram type", i+1, body)
				}
			}
		default:
			inFence = false
		}
	}
	if inFence {
		t.Errorf("the file ends inside the code fence opened at line %d", opened)
	}
	if len(anchors) < minAnchors {
		t.Fatalf("found %d @src anchors, want at least %d - if the doc was rewritten, its anchors were lost", len(anchors), minAnchors)
	}

	// Each file is read once even though several anchors name it.
	contents := map[string]string{}
	for _, a := range anchors {
		body, ok := contents[a.path]
		if !ok {
			// Anchor paths are backend/-relative, the form every other
			// freshness message in this tree prints; this test runs in pkg/v3.
			raw, err := os.ReadFile(fromHere + a.path)
			if err != nil {
				t.Errorf("line %d: %v", a.line, err)
				continue
			}
			body = string(raw)
			contents[a.path] = body
		}
		for _, sym := range a.symbols {
			if !declares(body, sym) {
				t.Errorf("line %d: %s does not mention %q as its own word - fix the doc, or the code if the doc just caught a rename that missed it (a qualified use like pkg.Name counts as the OTHER file's claim: anchor the file that declares it)",
					a.line, a.path, sym)
			}
		}
	}
}

// declares reports whether the file mentions the identifier as a word of its
// own. Deliberately a mention rather than a declaration: Go's declaration
// syntax has too many shapes (func, type, const, a method's receiver, a Dart
// class, a js.Global().Set("hy_init") string) for one regex to call one of them
// THE declaration, and a renamed symbol disappears from all of them anyway.
// `.foo` and `foo.` are excluded so a field access does not vouch for the type
// that owns it.
func declares(body, sym string) bool {
	re, err := regexp.Compile(`(^|[^\w.])` + regexp.QuoteMeta(sym) + `($|[^\w])`)
	if err != nil {
		return false
	}
	return re.MatchString(body)
}

// censusRow is one module's row in the doc's capability table.
type censusRow struct {
	id   string
	caps map[string]bool
	line int
}

// capabilityHeadings are the columns the census may have, each checked against
// interface satisfaction below. Matching by heading rather than position means
// reordering the table stays honest — and a column that names nothing here
// fails loudly instead of quietly going unchecked.
var capabilityHeadings = []string{"Provision", "Validate", "Operations", "Subscriptions", "Worker", "Cleanup"}

func TestArchitectureDoc_ModuleCensus(t *testing.T) {
	rows := readCensus(t)
	registry := module.Registered()

	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.id] = true
		info, ok := registry[r.id]
		if !ok {
			t.Errorf("line %d: module %q is in the doc but not in the registry (renamed, or registered only by the composition root?)", r.line, r.id)
			continue
		}
		mod := info.New()
		if mod == nil {
			t.Errorf("%s: ModuleInfo.New returned nil, so no capability can be checked", r.id)
			continue
		}
		for heading, want := range r.caps {
			if got := satisfies(mod, heading); got != want {
				t.Errorf("line %d: the doc's %s column for %s says %v, but %T %s it",
					r.line, heading, r.id, want, mod, verb(got))
			}
		}
	}
	for id := range registry {
		if !seen[id] {
			t.Errorf("module %q is registered but missing from the doc's census table", id)
		}
	}
}

// satisfies is the check the table's cells claim, done the only way that means
// anything: interface satisfaction on a freshly constructed instance, exactly
// how the engine detects a capability.
func satisfies(mod module.Module, heading string) bool {
	switch heading {
	case "Provision":
		_, ok := mod.(module.Provisioner)
		return ok
	case "Validate":
		_, ok := mod.(module.Validator)
		return ok
	case "Operations":
		_, ok := mod.(module.Handler)
		return ok
	case "Subscriptions":
		_, ok := mod.(module.Subscriber)
		return ok
	case "Worker":
		_, ok := mod.(module.Worker)
		return ok
	case "Cleanup":
		_, ok := mod.(module.CleanerUpper)
		return ok
	}
	return false
}

func readDoc(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(classDoc)
	if err != nil {
		t.Fatalf("read %s: %v (this test exists because that file makes checkable claims)", docName, err)
	}
	return string(raw)
}

// readCensus parses the marked markdown table. Two rules keep the parser small:
// a row starts with "|", and the table ends at the first line after it that
// does not.
func readCensus(t *testing.T) []censusRow {
	t.Helper()
	const marker = "<!-- @module-census -->"
	src := readDoc(t)
	i := strings.Index(src, marker)
	if i < 0 {
		t.Fatalf("%s is missing its %s marker, which would leave the census unchecked", docName, marker)
	}
	offset := i + len(marker)

	var (
		rows       []censusRow
		header     []string
		headerLine int
	)
	for _, line := range strings.Split(src[offset:], "\n") {
		lineNo := strings.Count(src[:offset], "\n") + 1
		offset += len(line) + 1
		text := strings.TrimSpace(line)

		if !strings.HasPrefix(text, "|") {
			if headerLine != 0 || len(rows) > 0 {
				break
			}
			continue
		}
		cols := splitRow(text)
		if headerLine == 0 {
			headerLine = lineNo
			header = cols
			continue
		}
		if isSeparator(cols) {
			continue
		}
		if len(cols) != len(header) {
			t.Fatalf("line %d: %d columns, but the header at line %d has %d", lineNo, len(cols), headerLine, len(header))
		}
		row := censusRow{id: cols[0], caps: map[string]bool{}, line: lineNo}
		for j, heading := range header[1:] {
			switch c := strings.TrimSpace(cols[j+1]); c {
			case "yes":
				row.caps[heading] = true
			case "-", "":
				row.caps[heading] = false
			default:
				t.Fatalf("line %d: column %q says %q, which is neither yes nor -", lineNo, heading, c)
			}
		}
		rows = append(rows, row)
	}
	if headerLine == 0 {
		t.Fatalf("no table follows the %s marker", marker)
	}
	if len(rows) == 0 {
		t.Fatalf("the table at line %d has a header but no rows", headerLine)
	}

	// Every column must name a capability this test knows, and every
	// capability must have a column: a table that grew an unchecked column, or
	// dropped one, reads as verified while it is not.
	present := map[string]bool{}
	for _, h := range header[1:] {
		present[h] = true
		known := false
		for _, k := range capabilityHeadings {
			if k == h {
				known = true
			}
		}
		if !known {
			t.Fatalf("column %q (header line %d) names no capability this test checks", h, headerLine)
		}
	}
	for _, k := range capabilityHeadings {
		if !present[k] {
			t.Fatalf("the census table has no %q column, so that capability goes unchecked", k)
		}
	}
	return rows
}

func splitRow(text string) []string {
	parts := strings.Split(strings.Trim(text, "|"), "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// isSeparator recognises the markdown `|---|---|` rule under a header.
func isSeparator(cols []string) bool {
	rule := regexp.MustCompile(`^:?-{2,}:?$`)
	for _, c := range cols {
		if c == "" {
			continue
		}
		if !rule.MatchString(c) {
			return false
		}
	}
	return true
}

func verb(b bool) string {
	if b {
		return "implements"
	}
	return "does not implement"
}
