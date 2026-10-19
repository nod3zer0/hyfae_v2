package hyfsim_test

import (
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestScenarioConfigs_Boot verifies every checked-in scenario config
// still loads, validates (beats, registries, cross-references) and
// boots its world. LLM calls happen only in Driver.Run, so this is a
// free drift guard: a schema change that breaks overnight.yaml or
// fame.yaml fails `go test`, not a 3 AM overnight run.
func TestScenarioConfigs_Boot(t *testing.T) {
	dir := filepath.Join("..", "..", "cmd", "hyfsim")
	matches, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("glob scenario configs: %v (%d matches)", err, len(matches))
	}
	for _, path := range matches {
		t.Run(filepath.Base(path), func(t *testing.T) {
			cfg, err := hyfsim.LoadConfig(path)
			if err != nil {
				t.Fatalf("load %s: %v", path, err)
			}
			// Boot and tear down; no turns, no LLM traffic.
			world, _, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: t.TempDir()})
			if err != nil {
				t.Fatalf("boot %s: %v", path, err)
			}
			hyfsim.ShutdownRun(world, log)
		})
	}
}
