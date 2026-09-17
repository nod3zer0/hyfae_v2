package apidoc_test

import (
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/apidoc"
)

func TestMarkdown_RendersEachModuleAndOperationAsASection(t *testing.T) {
	docs := []apidoc.ModuleDoc{
		{
			ID: "bazaar",
			Operations: []apidoc.OperationDoc{
				{
					Name:     "items.list",
					Request:  nil,
					Response: []apidoc.FieldDoc{{Name: "items", Type: "[]bazaar.Item"}},
				},
			},
		},
	}

	out := apidoc.Markdown(docs)

	if !strings.Contains(out, "## bazaar") {
		t.Fatalf("Markdown output missing module heading: %s", out)
	}
	if !strings.Contains(out, "### bazaar.items.list") {
		t.Fatalf("Markdown output missing operation heading: %s", out)
	}
	if !strings.Contains(out, "`items`") || !strings.Contains(out, "`[]bazaar.Item`") {
		t.Fatalf("Markdown output missing response field row: %s", out)
	}
}

func TestMarkdown_RendersAModuleWithNoOperations(t *testing.T) {
	docs := []apidoc.ModuleDoc{{ID: "bare", Operations: nil}}

	out := apidoc.Markdown(docs)

	if !strings.Contains(out, "## bare") {
		t.Fatalf("Markdown output missing module heading: %s", out)
	}
	if !strings.Contains(out, "No operations") {
		t.Fatalf("Markdown output should note bare has no operations: %s", out)
	}
}

func TestMarkdown_RendersAnOperationWithNoRequestFields(t *testing.T) {
	docs := []apidoc.ModuleDoc{
		{
			ID: "bazaar",
			Operations: []apidoc.OperationDoc{
				{Name: "items.list", Request: nil, Response: []apidoc.FieldDoc{{Name: "items", Type: "[]string"}}},
			},
		},
	}

	out := apidoc.Markdown(docs)

	if !strings.Contains(out, "None") {
		t.Fatalf("Markdown output should note an empty request: %s", out)
	}
}

func TestMarkdown_DistinguishesUnknownFromGenuinelyEmpty(t *testing.T) {
	docs := []apidoc.ModuleDoc{
		{
			ID: "swarm",
			Operations: []apidoc.OperationDoc{
				{Name: "peers.list", RequestUnknown: true, ResponseUnknown: true},
			},
		},
	}

	out := apidoc.Markdown(docs)

	if !strings.Contains(out, "Unknown") {
		t.Fatalf("Markdown output should flag an unknown (not-via-module.Op) shape as such, not render it identically to a genuinely empty one: %s", out)
	}
	if strings.Contains(out, "_None._") {
		t.Fatalf("Markdown output rendered an unknown shape as \"None\" (genuinely empty), which is misleading: %s", out)
	}
}
