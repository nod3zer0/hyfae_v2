// Command hyfsim runs the overnight social simulation over the real
// v3 codebase — see pkg/hyfsim's package comment. Usage:
//
//	hyfsim run <config.(yaml|json)> [--rundir DIR] [--max-turns N]
//	hyfsim resume <rundir>
//
// run boots a fresh world from the config; resume continues an
// interrupted run (same identities, continued turn counter, no
// re-fired beats) — the path the overnight overseer's
// fix-rebuild-restart loop depends on.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "run":
		cmdRun(os.Args[2:])
	case "resume":
		cmdResume(os.Args[2:])
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: hyfsim run <config.(yaml|json)> [--rundir DIR] [--max-turns N]\n       hyfsim resume <rundir>")
	os.Exit(2)
}

func cmdRun(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	rundir := fs.String("rundir", "", "run directory (default: runs/<config-basename>-<timestamp>)")
	maxTurns := fs.Int("max-turns", 0, "override the config's turn budget (0 keeps config)")
	// The config path is the first argument; flags follow. (Go's flag
	// package stops parsing at the first positional, so the path
	// comes first by convention — same shape as `go test <pkg> -run
	// <filter>`.)
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		usage()
	}
	cfgPath := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		usage()
	}
	if fs.NArg() > 0 {
		usage()
	}

	cfg, err := hyfsim.LoadConfig(cfgPath)
	if err != nil {
		fatal(err)
	}
	if *maxTurns > 0 {
		cfg.MaxTurns = *maxTurns
	}

	dir := *rundir
	if dir == "" {
		base := filepath.Base(cfgPath)
		base = base[:len(base)-len(filepath.Ext(base))]
		dir = filepath.Join("runs", fmt.Sprintf("%s-%d", base, os.Getpid()))
	}
	if err := hyfsim.EnsureRunDir(dir); err != nil {
		fatal(err)
	}

	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: dir})
	if err != nil {
		fatal(err)
	}
	defer hyfsim.ShutdownRun(world, log)

	turns := driver.Run(signalCtx())
	writeReport(world, cfg, dir)
	fmt.Printf("hyfsim: run finished after %d turns; state in %s\n", turns, dir)
}

func cmdResume(args []string) {
	fs := flag.NewFlagSet("resume", flag.ExitOnError)
	maxTurns := fs.Int("max-turns", 0, "override the run's turn budget (0 keeps config)")
	// Same config-path-first convention as run: the run directory is
	// the first argument, flags follow.
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		usage()
	}
	dir := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		usage()
	}
	if fs.NArg() > 0 {
		usage()
	}

	// The run's own config copy is the source of truth for a resume —
	// the same cast, the same beats, plus the identities the original
	// run generated.
	cfg, err := hyfsim.LoadConfig(filepath.Join(dir, "run.yaml"))
	if err != nil {
		fatal(fmt.Errorf("resume %s: %w", dir, err))
	}
	if *maxTurns > 0 {
		cfg.MaxTurns = *maxTurns
	}

	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: dir})
	if err != nil {
		fatal(err)
	}
	defer hyfsim.ShutdownRun(world, log)

	turns := driver.Run(signalCtx())
	writeReport(world, cfg, dir)
	fmt.Printf("hyfsim: run resumed and finished after %d total turns; state in %s\n", turns, dir)
}

// writeReport generates the morning report while the world is still
// booted (store reads need live handles); a report failure is a
// warning, not a run failure — the event log and snapshots survive.
func writeReport(world *hyfsim.World, cfg *hyfsim.Config, dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := hyfsim.WriteReport(ctx, world, cfg, dir); err != nil {
		fmt.Fprintf(os.Stderr, "hyfsim: warning: report: %v\n", err)
	}
}

// signalCtx ties the run's lifetime to SIGINT/SIGTERM so the overnight
// invocation can be stopped cleanly (checkpoint is already on disk
// from the previous turn's boundary).
func signalCtx() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigs
		cancel()
	}()
	return ctx
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "hyfsim:", err)
	os.Exit(1)
}
