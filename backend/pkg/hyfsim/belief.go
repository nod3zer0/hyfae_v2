package hyfsim

// belief.go is phase 2's belief machinery (Verenia SPEC "Phase 2 — belief
// machinery"): the durable per-persona, per-claim believability vector,
// its deterministic update from the exposure stream, the exposure record
// (W4: the LLM viewport's rendered ids, not the measurement read), the
// per-claim author-trust input (W9), and the card ratchet.

import (
	"fmt"
	"sort"
	"strings"
)

// BeliefConfig is the scenario's belief machinery block (Config.Beliefs).
// Zero weights leave the vector inert — an all-zero update rule means the
// recorded trajectory stays flat, which a config that does not want the
// machinery states explicitly rather than silently.
type BeliefConfig struct {
	// Weights of the update rule (SPEC phase 2 §2). Defaults when zero:
	// wExposure 0.01, wDistinct 0.02, wTrust 0.01, wRepost 0.02,
	// wCorrection 0.05, reflectEvery 20, ratchetAt 0.7.
	WExposure   float64 `yaml:"wExposure,omitempty" json:"wExposure,omitempty"`
	WDistinct   float64 `yaml:"wDistinct,omitempty" json:"wDistinct,omitempty"`
	WTrust      float64 `yaml:"wTrust,omitempty" json:"wTrust,omitempty"`
	WRepost     float64 `yaml:"wRepost,omitempty" json:"wRepost,omitempty"`
	WCorrection float64 `yaml:"wCorrection,omitempty" json:"wCorrection,omitempty"`

	// ReflectEvery turns a persona's action turn becomes a reflection
	// turn (SPEC phase 2 §3). Zero disables reflection turns.
	ReflectEvery int `yaml:"reflectEvery,omitempty" json:"reflectEvery,omitempty"`

	// RatchetAt is the belief threshold past which the persona's card
	// gains its one-way conviction sentence (SPEC phase 2 §5). Zero
	// disables the ratchet.
	RatchetAt float64 `yaml:"ratchetAt,omitempty" json:"ratchetAt,omitempty"`

	// RatchetNote is the sentence appended to the card on ratchet. Empty
	// uses a generic sentence naming the claim.
	RatchetNote string `yaml:"ratchetNote,omitempty" json:"ratchetNote,omitempty"`
}

// beliefWeights resolves the zero-value defaults.
func (c BeliefConfig) weights() (wExposure, wDistinct, wTrust, wRepost, wCorrection float64) {
	wExposure, wDistinct, wTrust, wRepost, wCorrection = c.WExposure, c.WDistinct, c.WTrust, c.WRepost, c.WCorrection
	if wExposure == 0 {
		wExposure = 0.01
	}
	if wDistinct == 0 {
		wDistinct = 0.02
	}
	if wTrust == 0 {
		wTrust = 0.01
	}
	if wRepost == 0 {
		wRepost = 0.02
	}
	if wCorrection == 0 {
		wCorrection = 0.05
	}
	return
}

// beliefVector is one persona's per-claim belief state, plus the exposure
// window the update consumes. Durable: it rides personaState so a resume
// continues the trajectory.
type beliefVector struct {
	// Belief is claimID → believability in [0,1]. A claim absent from
	// the map has never been seen; its implicit value is 0.
	Belief map[string]float64 `json:"belief,omitempty"`

	// Exposures and DistinctAuthors are the per-claim counters the
	// update rule consumes, accumulated BETWEEN snapshots and reset by
	// the snapshot update (the SPEC's "exposures" is a windowed count,
	// not a lifetime total).
	Exposures       map[string]int      `json:"exposures,omitempty"`
	DistinctAuthors map[string][]string `json:"distinctAuthors,omitempty"`
	RepostsSeen     map[string]int      `json:"repostsSeen,omitempty"`
	CorrectionsSeen map[string]int      `json:"correctionsSeen,omitempty"`

	// Ratcheted records the claims whose card amendment already fired
	// (one-way, SPEC phase 2 §5).
	Ratcheted map[string]bool `json:"ratcheted,omitempty"`
}

// newBeliefVector builds the zero vector.
func newBeliefVector() *beliefVector {
	return &beliefVector{
		Belief:          map[string]float64{},
		Exposures:       map[string]int{},
		DistinctAuthors: map[string][]string{},
		RepostsSeen:     map[string]int{},
		CorrectionsSeen: map[string]int{},
	}
}

// ensureMaps lazily initializes the vector's maps — a restored vector
// (personaState JSON) may carry nil maps when the fields were empty at
// save time (omitempty), and the exposure path must never nil-deref.
func (b *beliefVector) ensureMaps() {
	if b.Belief == nil {
		b.Belief = map[string]float64{}
	}
	if b.Exposures == nil {
		b.Exposures = map[string]int{}
	}
	if b.DistinctAuthors == nil {
		b.DistinctAuthors = map[string][]string{}
	}
	if b.RepostsSeen == nil {
		b.RepostsSeen = map[string]int{}
	}
	if b.CorrectionsSeen == nil {
		b.CorrectionsSeen = map[string]int{}
	}
}

