package v3_test

import (
	"os"
	"sort"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/apidoc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

// TestUnusedOps_FrontendNeverWires is ticket 33's companion to the Dart
// conformance test: the other half of the drift picture. The Dart gate
// fails on frontend pairs the registry doesn't know; this one surfaces
// registry ops the frontend never wires — warnings, never failures,
// because a headless/API surface (wiki.feed, bazaar.items.create) is a
// legitimate thing for the backend to expose without a UI. But the list
// is how "backend built, UI never wired" becomes visible again, which is
// exactly how post/rating sat unreachable through tickets 18 and 08 while
// both suites stayed green.
//
// It reads the same committed manifest the Dart test does
// (frontend/BACKEND_API.json — which records what the *engine* exposes;
// the frontend's declared usage lives in backend_endpoints.dart's
// moduleOps map). Parsing the Dart map from Go would couple the backend
// test to Dart syntax, so the frontend-declared set is instead snapshotted
// here via that same JSON contract file — see FrontendOpsFile below.
func TestUnusedOps_FrontendNeverWires(t *testing.T) {
	backendOps := apidoc.Generate(module.Registered())

	frontendDeclared, err := loadFrontendDeclaredOps("../../../frontend/lib/src/core/contracts/backend_endpoints.dart")
	if err != nil {
		t.Skipf("frontend endpoints file unreadable (running without the full repo?): %v", err)
	}

	var unused []string
	for _, m := range backendOps {
		declared, moduleKnown := frontendDeclared[m.ID]
		for _, op := range m.Operations {
			if moduleKnown && declared[op.Name] {
				continue
			}
			unused = append(unused, m.ID+"."+op.Name)
		}
	}
	sort.Strings(unused)

	if len(unused) > 0 {
		t.Logf("WARNING: %d v3 op(s) with no frontend caller (headless/API surfaces are fine; this list exists so 'backend built, UI never wired' stays visible):", len(unused))
		for _, op := range unused {
			t.Logf("  %s", op)
		}
	} else {
		t.Log("every registered v3 op has a frontend caller")
	}
}

// loadFrontendDeclaredOps extracts BackendEndpoints.moduleOps from the
// Dart source: module lines of the `static const Map<String, List<String>>
// moduleOps = {` block plus the constant each op entry references. The
// map's keys are constant references too (postModule etc.), so the same
// scan resolves them from the constants declared earlier in the file.
func loadFrontendDeclaredOps(path string) (map[string]map[string]bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	src := string(raw)

	// Constants: name -> value, from the simple single-line declarations.
	constants := map[string]string{}
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		const varDecl = "static const String "
		if !strings.HasPrefix(trimmed, varDecl) {
			continue
		}
		body := strings.TrimPrefix(trimmed, varDecl)
		eq := strings.Index(body, "=")
		if eq < 0 {
			continue
		}
		name := strings.TrimSpace(body[:eq])
		value := strings.TrimSpace(body[eq+1:])
		value = strings.Trim(value, "=;")
		value = strings.TrimSpace(value)
		value = strings.Trim(value, "'\"")
		if name != "" && value != "" {
			constants[name] = value
		}
	}

	out := map[string]map[string]bool{}
	lines := strings.Split(src, "\n")
	inMap := false
	currentModule := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "static const Map<String, List<String>> moduleOps") {
			inMap = true
			continue
		}
		if !inMap {
			continue
		}
		if strings.HasPrefix(trimmed, "};") {
			break
		}
		// moduleKey: [opConst, opConst, ...],
		if idx := strings.Index(trimmed, ": ["); idx > 0 {
			key := strings.TrimSpace(strings.TrimSuffix(trimmed[:idx], ":"))
			module := constants[key]
			if module == "" {
				module = key // a literal string key, not a constant reference
			}
			currentModule = module
			out[currentModule] = map[string]bool{}
			trimmed = trimmed[idx+len(": ["):]
		}
		if currentModule == "" {
			continue
		}
		for _, field := range strings.Split(trimmed, ",") {
			field = strings.TrimSpace(field)
			field = strings.Trim(field, "],")
			if field == "" || strings.Contains(field, ": [") {
				continue
			}
			op, ok := constants[field]
			if !ok {
				op = strings.Trim(field, "'\"")
			}
			out[currentModule][op] = true
		}
	}
	return out, nil
}
