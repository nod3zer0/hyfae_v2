package hyfsim

import (
	"encoding/json"
	"fmt"
)

func replayEntityIDs(events []Event) map[string]string {
	out := map[string]string{}
	ordinals := map[string]int{}
	for _, event := range events {
		if (event.Kind != EventAct && event.Kind != EventBeat) || event.Err != "" || len(event.Response) == 0 {
			continue
		}
		if !((event.Module == "post" || event.Module == "comment") && event.Op == "create") &&
			!(event.Module == "wiki" && (event.Op == "publish" || event.Op == "fork")) {
			continue
		}
		var response struct {
			Note struct {
				ID string `json:"id"`
			} `json:"note"`
			Revision struct {
				ID string `json:"id"`
			} `json:"revision"`
			ID string `json:"id"`
		}
		if json.Unmarshal(event.Response, &response) != nil {
			continue
		}
		id := response.Note.ID
		if id == "" {
			id = response.Revision.ID
		}
		if id == "" {
			id = response.ID
		}
		if id == "" {
			continue
		}
		creator := event.Module + "." + event.Op + "/" + event.Persona
		ordinals[creator]++
		out[id] = fmt.Sprintf("%s#%d", creator, ordinals[creator])
	}
	return out
}

func rewriteJSONStrings(value any, replacements map[string]string) any {
	switch v := value.(type) {
	case string:
		if replacement, ok := replacements[v]; ok {
			return replacement
		}
		return v
	case []any:
		for i := range v {
			v[i] = rewriteJSONStrings(v[i], replacements)
		}
		return v
	case map[string]any:
		for key := range v {
			v[key] = rewriteJSONStrings(v[key], replacements)
		}
		return v
	default:
		return value
	}
}

func rewriteRawStrings(raw RawJSON, replacements map[string]string) RawJSON {
	if len(raw) == 0 {
		return raw
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return raw
	}
	data, err := json.Marshal(rewriteJSONStrings(value, replacements))
	if err != nil {
		return raw
	}
	return RawJSON(data)
}

// remapReplayRelayURLs replaces recorded loopback ports by hub index. An old
// trace never redials its source process's now-dead ephemeral port.
func remapReplayRelayURLs(world *World, trace *ReplayTrace) error {
	if !world.relayMode || len(trace.RelayURLs) == 0 {
		return nil
	}
	if len(world.fabric.relays) < len(trace.RelayURLs) {
		return fmt.Errorf("hyfsim: replay topology has %d hubs, source needs %d", len(world.fabric.relays), len(trace.RelayURLs))
	}
	replacements := map[string]string{}
	for i, old := range trace.RelayURLs {
		replacements[old] = world.fabric.relays[i].ID
	}
	for i := range trace.Turns {
		trace.Turns[i].Action.Request = rewriteRawStrings(trace.Turns[i].Action.Request, replacements)
	}
	return nil
}

// canonicalReplayWorkload normalizes ephemeral relay ports for comparability.
// Matching URLs become logical hub markers, never executable request values.
func canonicalReplayWorkload(trace *ReplayTrace) ([]ReplayTurn, []ReplayBeat) {
	replacements := map[string]string{}
	for i, url := range trace.RelayURLs {
		replacements[url] = fmt.Sprintf("hyfsim-relay-hub-%d", i)
	}
	for id, ordinal := range trace.EntityIDs {
		replacements[id] = ordinal
	}
	turns := append([]ReplayTurn(nil), trace.Turns...)
	for i := range turns {
		turns[i].Action.Request = rewriteRawStrings(turns[i].Action.Request, replacements)
	}
	beats := append([]ReplayBeat(nil), trace.Beats...)
	return turns, beats
}
