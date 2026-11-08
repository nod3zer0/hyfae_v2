package hyfsim

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

// RunComparison compares identical workloads only. Delta is treatment-control
// at a matched global turn; no statistical or human-behaviour claim is implied.
type RunComparison struct {
	Version    int                        `json:"version"`
	Control    string                     `json:"control"`
	Treatment  string                     `json:"treatment"`
	Claims     []ClaimComparison          `json:"claims"`
	Collateral []CollateralComparison     `json:"collateral"`
	CheckReach map[string]CheckComparison `json:"checkReach"`
}

type ClaimComparison struct {
	ClaimID string                 `json:"claimId"`
	Points  []ReachPointComparison `json:"points"`
}

type ReachPointComparison struct {
	Turn           int64  `json:"turn"`
	ControlSlots   *int64 `json:"controlSlots"`
	TreatmentSlots *int64 `json:"treatmentSlots"`
	Delta          *int64 `json:"delta"`
}

type CollateralComparison struct {
	Persona             string   `json:"persona"`
	ControlBefore       *float64 `json:"controlBefore"`
	ControlAfter        *float64 `json:"controlAfter"`
	TreatmentBefore     *float64 `json:"treatmentBefore"`
	TreatmentAfter      *float64 `json:"treatmentAfter"`
	ControlEffect       *float64 `json:"controlEffect"`
	TreatmentEffect     *float64 `json:"treatmentEffect"`
	DifferenceInEffects *float64 `json:"differenceInEffects"`
}

type CheckComparison struct {
	ControlShare     *float64 `json:"controlShare"`
	TreatmentShare   *float64 `json:"treatmentShare"`
	ControlViewers   int      `json:"controlViewers"`
	TreatmentViewers int      `json:"treatmentViewers"`
	ControlChecked   int      `json:"controlChecked"`
	TreatmentChecked int      `json:"treatmentChecked"`
}

func readMetrics(runDir string) (*Metrics, error) {
	data, err := os.ReadFile(filepath.Join(runDir, "metrics.json"))
	if err != nil {
		return nil, fmt.Errorf("hyfsim: read %s metrics: %w", runDir, err)
	}
	var m Metrics
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("hyfsim: parse %s metrics: %w", runDir, err)
	}
	return &m, nil
}

func validateComparableWorkloads(controlDir, treatmentDir string) error {
	control, err := LoadReplayTrace(controlDir)
	if err != nil {
		return fmt.Errorf("hyfsim: control trace: %w", err)
	}
	treatment, err := LoadReplayTrace(treatmentDir)
	if err != nil {
		return fmt.Errorf("hyfsim: treatment trace: %w", err)
	}
	controlTurns, controlBeats := canonicalReplayWorkload(control)
	treatmentTurns, treatmentBeats := canonicalReplayWorkload(treatment)
	if !reflect.DeepEqual(controlTurns, treatmentTurns) || !reflect.DeepEqual(controlBeats, treatmentBeats) {
		return fmt.Errorf("hyfsim: workloads differ; refusing to call runs counterfactual controls")
	}
	return nil
}

func deltaPtr(a, b *float64) *float64 {
	if a == nil || b == nil {
		return nil
	}
	v := *b - *a
	return &v
}

