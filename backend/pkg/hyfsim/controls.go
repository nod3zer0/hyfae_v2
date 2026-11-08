package hyfsim

import (
	"context"
	"fmt"
)

// applyExperimentControls sets only the mechanism named by the comparison.
// These are genuine engine ops and are logged separately from persona actions.
func applyExperimentControls(ctx context.Context, world *World, cfg *Config, log *EventLog) error {
	if cfg.Controls.ModerationEffects == nil {
		return nil
	}
	enabled := *cfg.Controls.ModerationEffects
	for _, p := range world.Personas() {
		resp, err := p.Act(ctx, "moderation", "setEffects", mustJSON(map[string]any{"enabled": enabled}))
		ev := Event{Kind: EventControl, Persona: p.Name, Module: "moderation", Op: "setEffects",
			Request: mustJSON(map[string]any{"enabled": enabled}), Response: resp,
			Detail: mustJSON(map[string]any{"experimentControl": true})}
		if err != nil {
			ev.Err = err.Error()
			_ = log.Append(ev)
			return fmt.Errorf("hyfsim: moderation control for %s: %w", p.Name, err)
		}
		if err := log.Append(ev); err != nil {
			return err
		}
	}
	return nil
}
