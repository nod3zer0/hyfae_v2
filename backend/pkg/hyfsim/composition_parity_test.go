package hyfsim

import (
	"os"
	"strings"
	"testing"
)

// composition_parity_test.go guards against the backfill "last hop" gap
// recurring: for ~6 weeks (ADR 0015 landed 2026-09-13; fixed by d8a6189e
// on 2026-10-27) cmd/hyfae_ffi's composition root landed fetched notes in
// a bare cache that nothing drained into the engine, while hyfsim's own
// composition root happened to wire delivery correctly — so every hyfsim
// gate stayed green while the real app silently diverged. Full structural
// equivalence between the two roots is not the right bar (hyfsim's
// non-relay-mode personas are deliberately wired differently — see
// world.go's own comment on newPersona), but both roots are supposed to
// construct the *same* shared production type for the one piece that bit
// before: the last-hop sink. This test pins that fact at the source level
// so a future reimplementation (hand-rolling what DispatchSink already
// does, the exact shape of the original bug) fails here instead of
// shipping another weeks-long silent divergence.
func TestCompositionRoots_ShareTheLastHopSinkType(t *testing.T) {
	const marker = "&network.DispatchSink{"

	ffiSrc := mustReadSource(t, "../../cmd/hyfae_ffi/engine.go")
	if !strings.Contains(ffiSrc, marker) {
		t.Fatalf("cmd/hyfae_ffi/engine.go no longer constructs %s directly — "+
			"if the last-hop sink was reimplemented by hand, this is exactly "+
			"the shape of the backfill last-hop bug (ADR 0015 / d8a6189e)", marker)
	}

	simSrc := mustReadSource(t, "relaybackfill.go")
	if !strings.Contains(simSrc, marker) {
		t.Fatalf("pkg/hyfsim/relaybackfill.go no longer constructs %s directly — "+
			"hyfsim's gates would stop proving the app's own sink type", marker)
	}
}

func mustReadSource(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}
