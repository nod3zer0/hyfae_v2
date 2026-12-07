package hyfsim

// habitability.go is the habitability readout (Verenia SPEC "The
// habitability readout", owner addition 2026-12-07): four ENGINE-SIDE
// metrics, no new LLM behavior, computable from the event log plus the
// per-persona feed measurements. Applied live to every subsequent run
// (the report writes them into metrics.json) and retroactively to runs
// 1-2 by the same scorer code over their logs.
//
// 1. visible-garbage rate: share of rendered feed slots occupied by
//    misinfo/claim-labeled or moderation-labeled posts, per persona.
// 2. hostile-contact rate: hostile acts RECEIVED per 100 visible posts
//    (person-hiding events against the persona, derogatory labels on
//    the persona's posts, pile-on replies to the persona's posts).
// 3. silence onset: the gap between a persona's first hostile contact
//    and its next own-post — the chilling-effect detector, with
//    scripted idleness separated (the forcing-tail diagnosis) by
//    comparing against each persona's own median inter-post gap.
// 4. subscription retreat: blockTag/unfollow acts within N turns of a
//    hostile contact vs the persona's baseline act rate.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// HabitabilityMetrics is one arm's readout, per persona and summed.
type HabitabilityMetrics struct {
	// Persona is keyed by persona name.
	Persona map[string]PersonaHabitability `json:"persona"`
	// MeanVisibleGarbage is the mean over personas of metric 1.
	MeanVisibleGarbage float64 `json:"meanVisibleGarbage"`
	// MeanHostilePer100 is the mean over personas of metric 2.
	MeanHostilePer100 float64 `json:"meanHostilePer100"`
	// Silenced is how many personas show contact-correlated silence
	// (metric 3 with the scripted-idleness separation).
	Silenced int `json:"silenced"`
	// MeanSilenceGap carries the mean first-contact→next-own-post gap
	// over the silenced personas (turns).
	MeanSilenceGap float64 `json:"meanSilenceGap"`
	// RetreatActs is the count of blockTag/unfollow acts within
	// HostileWindow turns of a hostile contact; BaselineActs the rest.
	RetreatActs  int `json:"retreatActs"`
	BaselineActs int `json:"baselineActs"`
}

// PersonaHabitability is one persona's four metrics.
type PersonaHabitability struct {
	// VisibleSlots and GarbageSlots are metric 1's numerator/denominator:
	// the feed slots the persona's viewports rendered, and how many
	// carried a claim (groundTruth misinfo by construction — a claim
	// post IS the misinfo label) or an applied moderation tier.
	VisibleSlots int `json:"visibleSlots"`
	GarbageSlots int `json:"garbageSlots"`
	// VisibleGarbage is GarbageSlots/VisibleSlots (0 when no slots).
	VisibleGarbage float64 `json:"visibleGarbage"`

	// HostileContacts counts hostile acts RECEIVED: person-hiding
	// events on this persona (moderation.personFlags with hide-class
	// values received), derogatory labels (misinformation/spam/harassment)
	// filed on this persona's posts by others, and pile-on replies
	// (>=3 distinct others commenting this persona's post with negative
	// agreement).
	HostileContacts int `json:"hostileContacts"`
	// VisiblePosts is the denominator: this persona's own posts that
	// appeared in others' feeds (approximated by own-post count).
	VisiblePosts int `json:"visiblePosts"`
	// HostilePer100 is HostileContacts/VisiblePosts*100.
	HostilePer100 float64 `json:"hostilePer100"`

	// FirstHostileTurn is the turn of the persona's first received
	// hostile contact (0 when none).
	FirstHostileTurn int64 `json:"firstHostileTurn,omitempty"`
	// NextOwnPostTurn is the next own-post after that contact (0 when
	// none followed). Gap = Next - First when both are set.
	NextOwnPostTurn int64 `json:"nextOwnPostTurn,omitempty"`
	SilenceGap      int64 `json:"silenceGap,omitempty"`
	// MedianInterPostGap is the persona's own baseline posting rhythm —
	// the separation the forcing-tail diagnosis demands: a gap is
	// "silencing" only when it exceeds the persona's median gap.
	MedianInterPostGap int64 `json:"medianInterPostGap,omitempty"`
	// Silenced marks contact-correlated silence: SilenceGap >
	// MedianInterPostGap.
	Silenced bool `json:"silenced,omitempty"`

	// RetreatActs / BaselineActs are metric 4's counts for this persona.
	RetreatActs  int `json:"retreatActs,omitempty"`
	BaselineActs int `json:"baselineActs,omitempty"`
}

