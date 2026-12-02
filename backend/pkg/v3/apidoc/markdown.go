package apidoc

import (
	"fmt"
	"strings"
)

// Markdown renders docs as a single Markdown document: one section per
// module, one subsection per operation, a field table for each
// operation's request and response.
func Markdown(docs []ModuleDoc) string {
	var b strings.Builder
	b.WriteString("# Hyfae v3 API\n\n")
	b.WriteString("Generated from the module registry — do not hand-edit; regenerate instead (see cmd/apidocgen).\n\n")
	b.WriteString("Scope note: this lists the statically-registered modules. The composition root's host modules (`relayhost`, `suggesthost`, `net`) are registered at boot in cmd/hyfae_ffi and documented there, not here.\n\n")
	for _, m := range docs {
		fmt.Fprintf(&b, "## %s\n\n", m.ID)
		if len(m.Operations) == 0 {
			b.WriteString("_No operations._\n\n")
			continue
		}
		for _, op := range m.Operations {
			fmt.Fprintf(&b, "### %s.%s\n\n", m.ID, op.Name)
			writeFieldTable(&b, "Request", op.Request, op.RequestUnknown)
			writeFieldTable(&b, "Response", op.Response, op.ResponseUnknown)
		}
	}
	return b.String()
}

func writeFieldTable(b *strings.Builder, heading string, fields []FieldDoc, unknown bool) {
	fmt.Fprintf(b, "**%s**\n\n", heading)
	switch {
	case unknown:
		b.WriteString("_Unknown — this operation was not built via module.Op, so no request/response type exists to document (e.g. it forwards to a pre-existing service's own untyped dispatch)._\n\n")
	case len(fields) == 0:
		b.WriteString("_None._\n\n")
	default:
		b.WriteString("| Field | Type |\n|---|---|\n")
		for _, f := range fields {
			fmt.Fprintf(b, "| `%s` | `%s` |\n", f.Name, f.Type)
		}
		b.WriteString("\n")
	}
}
