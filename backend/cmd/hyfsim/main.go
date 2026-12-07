// Command hyfsim runs the overnight social simulation over the real
// v3 codebase — see pkg/hyfsim's package comment. Usage:
//
//	hyfsim run <config.(yaml|json)> [--rundir DIR] [--max-turns N] [--mcp]
//	hyfsim resume <rundir> [--max-turns N]
//	hyfsim serve <rundir>
//
// run boots a fresh world from the config; resume continues an
// interrupted run (same identities, continued turn counter, no
// re-fired beats) — the path the overnight overseer's
// fix-rebuild-restart loop depends on. serve is resume plus the MCP
// overseer over stdio, with the run paused at attach so the overseer
// can inspect before continuing.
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

	"github.com/modelcontextprotocol/go-sdk/mcp"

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
	case "serve":
		cmdServe(os.Args[2:])
	case "trace":
		cmdTrace(os.Args[2:])
	case "annotations":
		cmdAnnotations(os.Args[2:])
	case "gennet":
		cmdGennet(os.Args[2:])
	case "architectures":
		cmdArchitectures(os.Args[2:])
	case "compare":
		cmdCompare(os.Args[2:])
	case "habitability":
		habitabilityCmd(os.Args[2:])
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: hyfsim run <config.(yaml|json)> [--rundir DIR] [--max-turns N] [--mcp]\n       hyfsim resume <rundir> [--max-turns N]\n       hyfsim serve <rundir>\n       hyfsim trace <rundir>\n       hyfsim annotations <rundir> [--out FILE]\n       hyfsim compare <control-rundir> <treatment-rundir> [--out DIR]\n       hyfsim habitability <rundir>... [--out FILE] [--pileon N] [--retreat-window T]\n       hyfsim architectures <rundir>\n       hyfsim gennet [--red N] [--blue N] [--bridges N] [--m M] [--homophily F] [--seed S] [--out FILE]")
	os.Exit(2)
}

func cmdRun(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	rundir := fs.String("rundir", "", "run directory (default: runs/<config-basename>-<timestamp>)")
	maxTurns := fs.Int("max-turns", 0, "override the config's turn budget (0 keeps config)")
	mcpMode := fs.Bool("mcp", false, "expose the run to the MCP overseer over stdio (stdout carries JSON-RPC; human output moves to stderr)")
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

	if *mcpMode {
		turns := runWithOverseer(world, driver, log, dir, false)
		fmt.Fprintf(os.Stderr, "hyfsim: run finished after %d turns; state in %s\n", turns, dir)
		return
	}
	turns := driver.Run(signalCtx())
	writeReport(world, driver.Config(), dir)
	fmt.Printf("hyfsim: run finished after %d turns; state in %s\n", turns, dir)
}

// cmdServe attaches to an existing run directory: resume semantics
// plus the MCP server over stdio, with the run PAUSED before its first
// turn so the overseer can look around (status, narrative, feeds)
// before letting it continue.
func cmdServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	maxTurns := fs.Int("max-turns", 0, "override the run's turn budget (0 keeps config)")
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
		fatal(fmt.Errorf("serve %s: %w", dir, err))
	}
	if *maxTurns > 0 {
		cfg.MaxTurns = *maxTurns
	}

	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: dir})
	if err != nil {
		fatal(err)
	}
	defer hyfsim.ShutdownRun(world, log)

	turns := runWithOverseer(world, driver, log, dir, true)
	fmt.Fprintf(os.Stderr, "hyfsim: run finished after %d total turns; state in %s\n", turns, dir)
}

// runWithOverseer drives the run with the MCP server live on stdio.
// stdout carries the JSON-RPC stream — nothing else may print there —
// so every human-facing message goes to stderr. When autoPause is set
// the run starts paused (serve's inspect-first contract); the overseer
// resumes it with resume_run. The server dies with the run's context.
func runWithOverseer(world *hyfsim.World, driver *hyfsim.Driver, log *hyfsim.EventLog, dir string, autoPause bool) int64 {
	ctx, cancel := context.WithCancel(signalCtx())
	defer cancel()
	if autoPause {
		driver.Pause()
	}
	srv := hyfsim.NewOverseerServer(hyfsim.OverseerDeps{
		World: world, Driver: driver, Config: driver.Config(), RunDir: dir,
	})
	go func() {
		if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "hyfsim: mcp server: %v\n", err)
		}
	}()
	turns := driver.Run(ctx)
	cancel()
	writeReport(world, driver.Config(), dir)
	return turns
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
	writeReport(world, driver.Config(), dir)
	fmt.Printf("hyfsim: run resumed and finished after %d total turns; state in %s\n", turns, dir)
}

// writeReport generates the morning report while the world is still
// booted (store reads need live handles); a report failure is a
// warning, not a run failure — the event log and snapshots survive.
// The budget is generous on purpose: an overnight run's ground set
// (fame6: 4.2K posts x 50 personas) needs minutes even batched, and
// the fame5/fame6 one-minute budget starved the label sweep into
// reporting "nothing applied" as an unmeasured zero.
func writeReport(world *hyfsim.World, cfg *hyfsim.Config, dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	reportErr := hyfsim.WriteReport(ctx, world, cfg, dir)
	if reportErr != nil {
		fmt.Fprintf(os.Stderr, "hyfsim: warning: report: %v\n", reportErr)
	}
	// Relay traces use the report's measured hub topology to translate
	// ephemeral loopback ports into stable hub indices on replay.
	if err := hyfsim.WriteReplayTrace(dir); err != nil {
		fmt.Fprintf(os.Stderr, "hyfsim: warning: replay trace: %v\n", err)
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