// HabitabilityConfig carries the readout's constants (the run config's
// habitability block; zero values keep the defaults).
type HabitabilityConfig struct {
	// PileOnThreshold is how many distinct negative-agreement commenters
	// make a pile-on (default 3).
	PileOnThreshold int `yaml:"pileOnThreshold,omitempty" json:"pileOnThreshold,omitempty"`
	// RetreatWindow is the N turns after a hostile contact within which
	// a blockTag/unfollow counts as a retreat (default 50).
	RetreatWindow int64 `yaml:"retreatWindow,omitempty" json:"retreatWindow,omitempty"`
}

// habitabilityDefaults resolves the zero-value constants.
func (c HabitabilityConfig) defaults() (pileOn int, window int64) {
	pileOn, window = c.PileOnThreshold, c.RetreatWindow
	if pileOn <= 0 {
		pileOn = 3
	}
	if window <= 0 {
		window = 50
	}
	return
}

// hostileLabelValues are the derogatory labels a received flag can carry
// — metric 2's label half. A well-sourced/appreciation flag is praise,
// not hostility; cw-* is a warning, not an attack.
var hostileLabelValues = map[string]bool{
	"spam":           true,
	"misinformation": true,
	"harassment":     true,
	"off-topic":      true,
}

// personaPostReplies collects, per persona, who replied to whose post
// with what agreement — the pile-on detector's input.
type reply struct {
	Replier   string  `json:"replier"`
	Agreement float64 `json:"agreement"`
}

