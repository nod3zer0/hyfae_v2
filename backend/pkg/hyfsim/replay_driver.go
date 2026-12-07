package hyfsim

import (
	"context"
	"fmt"
	"time"
)

// SetReplay installs a fully recorded workload. Preparation calls this before
// Run. Replay is sequential even when the source run used concurrent LLM turns.
func (d *Driver) SetReplay(trace *ReplayTrace) {
	d.replay = trace
	d.replayTurns = make(map[int64]ReplayTurn, len(trace.Turns))
	var last int64
	for _, turn := range trace.Turns {
		d.replayTurns[turn.Turn] = turn
		if turn.Turn > last {
			last = turn.Turn
		}
	}
	if d.cfg.MaxTurns <= 0 {
		d.cfg.MaxTurns = int(last)
	}
}

func (d *Driver) virtualTime() bool {
	return d.replay != nil || d.cfg.Clock == ClockVirtual
}

// now supplies observation/event time. A virtual clock advances at the pacing
// interval per global turn, making scenario and snapshot comparisons independent
// of provider latency. Signed engine event timestamps and relay background
// services remain application concerns and are not virtualized here.
func (d *Driver) now() time.Time {
	if !d.virtualTime() {
		return time.Now()
	}
	interval, _ := d.pacing()
	return d.started.Add(time.Duration(d.turns.load()) * interval)
}

func (d *Driver) replayAction(turn int64, p *Persona) (ScriptedAction, error) {
	recorded, ok := d.replayTurns[turn]
	if !ok {
		return ScriptedAction{}, fmt.Errorf("hyfsim: replay has no action for turn %d", turn)
	}
	if recorded.Persona != p.Name {
		return ScriptedAction{}, fmt.Errorf("hyfsim: replay turn %d belongs to %s, not %s", turn, recorded.Persona, p.Name)
	}
	return recorded.Action, nil
}

func (d *Driver) runReplay(ctx context.Context) int64 {
	_, snapshotEvery := d.pacing()
	lastSnapshot := int64(-1)
	for _, recorded := range d.replay.Turns {
		if ctx.Err() != nil || (d.cfg.MaxTurns > 0 && recorded.Turn > int64(d.cfg.MaxTurns)) {
			break
		}
		if recorded.Turn <= d.turns.load() {
			continue // resume has already spent this turn
		}
		d.fireReplayBeats(ctx, recorded.Turn)
		p := d.world.Persona(recorded.Persona)
		if p == nil {
			_ = d.log.Append(Event{Kind: EventError, Turn: recorded.Turn,
				Detail: mustJSON("replay persona missing: " + recorded.Persona)})
			break
		}
		if d.runTurn(ctx, p) {
			break
		}
		current := d.turns.load()
		if current > lastSnapshot && (current%int64(snapshotEvery) == 0 || current == int64(d.cfg.MaxTurns)) {
			if err := d.writeSnapshot(ctx); err != nil {
				_ = d.log.Append(Event{Kind: EventError, Turn: current, Detail: mustJSON(err.Error())})
			}
			lastSnapshot = current
		}
	}
	// A source run can end with beats after its final persona turn.
	d.fireReplayBeats(ctx, d.turns.load())
	return d.turns.load()
}

// fireReplayBeats selects source beats by their recorded global boundary,
// while retaining the single production beat dispatcher and its log format.
func (d *Driver) fireReplayBeats(ctx context.Context, turn int64) {
	selected := map[string]bool{}
	for _, rb := range d.replay.Beats {
		if rb.Turn <= turn {
			selected[rb.Beat.ID] = true
		}
	}
	d.fireEligibleBeats(ctx, 0, selected)
}

// runVirtual executes fresh model/script decisions sequentially against a turn
// clock. Unlike replay it still asks a Brain for each decision, but API latency
// cannot move scenario beats or reorder persona execution.
func (d *Driver) runVirtual(ctx context.Context) int64 {
	_, snapshotEvery := d.pacing()
	lastSnapshot := int64(-1)
	for {
		if ctx.Err() != nil || (d.cfg.MaxTurns > 0 && d.turns.load() >= int64(d.cfg.MaxTurns)) {
			return d.turns.load()
		}
		interval, _ := d.pacing()
		d.fireVirtualBeats(ctx, interval, d.turns.load())
		targets := d.sweepTargets()
		if len(targets) == 0 {
			_ = d.log.Append(Event{Kind: EventError, Turn: d.turns.load(),
				Detail: mustJSON("virtual scheduler has no eligible active personas; refusing to spin without advancing turns")})
			return d.turns.load()
		}
		for _, target := range targets {
			for range target.times {
				if ctx.Err() != nil || (d.cfg.MaxTurns > 0 && d.turns.load() >= int64(d.cfg.MaxTurns)) {
					return d.turns.load()
				}
				if d.runTurn(ctx, target.p) {
					return d.turns.load()
				}
				current := d.turns.load()
				if current > lastSnapshot && current%int64(snapshotEvery) == 0 {
					// Phase 2 (Verenia SPEC §2): the belief update runs
					// BEFORE the snapshot on the virtual clock's boundary
					// too — the snapshot records the post-update vector,
					// aligned with the belief events the same step emits.
					d.stepBeliefs(ctx)
					if err := d.writeSnapshot(ctx); err != nil {
						_ = d.log.Append(Event{Kind: EventError, Turn: current, Detail: mustJSON(err.Error())})
					}
					lastSnapshot = current
				}
			}
		}
	}
}

func (d *Driver) fireVirtualBeats(ctx context.Context, step time.Duration, turn int64) {
	selected := map[string]bool{}
	for _, b := range d.cfg.Beats {
		at := int64(0)
		if b.AtTurn != nil {
			at = *b.AtTurn
		} else if step > 0 && b.At > 0 {
			at = int64(b.At / step)
		}
		if at <= turn {
			selected[b.ID] = true
		}
	}
	d.fireEligibleBeats(ctx, 0, selected)
}
