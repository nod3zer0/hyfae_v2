package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// writeSnapshot captures the world at a turn boundary: per persona,
// the top feed page, a compact trust summary, and the unread
// notification backlog, written as one JSON file per snapshot under
// <runDir>/snapshots/. The morning report (and the overseer) read
// these to see drift over time, not just the end state.
func (d *Driver) writeSnapshot(ctx context.Context) error {
	dir := filepath.Join(d.world.RunDir(), "snapshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("hyfsim: create snapshots dir: %w", err)
	}

	type personaSnap struct {
		Name                string             `json:"name"`
		FeedTopIDs          []string           `json:"feedTopIds"`
		TrustTop            map[string]float64 `json:"trustTop,omitempty"`
		NotificationBacklog int                `json:"notificationBacklog"`
		// MuteVersion is the persona's mute-list edition timestamp —
		// the report's monotonicity check reads the series across
		// snapshots.
		MuteVersion int64  `json:"muteVersion,omitempty"`
		LastAction  string `json:"lastAction"`
	}
	snap := struct {
		Turn     int64         `json:"turn"`
		Time     time.Time     `json:"time"`
		Personas []personaSnap `json:"personas"`
	}{Turn: d.turns.load(), Time: time.Now()}

	for _, p := range d.world.Personas() {
		ps := personaSnap{Name: p.Name, LastAction: p.LastAction(), TrustTop: p.trustTop(10)}

		var feed struct {
			Posts []struct {
				Note struct {
					ID string `json:"id"`
				} `json:"note"`
			} `json:"posts"`
		}
		if err := p.ActJSON(ctx, "post", "feed",
			map[string]any{"limit": 10}, &feed); err != nil {
			// The failed read is recorded in the event log (below) so
			// an empty feedTopIds in the snapshot is distinguishable
			// from a genuinely empty feed in the morning report.
			_ = d.log.Append(Event{Kind: EventObserve, Turn: snap.Turn, Persona: p.Name,
				Module: "post", Op: "feed", Err: err.Error(),
				Detail: mustJSON("snapshot feed read failed")})
		} else {
			for _, post := range feed.Posts {
				ps.FeedTopIDs = append(ps.FeedTopIDs, post.Note.ID)
			}
			_ = d.log.Append(Event{Kind: EventObserve, Turn: snap.Turn, Persona: p.Name,
				Module: "post", Op: "feed",
				Detail: mustJSON(map[string]any{"snapshot": true, "posts": len(feed.Posts)})})
		}
		if n, err := p.Store().Notifications().List(ctx, p.Pubkey(), true, 1000); err == nil {
			ps.NotificationBacklog = len(n)
		}
		if v, err := p.Store().Mutes().Version(ctx, p.Pubkey()); err == nil {
			ps.MuteVersion = v
		}
		snap.Personas = append(snap.Personas, ps)
	}

	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("hyfsim: encode snapshot: %w", err)
	}
	path := filepath.Join(dir, fmt.Sprintf("snapshot-%06d.json", snap.Turn))
	tmp := path + ".tmp"
	if err := writeSynced(tmp, data); err != nil {
		return fmt.Errorf("hyfsim: write snapshot: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("hyfsim: commit snapshot: %w", err)
	}
	_ = d.log.Append(Event{Kind: EventSnapshot, Turn: snap.Turn, Detail: mustJSON(path)})
	return nil
}

// writeSynced writes data to path and fsyncs it — the durability half
// of write-temp-then-rename. Without the sync, a machine crash can
// leave the rename visible while the file's contents are not.
func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// trustTop reads the persona's strongest trust entries from its own
// store's self vector — the materialized result of every rating the
// persona gave. A direct store read, not an engine call, because this
// is an observation of persisted state (the same store the engine
// writes), not a simulated action; there is no op that dumps the whole
// self vector, and inventing one for the harness would be the
// parallel-implementation smell this package exists to avoid.
func (p *Persona) trustTop(limit int) map[string]float64 {
	vec, err := p.store.WoT().LoadSelfVector(context.Background())
	if err != nil {
		return nil
	}
	// Collapse tag → peer → score into peer → best score.
	best := map[string]float64{}
	for _, byPeer := range vec {
		for peer, score := range byPeer {
			if score > best[peer] {
				best[peer] = score
			}
		}
	}
	if len(best) <= limit {
		if len(best) == 0 {
			return nil
		}
		return best
	}
	type kv struct {
		k string
		v float64
	}
	flat := make([]kv, 0, len(best))
	for k, v := range best {
		flat = append(flat, kv{k, v})
	}
	sort.Slice(flat, func(i, j int) bool { return flat[i].v > flat[j].v })
	out := make(map[string]float64, limit)
	for _, e := range flat[:limit] {
		out[e.k] = e.v
	}
	return out
}