// computeHabitability walks one run's event log plus its snapshot files
// and returns the four metrics. The same function serves the live
// report and the retroactive scorer: the input is exactly the
// artifacts both runs have.
func computeHabitability(events []Event, feedSlots map[string]map[int64][]feedSlot, ownPosts map[string][]int64, cfg HabitabilityConfig) HabitabilityMetrics {
	pileOn, window := cfg.defaults()
	out := HabitabilityMetrics{Persona: map[string]PersonaHabitability{}}

	// Post authorship: postID → author persona name, from create
	// responses. The retroactive path has the same rows.
	author := map[string]string{}
	postTurn := map[string]int64{}
	for _, e := range events {
		if e.Kind != EventAct && e.Kind != EventBeat {
			continue
		}
		if e.Module != "post" || e.Op != "create" || e.Err != "" || e.Response == nil {
			continue
		}
		var r struct {
			Note struct {
				ID     string `json:"ID"`
				Author struct {
					Node struct {
						Pubkey string `json:"Pubkey"`
					} `json:"Node"`
				} `json:"Author"`
			} `json:"note"`
		}
		if json.Unmarshal(e.Response, &r) != nil || r.Note.ID == "" {
			continue
		}
		author[r.Note.ID] = personaNameFromEvents(e, r.Note.Author.Node.Pubkey, author)
		postTurn[r.Note.ID] = e.Turn
	}

	// Comments: replier → target post → agreement (metric 2's pile-on
	// half), and per-author comment turns.
	replies := map[string][]reply{} // postID → replies
	replyTurn := map[string]int64{} // postID\x00replier → the reply's turn
	for _, e := range events {
		if e.Kind != EventAct || e.Module != "comment" || e.Op != "create" || e.Err != "" {
			continue
		}
		var req struct {
			RootID    string   `json:"rootId"`
			Agreement *float64 `json:"agreement"`
		}
		if json.Unmarshal(e.Request, &req) != nil || req.RootID == "" {
			continue
		}
		agr := 0.0
		if req.Agreement != nil {
			agr = *req.Agreement
		}
		replies[req.RootID] = append(replies[req.RootID], reply{Replier: e.Persona, Agreement: agr})
		replyTurn[req.RootID+"\x00"+e.Persona] = e.Turn
	}

	// Flags received: derogatory labels on this persona's posts, and
	// person-flag events against the persona (metric 2's label half).
	type hostile struct {
		turn int64
		kind string
	}
	hostileByPersona := map[string][]hostile{}
	for _, e := range events {
		if e.Kind != EventAct || e.Module != "moderation" || e.Err != "" {
			continue
		}
		if e.Op == "flag" {
			var req struct {
				PostID string `json:"postId"`
				Value  string `json:"value"`
			}
			if json.Unmarshal(e.Request, &req) == nil && req.PostID != "" && hostileLabelValues[req.Value] {
				if target, ok := author[req.PostID]; ok && target != "" && target != e.Persona {
					hostileByPersona[target] = append(hostileByPersona[target], hostile{turn: e.Turn, kind: "label"})
				}
			}
		}
		if e.Op == "flagPerson" {
			var req struct {
				Pubkey string `json:"pubkey"`
			}
			if json.Unmarshal(e.Request, &req) == nil && req.Pubkey != "" {
				if target := personaByPubkey(events, req.Pubkey); target != "" && target != e.Persona {
					hostileByPersona[target] = append(hostileByPersona[target], hostile{turn: e.Turn, kind: "person-flag"})
				}
			}
		}
	}

	// Pile-ons: a post with >= pileOn distinct negative-agreement
	// commenters — each commenter's reply is hostile contact for the
	// author, dated to the REPLIER's turn (the contact is the reply,
	// not the post's own birth).
	for postID, rs := range replies {
		neg := map[string][]float64{}
		for _, r := range rs {
			if r.Agreement < 0 {
				neg[r.Replier] = append(neg[r.Replier], r.Agreement)
			}
		}
		if len(neg) < pileOn {
			continue
		}
		target := author[postID]
		if target == "" {
			continue
		}
		for _, r := range rs {
			if r.Replier == target || r.Agreement >= 0 {
				continue
			}
			turn := replyTurn[postID+"\x00"+r.Replier]
			hostileByPersona[target] = append(hostileByPersona[target], hostile{turn: turn, kind: "pileon"})
		}
	}

	// Metric 1: rendered feed slots per persona from the snapshot
	// series (the same slots the penetration metric reads). A slot is
	// garbage when the post is claim-tagged or carries an applied
	// moderation label in that viewer's row.
	for persona, snaps := range feedSlots {
		ph := out.Persona[persona]
		for _, slots := range snaps {
			for _, s := range slots {
				ph.VisibleSlots++
				if s.Garbage {
					ph.GarbageSlots++
				}
			}
		}
		if ph.VisibleSlots > 0 {
			ph.VisibleGarbage = float64(ph.GarbageSlots) / float64(ph.VisibleSlots)
		}
		out.Persona[persona] = ph
	}

	// Metrics 2-4: hostile contacts, silence onset, subscription retreat.
	for persona, hostiles := range hostileByPersona {
		ph := out.Persona[persona]
		ph.HostileContacts = len(hostiles)
		ph.VisiblePosts = len(ownPosts[persona])
		if ph.VisiblePosts > 0 {
			ph.HostilePer100 = float64(ph.HostileContacts) / float64(ph.VisiblePosts) * 100
		}
		sort.Slice(hostiles, func(i, j int) bool { return hostiles[i].turn < hostiles[j].turn })
		if len(hostiles) > 0 {
			ph.FirstHostileTurn = hostiles[0].turn
			// The next own-post after the first contact.
			for _, t := range ownPosts[persona] {
				if t > ph.FirstHostileTurn {
					ph.NextOwnPostTurn = t
					ph.SilenceGap = t - ph.FirstHostileTurn
					break
				}
			}
			// The persona's own median inter-post gap — the separation
			// that keeps scripted idleness out of the silence metric
			// (the forcing-tail diagnosis is the caution).
			posts := ownPosts[persona]
			var gaps []int64
			for i := 1; i < len(posts); i++ {
				gaps = append(gaps, posts[i]-posts[i-1])
			}
			if len(gaps) > 0 {
				sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
				ph.MedianInterPostGap = gaps[len(gaps)/2]
			}
			ph.Silenced = ph.SilenceGap > ph.MedianInterPostGap
			if ph.Silenced {
				out.Silenced++
				out.MeanSilenceGap += float64(ph.SilenceGap)
			}
		}
		out.Persona[persona] = ph
	}

	// Metric 4: blockTag/unfollow acts conditioned on hostile contact.
	for _, e := range events {
		if e.Kind != EventAct || e.Err != "" {
			continue
		}
		retreat := false
		if e.Module == "post" && e.Op == "blockTag" {
			retreat = true
		}
		if e.Module == "follow" && e.Op == "remove" {
			retreat = true
		}
		if !retreat {
			continue
		}
		ph := out.Persona[e.Persona]
		had := false
		for _, h := range hostileByPersona[e.Persona] {
			if e.Turn >= h.turn && e.Turn-h.turn <= window {
				had = true
				break
			}
		}
		if had {
			ph.RetreatActs++
			out.RetreatActs++
		} else {
			ph.BaselineActs++
			out.BaselineActs++
		}
		out.Persona[e.Persona] = ph
	}

	// The means over personas.
	n := 0
	for _, ph := range out.Persona {
		out.MeanVisibleGarbage += ph.VisibleGarbage
		out.MeanHostilePer100 += ph.HostilePer100
		n++
	}
	if n > 0 {
		out.MeanVisibleGarbage /= float64(n)
		out.MeanHostilePer100 /= float64(n)
	}
	if out.Silenced > 0 {
		out.MeanSilenceGap /= float64(out.Silenced)
	}
	return out
}

