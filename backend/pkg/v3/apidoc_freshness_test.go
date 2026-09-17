package v3_test

import (
	"os"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/apidoc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

// TestAPIDoc_IsUpToDate guards against exactly the failure ADR 0020
// names as API.md's reason for existing: the doc drifting from what the
// module registry actually dispatches. If this fails, regenerate via
// `go run ./cmd/apidocgen -out pkg/v3/API.md` and commit the result.
func TestAPIDoc_IsUpToDate(t *testing.T) {
	want := apidoc.Markdown(apidoc.Generate(module.Registered()))

	got, err := os.ReadFile("API.md")
	if err != nil {
		t.Fatalf("read API.md: %v", err)
	}
	if string(got) != want {
		t.Fatal("pkg/v3/API.md is out of date with the module registry — regenerate via `go run ./cmd/apidocgen -out pkg/v3/API.md` and commit the result")
	}
}
