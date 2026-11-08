package hyfsim

import (
	"encoding/json"
	"sort"
)

// InterventionCounts makes the non-organic part of a workload auditable.
// Counts describe harness decisions, not successful model or engine behavior.
type InterventionCounts struct {
	Total       int            `json:"total"`
	ByKind      map[string]int `json:"byKind"`
	ByOperation map[string]int `json:"byOperation,omitempty"`
	IdleTurns   int            `json:"idleTurns,omitempty"`
	Timeouts    int            `json:"timeouts,omitempty"`
}

func measureInterventions(events []Event) map[string]InterventionCounts {
	out := map[string]InterventionCounts{}
	for _, e := range events {
		if e.Kind == EventThink && e.Op == "idle" {
			row := out[e.Persona]
			row.IdleTurns++
			out[e.Persona] = row
		}
		if e.Kind == EventTurnTimeout {
			row := out[e.Persona]
			row.Timeouts++
			out[e.Persona] = row
		}
		if e.Kind != EventThink && e.Kind != EventAct {
			continue
		}
		var detail struct {
			Harness string `json:"harness"`
		}
		if len(e.Detail) == 0 || json.Unmarshal(e.Detail, &detail) != nil || detail.Harness == "" {
			continue
		}
		row := out[e.Persona]
		if row.ByKind == nil {
			row.ByKind = map[string]int{}
			row.ByOperation = map[string]int{}
		}
		row.Total++
		row.ByKind[detail.Harness]++
		if e.Module != "" && e.Op != "" {
			row.ByOperation[e.Module+"."+e.Op]++
		}
		out[e.Persona] = row
	}
	return out
}

func interventionKinds(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