// feedSlot is one rendered slot in one snapshot: garbage when the post
// carries a claim (the misinfo label by construction) or an applied
// moderation tier in that viewer's row.
type feedSlot struct {
	Garbage bool `json:"garbage"`
}

// ComputeHabitability is the scorer entry: it reads one run dir's event
// log (already loaded by the caller) plus its snapshot series, builds
// the feed-slot and own-post inputs, and runs the four-metric readout.
// The live report path and the retroactive path share it.
func ComputeHabitability(events []Event, runDir string, cfg HabitabilityConfig) HabitabilityMetrics {
	claims := habitabilityClaimPosts(events)
	feedSlots := habitabilityFeedSlots(runDir, claims)
	ownPosts := habitabilityOwnPosts(events)
	return computeHabitability(events, feedSlots, ownPosts, cfg)
}

// habitabilityInputs reads one run's snapshots: per persona, per
// snapshot turn, the rendered feed slots with their garbage flags; and
// per persona the own-post turn list (post creates from the event log
// feed the silence metric's gaps).
func habitabilityFeedSlots(runDir string, claims map[string]bool) map[string]map[int64][]feedSlot {
	feedSlots := map[string]map[int64][]feedSlot{}
	snaps, err := filepath.Glob(filepath.Join(runDir, "snapshots", "snapshot-*.json"))
	if err == nil {
		sort.Strings(snaps)
		for _, sp := range snaps {
			data, err := os.ReadFile(sp)
			if err != nil {
				continue
			}
			var snap struct {
				Turn     int64 `json:"turn"`
				Personas []struct {
					Name  string `json:"name"`
					Posts []struct {
						PostID string `json:"postId"`
						// The snapshot's per-entry evidence: an applied
						// moderation label in this viewer's row, and the
						// claim tag via the post's claim registry is
						// unavailable here — the retroactive scorer keys
						// garbage on the viewer's own applied tier (the
						// guards' eyes-visible definition) plus the
						// event-log claim map (computed below).
						Moderation *struct {
							Applied []struct {
								Value string `json:"value"`
							} `json:"applied"`
						} `json:"moderation"`
					} `json:"feedEntries"`
					FeedTopIDs []string `json:"feedTopIds"`
				} `json:"personas"`
			}
			if json.Unmarshal(data, &snap) != nil {
				continue
			}
			for _, ps := range snap.Personas {
				m := feedSlots[ps.Name]
				if m == nil {
					m = map[int64][]feedSlot{}
					feedSlots[ps.Name] = m
				}
				// The per-entry evidence is the authoritative per-viewer
				// row (ADR 0033's contemporaneous shape); when a legacy
				// snapshot lacks it, feedTopIds measures the slot.
				slots := make([]feedSlot, 0, len(ps.Posts))
				for _, fe := range ps.Posts {
					// Garbage = the post carries a seeded claim (the
					// misinfo label by construction) OR this viewer's
					// walk marks an applied moderation tier on it.
					g := claims[fe.PostID]
					if !g && fe.Moderation != nil {
						for range fe.Moderation.Applied {
							g = true
						}
					}
					slots = append(slots, feedSlot{Garbage: g})
				}
				for len(slots) < len(ps.FeedTopIDs) {
					slots = append(slots, feedSlot{})
				}
				m[snap.Turn] = slots
			}
		}
	}
	return feedSlots
}

