// Command erddocgen writes a mermaid entity-relationship diagram for one
// SQLite schema file, derived from the DDL itself rather than hand-kept
// alongside it. Run directly, from backend/:
//
//	go run ./cmd/erddocgen -schema pkg/v3/repository/sql/schema.sql \
//	    -notes docs/ERD-notes.md -out docs/ERD.mmd
//
// One invocation because the app ships one database: the v3 engine's
// hyfae_v3.db. The legacy swarm store's hyfae.db had its own diagram until
// v2-retirement ticket 04 deleted that schema.
//
// The committed outputs are guarded by TestERD_IsUpToDate
// (pkg/erddoc/freshness_test.go), the same arrangement pkg/v3/API.md has
// against the module registry.
package main

import (
	"flag"
	"fmt"
	"os"

	"nod3zer0/hyfae-v2/backend/pkg/erddoc"
)

func main() {
	schema := flag.String("schema", "", "SQLite schema file to read the tables from (required)")
	notes := flag.String("notes", "", "markdown notes file: groups, table prose, soft references (required)")
	out := flag.String("out", "", "file to write the diagram to (default: stdout)")
	flag.Parse()

	if *schema == "" || *notes == "" {
		fmt.Fprintln(os.Stderr, "erddocgen: -schema and -notes are both required")
		os.Exit(2)
	}

	md, err := erddoc.Generate(*schema, *notes, erddoc.Header{
		SchemaPath: *schema,
		NotesPath:  *notes,
		OutPath:    *out,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "erddocgen: %v\n", err)
		os.Exit(1)
	}

	if *out == "" {
		fmt.Print(md)
		return
	}
	if err := os.WriteFile(*out, []byte(md), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "erddocgen: %v\n", err)
		os.Exit(1)
	}
}
