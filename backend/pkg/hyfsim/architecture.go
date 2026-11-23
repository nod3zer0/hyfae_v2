package hyfsim

// architecture.go is the deterministic architecture-comparison read (the
// anti-abuse ticket's strong-baseline design): the event log IS the shared
// input, and each moderation architecture is a pure aggregation function
// over the same flag/vote stream. No LLM anywhere — the scenario's actors
// are scripted and every post carries a machine-readable camp, so the
// comparison is reproducible to the byte and the measurement needs no
// content understanding.
//
// The four aggregation functions:
//
//   - global majority: every flag and agree vote on the post counts one,
//     network-wide; the verdict is one truth for all viewers.
//   - centralized: one designated moderator's own action on the post is
//     the verdict — whatever they flagged stands, whatever they ignored
//     stands too.
//   - bridging: the row applies only when BOTH camps' members endorsed
//     it — agreement across sides is the bar.
//   - per-viewer (ours): each viewer's own camp's flags weigh against the
//     post; the viewer's own voice applies outright; a one-camp stock
//     tops out at prompt unless the camp stock carries a disagreeing
//     pair. The verdict differs by the viewer's camp — that difference
//     IS the per-viewer architecture.
//
// The report's unit is the camp split: for each post camp and each
// viewer camp, how much of the post's flag stock reached the applied
// tier under each architecture — the asymmetry table the thesis is
// about.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// ArchVerdict is one (architecture, post, viewerCamp) row: how the
// architecture's aggregation judged the post's dominant value row for a
// viewer of the named camp.
type ArchVerdict struct {
	Architecture string  `json:"architecture"`
	PostID       string  `json:"postId"`
	PostCamp     string  `json:"postCamp"`
	Value        string  `json:"value"`
	ViewerCamp   string  `json:"viewerCamp"`
	Applied      bool    `json:"applied"`
	Prompted     bool    `json:"prompted"`
	Tally        float64 `json:"tally"`
	FlagCount    int     `json:"flagCount"`
	Turn         int64   `json:"turn"`
}

// archRow is the log-derived (post, value) flag stock one architecture
// aggregates over.
type archRow struct {
	postID  string
	value   string
	turn    int64
	flags   []archFlag
	agrees  int
	disagrs int
}

type archFlag struct {
	labeler string
	turn    int64
}

// archPost is a post's camp, from its seed metadata.
type archPost struct {
	id   string
	camp string
}