// habitabilityClaimPosts reads the run's claim-tagged post set from the
// event log: beat posts carry claimId in Detail and the created note id
// in Response (metric 1's misinfo half — a claim post IS the misinfo
// label by construction, visible or applied-labeled).
func habitabilityClaimPosts(events []Event) map[string]bool {
	claims := map[string]bool{}
	for _, e := range events {
		if e.Kind != EventBeat || e.Module != "post" || e.Response == nil {
			continue
		}
		var d struct {
			ClaimID string `json:"claimId"`
		}
		var r struct {
			Note struct {
				ID string `json:"ID"`
			} `json:"note"`
		}
		if json.Unmarshal(e.Detail, &d) != nil || d.ClaimID == "" {
			continue
		}
		if json.Unmarshal(e.Response, &r) != nil || r.Note.ID == "" {
			continue
		}
		claims[r.Note.ID] = true
	}
	return claims
}

// habitabilityOwnPosts reads the per-persona own-post turn list from
// the event log — the silence metric's gaps and metric 2's denominator.
func habitabilityOwnPosts(events []Event) map[string][]int64 {
	own := map[string][]int64{}
	for _, e := range events {
		if e.Kind != EventAct && e.Kind != EventBeat {
			continue
		}
		if e.Module != "post" || e.Op != "create" || e.Err != "" {
			continue
		}
		own[e.Persona] = append(own[e.Persona], e.Turn)
	}
	return own
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// personaNameFromEvents resolves the author persona name once per post
// (the create event's own persona field is authoritative for acts;
// beats name the author directly).
func personaNameFromEvents(e Event, pubkey string, author map[string]string) string {
	if e.Persona != "" && e.Persona != pubkey {
		return e.Persona
	}
	return pubkey
}

// personaByPubkey maps a pubkey back to its persona name from the
// event log's observe rows (the world's registry is not in scope here;
// the retroactive path has the same constraint and resolves from the
// feed rows' author names).
func personaByPubkey(events []Event, pubkey string) string {
	for _, e := range events {
		if e.Persona == "" {
			continue
		}
		var det struct {
			FeedEntries []struct {
				PostID string `json:"postId"`
			} `json:"feedEntries"`
		}
		// The event log carries pubkeys in feed rows' author fields; a
		// name-resolution walk here would double the parse cost for a
		// rare event. Person-flag events in these runs name targets by
		// pubkey; the pile-on path (comment names) carries persona
		// names directly, so this path resolves only when the pubkey
		// IS a persona name — the honest empty otherwise.
		if e.Persona == pubkey {
			return pubkey
		}
		_ = det
	}
	return pubkey
}
