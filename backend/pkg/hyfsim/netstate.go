package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// netstateLine is one persona's coordination snapshot at one turn — the
// per-run export relays-as-trackers ticket 08 promises, and the file ticket
// 07's budget assertions read.
//
// The point of exporting the same struct the app's diagnostics screen reads
// (network.CoordSnapshot, produced by the same recorder) is that a run's
// figure and the code's figure cannot disagree: an assertion over
// netstate.jsonl is a field read, not a parallel accounting of events.jsonl
// that can drift from what the node counted.
type netstateLine struct {
	Turn    int64                 `json:"turn"`
	Persona string                `json:"persona"`
	Pubkey  string                `json:"pubkey"`
	State   network.CoordSnapshot `json:"state"`
}

// appendNetState appends one line per relay-mode persona to
// <runDir>/netstate.jsonl, called from writeSnapshot.
//
// Cadence: with the snapshots, not every turn. The counters are cumulative,
// so a window's spend is a subtraction between two lines and nothing is lost
// by the coarser grid — while a per-turn line for every persona would put
// ~130k copies of this struct (tens of megabytes) in the run dir of a
// five-thousand-turn run for information the deltas already carry.
// `--snapshot-every` is the knob a run that needs finer resolution has.
//
// A run whose personas never stood the catchup legs (the fake wire, or
// --no-backfill) writes no file at all rather than an empty one: absence is
// then distinguishable from "stood and counted nothing", which is the
// distinction the report has to make anyway.
func (d *Driver) appendNetState(turn int64) error {
	var lines []netstateLine
	for _, p := range d.world.Personas() {
		if p.netState == nil {
			continue
		}
		lines = append(lines, netstateLine{
			Turn:    turn,
			Persona: p.Name,
			Pubkey:  p.Pubkey(),
			State:   p.netState.Snapshot(context.Background()),
		})
	}
	if len(lines) == 0 {
		return nil
	}

	path := filepath.Join(d.world.RunDir(), "netstate.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("hyfsim: open netstate export: %w", err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, line := range lines {
		if err := enc.Encode(line); err != nil {
			return fmt.Errorf("hyfsim: append netstate export: %w", err)
		}
	}
	return nil
}