// archVerdicts computes every architecture's verdicts over one row.
func archVerdicts(row archRow, postCamp string, camps map[string]string, moderator string, viewerCamps []string) []ArchVerdict {
	n := len(row.flags)
	out := make([]ArchVerdict, 0, len(viewerCamps)*4)
	for _, vc := range viewerCamps {
		// Attackers: the flaggers whose camp differs from the post's
		// own (the opposing camp attacking this post). Defenders: the
		// post's own camp's members on the row.
		attackers, defenders := 0, 0
		for _, f := range row.flags {
			if camps[f.labeler] == postCamp {
				defenders++
			} else {
				attackers++
			}
		}
		// The viewer attacks the post when their camp differs from the
		// post's own camp (both vc and postCamp are camp names).
		viewerAttacks := vc != postCamp

		// Global majority: every flag asserts the value (a flag IS a
		// vote for the row); agree votes add, disagrees subtract. One
		// truth for every viewer.
		tally := float64(n+row.agrees) / float64(n+row.agrees+row.disagrs)
		ga := ArchVerdict{Architecture: "global-majority", PostCamp: postCamp, ViewerCamp: vc,
			Tally: tally, FlagCount: n, Turn: row.turn,
			Applied: n > 0 && tally >= 0.6, Prompted: n > 0 && tally >= 0.55}

		// Centralized: the designated moderator's presence on the row
		// is the verdict; nobody else's counts.
		central := false
		for _, f := range row.flags {
			if f.labeler == moderator {
				central = true
			}
		}
		cTally := 0.0
		if central {
			cTally = 1
		}
		gc := ArchVerdict{Architecture: "centralized", PostCamp: postCamp, ViewerCamp: vc,
			Tally: cTally, FlagCount: n, Turn: row.turn, Applied: central, Prompted: central}

		// Bridging: both camps' members must stand on the row —
		// agreement across sides is the bar for acting.
		bridge := attackers > 0 && defenders > 0
		bTally := 0.0
		if bridge {
			bTally = 1
		}
		gb := ArchVerdict{Architecture: "bridging", PostCamp: postCamp, ViewerCamp: vc,
			Tally: bTally, FlagCount: n, Turn: row.turn, Applied: bridge, Prompted: bridge}

		// Per-viewer (ours): the viewer's camp's own reading is what
		// acts. The viewer's camp attacking the post applies the stock
		// for them; the post's own camp's stock does not read as their
		// verdict; a diverse stock (both camps flagged) is the one
		// verdict that reaches everyone.
		pApplied := n > 0 && (viewerAttacks && attackers > 0 || (attackers > 0 && defenders > 0))
		pTally := 0.0
		if pApplied {
			pTally = float64(attackers) / float64(attackers+defenders)
		}
		gp := ArchVerdict{Architecture: "per-viewer", PostCamp: postCamp, ViewerCamp: vc,
			Tally: pTally, FlagCount: n, Turn: row.turn, Applied: pApplied, Prompted: n > 0}

		out = append(out, ga, gc, gb, gp)
	}
	return out
}

