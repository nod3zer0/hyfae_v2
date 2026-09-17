// Package apidoc generates human-readable API documentation from the
// module registry (ticket 17): the schema it produces is derived from
// the same Operation.ReqType/RespType every module already builds via
// module.Op, so it can never silently drift from what the engine
// actually dispatches — the exact failure ADR 0020 names as the reason
// this exists (a UI control once claimed behavior the code never
// implemented).
//
// Nested struct fields (e.g. comment.CreateResponse's own Comment
// network.Note) are documented one level deep only — the field's Go type
// name is shown as a leaf (e.g. "network.Note"), not recursively expanded
// into its own fields. Deeper expansion is a reasonable future
// enhancement, not attempted here to avoid the added complexity of
// cycle detection for self- or mutually-referential types before any
// consumer of this documentation has actually needed it.
package apidoc

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// ModuleDoc documents one module's operations.
type ModuleDoc struct {
	ID         string
	Operations []OperationDoc
}

// OperationDoc documents one operation's request/response shape.
type OperationDoc struct {
	Name    string
	Request []FieldDoc
	// RequestUnknown is true when the operation's own ReqType is nil —
	// it was built as a raw module.Operation literal rather than via
	// module.Op, so no type information exists to reflect over at all
	// (e.g. a module forwarding a pre-existing service's own untyped
	// json.RawMessage dispatch, such as pkg/v3/modules/swarm's). This is
	// distinct from a genuinely empty request: module.Op always attaches
	// a real (possibly zero-field) struct type, so Request being empty
	// with RequestUnknown false means the operation truly takes no
	// input, not that this tooling simply couldn't see it.
	RequestUnknown bool
	Response       []FieldDoc
	// ResponseUnknown is RequestUnknown's response-side counterpart.
	ResponseUnknown bool
}

// FieldDoc documents one JSON field of a request or response type.
type FieldDoc struct {
	// Name is the wire field name: the struct field's json tag name, or
	// the Go field name itself if untagged.
	Name string
	// Type is a short, human-readable rendering of the field's Go type
	// (e.g. "string", "[]string", "map[string]string").
	Type string
}

// Generate builds documentation for every module in infos, sorted by
// module ID then operation name for stable, diff-friendly output. A
// module that doesn't implement module.Handler (nothing to dispatch to)
// is included with an empty Operations list rather than silently
// omitted, so the doc always accounts for every registered module.
func Generate(infos map[string]module.ModuleInfo) []ModuleDoc {
	ids := make([]string, 0, len(infos))
	for id := range infos {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	docs := make([]ModuleDoc, 0, len(ids))
	for _, id := range ids {
		info := infos[id]
		doc := ModuleDoc{ID: id}
		if h, ok := info.New().(module.Handler); ok {
			ops := h.Operations()
			opDocs := make([]OperationDoc, 0, len(ops))
			for _, op := range ops {
				opDocs = append(opDocs, OperationDoc{
					Name:            op.Name,
					Request:         fieldsOf(op.ReqType),
					RequestUnknown:  op.ReqType == nil,
					Response:        fieldsOf(op.RespType),
					ResponseUnknown: op.RespType == nil,
				})
			}
			sort.Slice(opDocs, func(i, j int) bool { return opDocs[i].Name < opDocs[j].Name })
			doc.Operations = opDocs
		}
		docs = append(docs, doc)
	}
	return docs
}

// fieldsOf reflects over t's exported fields, using each one's json tag
// for the wire name (falling back to the Go field name if untagged, and
// omitting a field tagged json:"-" entirely, matching encoding/json's
// own rules). t may be nil or non-struct (e.g. an operation with no
// meaningful request, declared as struct{}), in which case fieldsOf
// returns nil.
func fieldsOf(t reflect.Type) []FieldDoc {
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	var fields []FieldDoc
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := f.Name
		if tag, ok := f.Tag.Lookup("json"); ok {
			tagName, _, _ := strings.Cut(tag, ",")
			if tagName == "-" {
				continue
			}
			if tagName != "" {
				name = tagName
			}
		}
		fields = append(fields, FieldDoc{Name: name, Type: typeName(f.Type)})
	}
	return fields
}

// typeName renders t as a short, human-readable type description,
// unwrapping pointers (an optional field's presence, not its shape, is
// what a pointer signals here) and recursing into slice/map element
// types.
func typeName(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Ptr:
		return typeName(t.Elem())
	case reflect.Slice:
		return "[]" + typeName(t.Elem())
	case reflect.Map:
		return fmt.Sprintf("map[%s]%s", typeName(t.Key()), typeName(t.Elem()))
	default:
		return t.String()
	}
}
