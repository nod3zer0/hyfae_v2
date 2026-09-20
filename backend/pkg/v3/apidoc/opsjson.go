package apidoc

import (
	"encoding/json"
	"sort"
)

// opsManifest is the JSON shape of the operations manifest (ticket 33's
// contract gate): a flat, minimal mapping from module ID to its operation
// names — deliberately NOT the full ModuleDoc tree, because the Dart-side
// conformance test only needs to answer "does this (module, operation)
// pair exist in the registry?" Field-level schemas stay in API.md, where
// humans read them.
type opsManifest map[string][]string

// OpsJSON renders docs as the operations manifest: compact JSON,
// module → sorted operation names, newline-terminated like API.md so the
// same freshness-test shape (compare bytes) covers both artifacts.
func OpsJSON(docs []ModuleDoc) []byte {
	manifest := make(opsManifest, len(docs))
	for _, m := range docs {
		names := make([]string, 0, len(m.Operations))
		for _, op := range m.Operations {
			names = append(names, op.Name)
		}
		// Generate already sorts operations by name; the copy loop above
		// preserves that, so no re-sort is needed — but sorting here
		// keeps this function correct even if handed unsorted docs.
		sort.Strings(names)
		manifest[m.ID] = names
	}
	out, err := json.Marshal(manifest)
	if err != nil {
		// A map[string][]string is always marshalable; reaching this
		// would mean the runtime itself is broken.
		panic("apidoc: ops manifest marshal: " + err.Error())
	}
	return append(out, '\n')
}
