package hyfsim_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestOversightDoc checks the overseer instruction sheet exists and
// documents every tool the server exposes (ticket 03 acceptance 6).
// The real check is the overseer session itself; this keeps the doc
// from drifting out of sync with the tool set.
func TestOversightDoc(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "cmd", "hyfsim", "oversight.md"))
	if err != nil {
		t.Fatalf("read oversight.md: %v", err)
	}
	doc := string(data)
	for _, tool := range hyfsim.OverseerToolNames {
		if !strings.Contains(doc, tool) {
			t.Errorf("oversight.md does not document tool %q", tool)
		}
	}
	for _, section := range []string{"healthy", "fix"} {
		if !strings.Contains(strings.ToLower(doc), section) {
			t.Errorf("oversight.md lacks guidance about %q", section)
		}
	}
}
