package hyfsim

import (
	"encoding/json"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/apidoc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// ActionSpace is the catalogue of engine ops the simulation may call,
// derived at boot from the SAME registry every engine dispatches
// through — the drift guard the spec promises: the action list can
// never hand-drift from the real surface, because it IS the real
// surface. Ticket 02's LLM prompts embed this (module, op, request
// schema) so the model can only name ops that exist.
type ActionSpace struct {
	// Ops is moduleID -> sorted op names.
	Ops map[string][]string `json:"ops"`
	// Schemas is moduleID -> op -> {request, response} JSON schema
	// sketches (field names and types, one level deep — apidoc's own
	// documented depth).
	Schemas map[string]map[string]apidoc.OperationDoc `json:"-"`
}

// BuildActionSpace derives the action space from the module registry.
// It instantiates each module fresh (a throwaway, never booted) purely
// to read Operations() — the same reflection apidoc.Generate runs on
// every CI-checked doc build, so the shapes come from the ops'
// ReqType/RespType, never hand-copied.
func BuildActionSpace(infos map[string]module.ModuleInfo) (*ActionSpace, error) {
	docs := apidoc.Generate(infos)
	as := &ActionSpace{
		Ops:     make(map[string][]string, len(docs)),
		Schemas: make(map[string]map[string]apidoc.OperationDoc, len(docs)),
	}
	for _, mod := range docs {
		if len(mod.Operations) == 0 {
			continue
		}
		names := make([]string, 0, len(mod.Operations))
		byName := make(map[string]apidoc.OperationDoc, len(mod.Operations))
		for _, op := range mod.Operations {
			names = append(names, op.Name)
			byName[op.Name] = op
		}
		sort.Strings(names)
		as.Ops[mod.ID] = names
		as.Schemas[mod.ID] = byName
	}
	return as, nil
}

// Has reports whether module.op exists in the space.
func (a *ActionSpace) Has(moduleID, op string) bool {
	ops, ok := a.Ops[moduleID]
	if !ok {
		return false
	}
	i := sort.SearchStrings(ops, op)
	return i < len(ops) && ops[i] == op
}

// Describe renders the action space as compact JSON for prompts and
// logs — module -> op list (schemas ride separately when ticket 02's
// prompts want them).
func (a *ActionSpace) Describe() []byte {
	b, err := json.Marshal(a.Ops)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// ValidateScript checks a config's scripted actions against the space,
// returning every unknown module.op reference — a typo in a run config
// fails at load with a complete list, not mid-run as an engine error
// the persona reads as a failed turn.
func (a *ActionSpace) ValidateScript(cfg *Config) error {
	var errs []string
	for i := range cfg.Personas {
		p := &cfg.Personas[i]
		for j, act := range p.Script {
			if act.Module == "" || act.Op == "idle" {
				continue
			}
			if !a.Has(act.Module, act.Op) {
				errs = append(errs, fmt.Sprintf("persona %q script[%d]: unknown op %s.%s", p.Name, j, act.Module, act.Op))
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("hyfsim: %s", joinLines(errs))
	}
	return nil
}

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "; "
		}
		out += l
	}
	return out
}

// moduleRegistered is the registry accessor the harness validates
// against — module.Registered() itself, named here so tests could swap
// it if a narrower manifest ever needed validating.
var moduleRegistered = module.Registered
