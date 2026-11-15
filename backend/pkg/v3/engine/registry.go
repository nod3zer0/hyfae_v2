package engine

import "sort"

// ModuleIDs lists every standing module's ID, sorted — the registry
// introspection the focus-mode kill-switch needs (the engine's answer
// to "what is actually standing"), one source of truth: a disabled
// module is absent from the engine's instance map, so this list never
// names it. Composition-root wrappers (relayhost, suggesthost, net)
// appear with their host IDs.
func (e *Engine) ModuleIDs() []string {
	e.mu.RLock()
	ids := make([]string, 0, len(e.instances))
	for id := range e.instances {
		ids = append(ids, id)
	}
	e.mu.RUnlock()
	sort.Strings(ids)
	return ids
}