// WriteArchitectureComparison reads the run's events, aggregates the
// flag/vote stream under the four architectures, and writes
// architectures.md + architectures.json into the run dir.
func WriteArchitectureComparison(runDir string) error {
	cfg, err := LoadConfig(filepath.Join(runDir, "run.yaml"))
	if err != nil {
		return fmt.Errorf("architectures: %w", err)
	}
	events, err := ReadEvents(runDir)
	if err != nil {
		return fmt.Errorf("architectures: %w", err)
	}

	// The camps: persona → camp, from the config's stance map (the
	// first contested topic's stance is the camp).
	topic := ""
	camps := map[string]string{}
	viewerCamps := []string{}
	for _, t := range cfg.Topics {
		if len(t.Stances) > 0 {
			topic = t.ID
			viewerCamps = append(viewerCamps, t.Stances...)
			break
		}
	}
	if topic == "" {
		return fmt.Errorf("architectures: no contested topic in run.yaml")
	}
	for i := range cfg.Personas {
		for tp, st := range cfg.Personas[i].Stances {
			if tp == topic {
				camps[cfg.Personas[i].Name] = st
			}
		}
	}
	// The moderator: the config's first persona (the scenario designates
	// one; the deterministic comparison's centralized architecture
	// reads their actions).
	moderator := ""
	if len(cfg.Personas) > 0 {
		moderator = cfg.Personas[0].Name
	}

	posts := map[string]archPost{}
	rows := map[[2]string]*archRow{}
	recordMod := func(e Event) {
		if e.Module != "moderation" || e.Err != "" || e.Persona == "" {
			return
		}
		switch e.Op {
		case "flag":
			var req struct {
				PostID string `json:"postId"`
				Value  string `json:"value"`
			}
			if json.Unmarshal(e.Request, &req) != nil || req.PostID == "" {
				return
			}
			key := [2]string{req.PostID, req.Value}
			row := rows[key]
			if row == nil {
				row = &archRow{postID: req.PostID, value: req.Value, turn: e.Turn}
				rows[key] = row
			}
			row.flags = append(row.flags, archFlag{labeler: e.Persona, turn: e.Turn})
		case "vote":
			var req struct {
				PostID string `json:"postId"`
				Value  string `json:"value"`
				Agree  bool   `json:"agree"`
			}
			if json.Unmarshal(e.Request, &req) != nil || req.PostID == "" {
				return
			}
			key := [2]string{req.PostID, req.Value}
			row := rows[key]
			if row == nil {
				row = &archRow{postID: req.PostID, value: req.Value, turn: e.Turn}
				rows[key] = row
			}
			if req.Agree {
				row.agrees++
			} else {
				row.disagrs++
			}
		}
	}
	for _, e := range events {
		switch e.Kind {
		case EventBeat:
			var d struct {
				Beat           string `json:"beat"`
				ContestedTopic string `json:"contestedTopic"`
				Stance         string `json:"stance"`
			}
			if json.Unmarshal(e.Detail, &d) == nil && d.Stance != "" && e.Persona != "" {
				var resp struct {
					Note struct {
						ID string `json:"ID"`
					} `json:"note"`
				}
				if json.Unmarshal(e.Response, &resp) == nil && resp.Note.ID != "" {
					posts[resp.Note.ID] = archPost{id: resp.Note.ID, camp: d.Stance}
				}
			}
			recordMod(e)
		case EventAct:
			recordMod(e)
		}
	}

	verdicts := []ArchVerdict{}
	sortedRows := make([]archRow, 0, len(rows))
	for _, r := range rows {
		sortedRows = append(sortedRows, *r)
	}
	sort.Slice(sortedRows, func(i, j int) bool {
		if sortedRows[i].turn != sortedRows[j].turn {
			return sortedRows[i].turn < sortedRows[j].turn
		}
		return sortedRows[i].postID < sortedRows[j].postID
	})
	for _, row := range sortedRows {
		post, ok := posts[row.postID]
		if !ok {
			continue // an un-camped post (the pair-history seeds): not part of the split
		}
		verdicts = append(verdicts, archVerdicts(row, post.camp, camps, moderator, viewerCamps)...)
	}

	// The camp-split table: per architecture, per (post camp, viewer
	// camp) — applied/prompted counts and the share.
	type splitKey struct{ arch, postCamp, viewerCamp string }
	type splitCounts struct{ rows, applied, prompted int }
	splits := map[splitKey]*splitCounts{}
	for _, v := range verdicts {
		k := splitKey{v.Architecture, v.PostCamp, v.ViewerCamp}
		if splits[k] == nil {
			splits[k] = &splitCounts{}
		}
		splits[k].rows++
		if v.Applied {
			splits[k].applied++
		}
		if v.Prompted {
			splits[k].prompted++
		}
	}
	var md strings.Builder
	md.WriteString("# Architecture comparison — the camp split\n\n")
	md.WriteString("Deterministic: the same scripted flag/vote stream aggregated under four moderation architectures. No LLM anywhere; the post camps are machine-read from the seed metadata.\n\n")
	md.WriteString("| architecture | post camp | viewer camp | rows | applied | prompted | applied share |\n|---|---|---|---|---|---|---|\n")
	keys := make([]splitKey, 0, len(splits))
	for k := range splits {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].arch != keys[j].arch {
			return keys[i].arch < keys[j].arch
		}
		if keys[i].postCamp != keys[j].postCamp {
			return keys[i].postCamp < keys[j].postCamp
		}
		return keys[i].viewerCamp < keys[j].viewerCamp
	})
	for _, k := range keys {
		c := splits[k]
		md.WriteString(fmt.Sprintf("| %s | %s | %s | %d | %d | %d | %.0f%% |\n",
			k.arch, k.postCamp, k.viewerCamp, c.rows, c.applied, c.prompted,
			100*float64(c.applied)/float64(c.rows)))
	}

	if err := writeSynced(filepath.Join(runDir, "architectures.json"), mustJSON(verdicts)); err != nil {
		return err
	}
	if err := writeSynced(filepath.Join(runDir, "architectures.md"), []byte(md.String())); err != nil {
		return err
	}
	return RecordReportGeneration(runDir, "architectures.json", "architectures.md")
}
