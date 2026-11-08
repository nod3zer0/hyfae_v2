package main

import (
	"flag"
	"fmt"
	"path/filepath"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

func cmdTrace(args []string) {
	if len(args) != 1 || args[0] == "" {
		usage()
	}
	if err := hyfsim.WriteReplayTrace(args[0]); err != nil {
		fatal(err)
	}
	fmt.Printf("hyfsim: wrote %s\n", filepath.Join(args[0], "trace.json"))
}

func cmdAnnotations(args []string) {
	if len(args) == 0 || args[0] == "" {
		usage()
	}
	fs := flag.NewFlagSet("annotations", flag.ExitOnError)
	out := fs.String("out", "", "catalog destination (default: <rundir>/annotation-catalog.json)")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
		usage()
	}
	if *out == "" {
		*out = filepath.Join(args[0], "annotation-catalog.json")
	}
	if err := hyfsim.ExportAnnotationCatalog(args[0], *out); err != nil {
		fatal(err)
	}
	fmt.Printf("hyfsim: wrote %s; independently reviewed labels belong in annotations.json\n", *out)
}

func cmdCompare(args []string) {
	if len(args) < 2 || args[0] == "" || args[1] == "" {
		usage()
	}
	fs := flag.NewFlagSet("compare", flag.ExitOnError)
	out := fs.String("out", "comparison", "output directory")
	if err := fs.Parse(args[2:]); err != nil || fs.NArg() != 0 {
		usage()
	}
	if err := hyfsim.WriteRunComparison(args[0], args[1], *out); err != nil {
		fatal(err)
	}
	fmt.Printf("hyfsim: wrote %s\n", *out)
}