// WriteRunComparison writes paired, auditable metrics for two identical replay
// workloads. It deliberately does not accept independently generated LLM runs.
func WriteRunComparison(controlDir, treatmentDir, outDir string) error {
	if err := validateComparableWorkloads(controlDir, treatmentDir); err != nil {
		return err
	}
	control, err := readMetrics(controlDir)
	if err != nil {
		return err
	}
	treatment, err := readMetrics(treatmentDir)
	if err != nil {
		return err
	}
	comparison := RunComparison{Version: 1, Control: controlDir, Treatment: treatmentDir, CheckReach: map[string]CheckComparison{}}
	claimIDs := map[string]bool{}
	for id := range control.ReachDecay {
		claimIDs[id] = true
	}
	for id := range treatment.ReachDecay {
		claimIDs[id] = true
	}
	for _, id := range sortedKeys(claimIDs) {
		cc := ClaimComparison{ClaimID: id, Points: []ReachPointComparison{}}
		controlCurve, treatmentCurve := control.ReachDecay[id], treatment.ReachDecay[id]
		controlByTurn := reachByTurn(controlCurve)
		treatmentByTurn := reachByTurn(treatmentCurve)
		turns := map[int64]bool{}
		for turn := range controlByTurn {
			turns[turn] = true
		}
		for turn := range treatmentByTurn {
			turns[turn] = true
		}
		var ordered []int64
		for turn := range turns {
			ordered = append(ordered, turn)
		}
		sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
		for _, turn := range ordered {
			c, cok := controlByTurn[turn]
			t, tok := treatmentByTurn[turn]
			point := ReachPointComparison{Turn: turn}
			if cok {
				v := c
				point.ControlSlots = &v
			}
			if tok {
				v := t
				point.TreatmentSlots = &v
			}
			if cok && tok {
				v := t - c
				point.Delta = &v
			}
			cc.Points = append(cc.Points, point)
		}
		comparison.Claims = append(comparison.Claims, cc)
		if c, ok := control.FactChecks.CheckReach[id]; ok {
			entry := comparison.CheckReach[id]
			entry.ControlShare = c.CheckShare
			entry.ControlViewers = c.UniqueClaimViewers
			entry.ControlChecked = c.UniqueCheckViewers
			comparison.CheckReach[id] = entry
		}
		if t, ok := treatment.FactChecks.CheckReach[id]; ok {
			entry := comparison.CheckReach[id]
			entry.TreatmentShare = t.CheckShare
			entry.TreatmentViewers = t.UniqueClaimViewers
			entry.TreatmentChecked = t.UniqueCheckViewers
			comparison.CheckReach[id] = entry
		}
	}
	personas := map[string]bool{}
	for name := range control.CollateralDamage {
		personas[name] = true
	}
	for name := range treatment.CollateralDamage {
		personas[name] = true
	}
	for _, name := range sortedKeys(personas) {
		c, t := control.CollateralDamage[name], treatment.CollateralDamage[name]
		row := CollateralComparison{Persona: name, ControlBefore: c.BeforePerSnapshot,
			ControlAfter: c.AfterPerSnapshot, TreatmentBefore: t.BeforePerSnapshot, TreatmentAfter: t.AfterPerSnapshot}
		row.ControlEffect = deltaPtr(c.BeforePerSnapshot, c.AfterPerSnapshot)
		row.TreatmentEffect = deltaPtr(t.BeforePerSnapshot, t.AfterPerSnapshot)
		row.DifferenceInEffects = deltaPtr(row.ControlEffect, row.TreatmentEffect)
		comparison.Collateral = append(comparison.Collateral, row)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(comparison, "", "  ")
	if err != nil {
		return err
	}
	if err := writeSynced(filepath.Join(outDir, "comparison.json"), data); err != nil {
		return err
	}
	return writeSynced(filepath.Join(outDir, "comparison.md"), []byte(renderRunComparison(comparison)))
}

func reachByTurn(curve ReachCurve) map[int64]int64 {
	out := map[int64]int64{}
	for i, turn := range curve.SnapshotTurns {
		if i < len(curve.Appearances) {
			out[turn] = curve.Appearances[i]
		}
	}
	return out
}

func renderRunComparison(c RunComparison) string {
	var sb strings.Builder
	sb.WriteString("# Controlled replay comparison\n\n")
	fmt.Fprintf(&sb, "Control: `%s`\n\nTreatment: `%s`\n\n", c.Control, c.Treatment)
	sb.WriteString("Only identical recorded workloads are compared. Null means unmeasured, not zero.\n\n")
	for _, claim := range c.Claims {
		fmt.Fprintf(&sb, "## %s\n\n| Turn | Control slots | Treatment slots | Delta |\n|---:|---:|---:|---:|\n", claim.ClaimID)
		for _, p := range claim.Points {
			fmt.Fprintf(&sb, "| %d | %s | %s | %s |\n", p.Turn, pointerCount(p.ControlSlots), pointerCount(p.TreatmentSlots), pointerCount(p.Delta))
		}
		sb.WriteString("\n")
	}
	if len(c.Collateral) > 0 {
		sb.WriteString("## Collateral\n\n| Persona | Control after-before | Treatment after-before | Difference |\n|---|---:|---:|---:|\n")
		for _, row := range c.Collateral {
			fmt.Fprintf(&sb, "| %s | %s | %s | %s |\n", row.Persona, pointerFloat(row.ControlEffect), pointerFloat(row.TreatmentEffect), pointerFloat(row.DifferenceInEffects))
		}
	}
	return sb.String()
}

func pointerCount(v *int64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%d", *v)
}
func pointerFloat(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.4f", *v)
}