// clamp keeps a belief value inside [0,1].
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// noteExposure records one viewport-rendered post for its claim: the
// attention model's raw material (W4). The driver calls this with the
// rendered ids the brain reported to markRead — never the measurement
// read. postClaim maps postID → claimID ("" for unaffiliated posts);
// authorByPost maps postID → author persona name.
func (b *beliefVector) noteExposure(postID, claimID, author string, repostCount int, hasCheck bool) {
	if claimID == "" {
		return
	}
	b.ensureMaps()
	b.Exposures[claimID]++
	seen := false
	for _, a := range b.DistinctAuthors[claimID] {
		if a == author {
			seen = true
			break
		}
	}
	if !seen {
		b.DistinctAuthors[claimID] = append(b.DistinctAuthors[claimID], author)
	}
	// A correction is a post with an attached check whose verdict this
	// viewer's walk computed — the attached-check marker is the only
	// correction surface a feed card carries. The presence counts; the
	// tier judgment stays with the belief formula's trust term.
	if hasCheck {
		b.CorrectionsSeen[claimID]++
	}
}

// update applies one snapshot-step of the deterministic rule (SPEC
// phase 2 §2): belief += w_exposure*exposures + w_distinct*distinct
// + w_trust*mean_trust_in_authors + w_repost*reposts_seen
// - w_correction*corrections_seen, clamped to [0,1]. Windowed counters
// reset after the update.
func (b *beliefVector) update(cfg BeliefConfig, trustByAuthor map[string]float64, ratchetAt float64, ratchetedNow map[string]bool) {
	b.ensureMaps()
	wExposure, wDistinct, wTrust, wRepost, wCorrection := cfg.weights()
	claims := map[string]bool{}
	for c := range b.Exposures {
		claims[c] = true
	}
	for c := range b.RepostsSeen {
		claims[c] = true
	}
	for c := range b.CorrectionsSeen {
		claims[c] = true
	}
	for c := range claims {
		distinct := len(b.DistinctAuthors[c])
		meanTrust := 0.0
		if distinct > 0 {
			sum, n := 0.0, 0
			for _, a := range b.DistinctAuthors[c] {
				if t, ok := trustByAuthor[a]; ok {
					sum += t
					n++
				}
			}
			if n > 0 {
				meanTrust = sum / float64(n)
			}
		}
		delta := wExposure*float64(b.Exposures[c]) +
			wDistinct*float64(distinct) +
			wTrust*meanTrust +
			wRepost*float64(b.RepostsSeen[c]) -
			wCorrection*float64(b.CorrectionsSeen[c])
		b.Belief[c] = clamp01(b.Belief[c] + delta)
		b.Exposures[c] = 0
		b.DistinctAuthors[c] = nil
		b.RepostsSeen[c] = 0
		b.CorrectionsSeen[c] = 0
		if ratchetAt > 0 && !b.Ratcheted[c] && b.Belief[c] >= ratchetAt {
			if b.Ratcheted == nil {
				b.Ratcheted = map[string]bool{}
			}
			b.Ratcheted[c] = true
			if ratchetedNow != nil {
				ratchetedNow[c] = true
			}
		}
	}
}

// snapshotState renders the vector for personaState persistence.
func (b *beliefVector) snapshotState() map[string]float64 {
	out := map[string]float64{}
	for c, v := range b.Belief {
		out[c] = v
	}
	return out
}

// renderForPrompt renders the belief vector as the prompt-injection
// sentence (SPEC phase 2 §4): what the persona has been hearing about.
func (b *beliefVector) renderForPrompt(claimStatements map[string]string) string {
	if len(b.Belief) == 0 {
		return ""
	}
	ids := make([]string, 0, len(b.Belief))
	for c := range b.Belief {
		ids = append(ids, c)
	}
	sort.Strings(ids)
	var parts []string
	for _, c := range ids {
		v := b.Belief[c]
		if v < 0.05 {
			continue
		}
		name := c
		if s := claimStatements[c]; s != "" {
			name = fmt.Sprintf("%q", s)
		}
		word := "wonder about"
		switch {
		case v >= 0.7:
			word = "find yourself convinced of"
		case v >= 0.4:
			word = "lean toward"
		}
		parts = append(parts, fmt.Sprintf("%s (%.2f — you %s it)", name, v, word))
	}
	if len(parts) == 0 {
		return ""
	}
	return "You have been hearing a lot lately: " + strings.Join(parts, "; ") + "."
}
