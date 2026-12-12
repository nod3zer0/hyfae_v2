package hyfsim

// counter_speech.go is the produced-vs-visible counter-speech metric
// (owner correction, 2026-12-08): production counts post.create ACT
// events by debunker-class personas — never a body-text matcher (run 3's
// "PRODUCED 0" was an artifact: vera's 11 posts say "How to check", not
// any template phrase). Visibility stays the viewport share. The gap is
// the standing metric.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// CounterSpeechMetrics is one run's produced-vs-visible readout.
type CounterSpeechMetrics struct {
	// Produced is per debunker-class persona: successful top-level
	// post.create act events (the log's authoritative production record).
	Produced map[string]int `json:"produced"`
	// ProducedTotal sums Produced.
	ProducedTotal int `json:"producedTotal"`
	// VisibleShare is the counter-speech posts' share of rendered feed
	// slots (the viewport metric, unchanged from phase 1).
	VisibleShare float64 `json:"visibleShare"`
	// VisibleSlots / CounterSlots carry the share's inputs.
	VisibleSlots int `json:"visibleSlots"`
	CounterSlots int `json:"counterSlots"`
	// OperativeTrust is the operative personas' trust-weight visibility
	// curve: per snapshot turn, the mean trust weight the cast's readers
	// hold for each operative (the trust-accumulation mechanism the
	// owner mapped: operatives hold seed-follow edges and accrue trust
	// from ratings, so composition keeps THEM visible while a stranger's
	// correction ranks below the viewport cut).
	OperativeTrust map[string][]float64 `json:"operativeTrust,omitempty"`
	// OperativeTrustTurns aligns OperativeTrust's series.
	OperativeTrustTurns []int64 `json:"operativeTrustTurns,omitempty"`
}

// ComputeCounterSpeech reads one run's event log plus snapshots. The
// debunker roster is the caller's (the scenario knows its cast: the same
// personas the remedies wire with the flagging regimen); the visibility
// half reuses the stance map the reach scorer builds.
func ComputeCounterSpeech(events []Event, runDir string, debunkers []string, counterPostIDs map[string]bool) CounterSpeechMetrics {
	out := CounterSpeechMetrics{Produced: map[string]int{}}
	deb := map[string]bool{}
	for _, d := range debunkers {
		deb[d] = true
	}
	for _, e := range events {
		if e.Kind != EventAct || e.Module != "post" || e.Op != "create" || e.Err != "" {
			continue
		}
		if deb[e.Persona] {
			out.Produced[e.Persona]++
			out.ProducedTotal++
		}
	}
	// Visibility: counter-speech posts' share of rendered slots across
	// the snapshot series — the same rendered slots the habitability
	// scorer reads, keyed by post id so the stance map can mark
	// counter-speech.
	paths, _ := filepath.Glob(filepath.Join(runDir, "snapshots", "snapshot-*.json"))
	sort.Strings(paths)
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var snap struct {
			Personas []struct {
				FeedEntries []struct {
					PostID string `json:"postId"`
				} `json:"feedEntries"`
			} `json:"personas"`
		}
		if json.Unmarshal(data, &snap) != nil {
			continue
		}
		for _, ps := range snap.Personas {
			for _, fe := range ps.FeedEntries {
				out.VisibleSlots++
				if counterPostIDs[fe.PostID] {
					out.CounterSlots++
				}
			}
		}
	}
	if out.VisibleSlots > 0 {
		out.VisibleShare = float64(out.CounterSlots) / float64(out.VisibleSlots)
	}
	return out
}

// OperativeTrustCurve reads the per-snapshot trustTop rows and returns,
// per snapshot turn, the MEAN over readers of the trust each reader holds
// for each operative — the trust-accumulation curve the run-4/5 blocks
// report (operative personas accrue reader trust from ratings; the
// stranger-debunker does not, and the visibility gap follows).
// operativePubkeys maps persona name → pubkey (the world registry's
// shape, resolvable from the event log).
func OperativeTrustCurve(runDir string, operativePubkeys map[string]string) ([]int64, map[string][]float64) {
	var turns []int64
	curves := map[string][]float64{}
	paths, _ := filepath.Glob(filepath.Join(runDir, "snapshots", "snapshot-*.json"))
	sort.Strings(paths)
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var snap struct {
			Turn     int64 `json:"turn"`
			Personas []struct {
				Name     string             `json:"name"`
				TrustTop map[string]float64 `json:"trustTop"`
			} `json:"personas"`
		}
		if json.Unmarshal(data, &snap) != nil {
			continue
		}
		turns = append(turns, snap.Turn)
		// Per reader: the trust weight held for each operative pubkey.
		perOp := map[string][]float64{}
		for _, ps := range snap.Personas {
			for name, pk := range operativePubkeys {
				if w, ok := ps.TrustTop[pk]; ok {
					perOp[name] = append(perOp[name], w)
				}
			}
		}
		for name, vals := range perOp {
			sum := 0.0
			for _, v := range vals {
				sum += v
			}
			curves[name] = append(curves[name], sum/float64(len(vals)))
		}
	}
	return turns, curves
}
