// Command apidocgen writes API documentation for every module in the
// pkg/v3 standard manifest, generated from the module registry itself
// (ticket 17) rather than hand-maintained — see pkg/v3/apidoc's own
// package doc for why that matters. Run directly:
//
//	go run ./cmd/apidocgen -out pkg/v3/API.md
//
// This deliberately writes pkg/v3/API.md, not frontend/BACKEND_API.md —
// even though ADR 0020 names the latter as this mechanism's eventual
// target — because the Flutter app still talks to the OLD engine until
// ticket 17's own Phase B (the actual cutover) lands; overwriting
// frontend/BACKEND_API.md now would replace documentation that is
// currently accurate (for the engine the app actually runs today) with
// documentation for one it doesn't yet. Phase B's cutover is what should
// point frontend/BACKEND_API.md at this generator's output (or delete the
// hand-written file and regenerate straight into that path) — the two
// engines switching over is exactly the moment the ADR-designated path
// stops being premature.
package main

import (
	"flag"
	"fmt"
	"os"

	"nod3zer0/hyfae-v2/backend/pkg/v3/apidoc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

func main() {
	out := flag.String("out", "", "file to write the generated doc to (default: stdout)")
	opsOut := flag.String("ops-out", "", "file to write the operations manifest (module -> operation names, JSON) to; the contract gate's machine-readable artifact (ticket 33)")
	flag.Parse()

	docs := apidoc.Generate(module.Registered())
	md := apidoc.Markdown(docs)

	// The manifest write no longer rides on -out: a manifest-only
	// invocation (-ops-out alone) used to return early at the
	// stdout-branch below before ever writing the file — the bug the
	// block-and-report tickets worked around with a throwaway -out.
	// Each output is now written when (and only when) its flag names
	// a path; no flags prints the markdown to stdout as before.
	if *out == "" {
		fmt.Print(md)
	} else if err := os.WriteFile(*out, []byte(md), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "apidocgen: %v\n", err)
		os.Exit(1)
	}
	if *opsOut != "" {
		if err := os.WriteFile(*opsOut, apidoc.OpsJSON(docs), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "apidocgen: %v\n", err)
			os.Exit(1)
		}
	}
}
