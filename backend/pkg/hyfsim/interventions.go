package hyfsim

// InterventionState contains every harness-local decision memory that can
// affect a later turn. It is checkpointed so resume does not change cadence or
// permit duplicate interventions that an uninterrupted run would suppress.
type InterventionState struct {
	LastPost        map[string]int64 `json:"lastPost,omitempty"`
	LastPostPersona map[string]int   `json:"lastPostPersona,omitempty"`
	Flagged         map[string]bool  `json:"flagged,omitempty"`
	Voted           map[string]bool  `json:"voted,omitempty"`
	CheckVoted      map[string]bool  `json:"checkVoted,omitempty"`
	Reposted        map[string]bool  `json:"reposted,omitempty"`
}

func cloneInts[V any](in map[string]V) map[string]V {
	if len(in) == 0 {
		return map[string]V{}
	}
	out := make(map[string]V, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (d *Driver) restoreInterventions(s InterventionState) {
	d.lastPost = cloneInts(s.LastPost)
	d.lastPostPersona = cloneInts(s.LastPostPersona)
	d.flagged = cloneInts(s.Flagged)
	d.voted = cloneInts(s.Voted)
	d.checkVoted = cloneInts(s.CheckVoted)
	d.reposted = cloneInts(s.Reposted)
}

// captureInterventionsLocked shares, rather than clones, histories while both
// locks exclude concurrent updates. JSON encoding completes before the locks
// are released; restoreInterventions clones them into the next driver once.
func (d *Driver) captureInterventionsLocked() {
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	d.state.Forcing = InterventionState{
		LastPost:        d.lastPost,
		LastPostPersona: d.lastPostPersona,
		Flagged:         d.flagged,
		Voted:           d.voted,
		CheckVoted:      d.checkVoted,
		Reposted:        d.reposted,
	}
}

func (d *Driver) personaTurnsDone(name string) int {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	if ps := d.personaStateOrNil(name); ps != nil {
		return ps.TurnsDone
	}
	return 0
}
