package apidoc_test

import (
	"context"
	"encoding/json"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/apidoc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// zebraModule and appleModule exist only to prove Generate sorts by
// module ID regardless of map iteration order.
type zebraModule struct{}

func (*zebraModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "zebra", New: func() module.Module { return &zebraModule{} }}
}
func (*zebraModule) Operations() []module.Operation {
	return []module.Operation{
		module.Op("z2", func(context.Context, struct{}) (struct{}, error) { return struct{}{}, nil }),
		module.Op("z1", func(context.Context, struct{}) (struct{}, error) { return struct{}{}, nil }),
	}
}

type appleModule struct{}

func (*appleModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "apple", New: func() module.Module { return &appleModule{} }}
}
func (*appleModule) Operations() []module.Operation {
	return []module.Operation{
		module.Op("only", func(context.Context, struct{}) (struct{}, error) { return struct{}{}, nil }),
	}
}

// noHandlerModule implements only the mandatory Module contract.
type noHandlerModule struct{}

func (*noHandlerModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "bare", New: func() module.Module { return &noHandlerModule{} }}
}

// rawForwardingModule mimics pkg/v3/modules/swarm's own pattern: it
// builds module.Operation literals directly rather than via module.Op,
// because the service it forwards to already speaks untyped
// json.RawMessage on both sides. Its ReqType/RespType are therefore nil.
type rawForwardingModule struct{}

func (*rawForwardingModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "raw", New: func() module.Module { return &rawForwardingModule{} }}
}
func (*rawForwardingModule) Operations() []module.Operation {
	return []module.Operation{
		{Name: "forward", Invoke: func(context.Context, json.RawMessage) (json.RawMessage, error) { return nil, nil }},
	}
}

type fieldsReq struct {
	Title   string `json:"title"`
	Untaggd string
	Hidden  string `json:"-"`
	Renamed string `json:"renamed,omitempty"`
}

type fieldsResp struct {
	Items []string          `json:"items"`
	Meta  map[string]string `json:"meta"`
}

type fieldsModule struct{}

func (*fieldsModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "fields", New: func() module.Module { return &fieldsModule{} }}
}
func (*fieldsModule) Operations() []module.Operation {
	return []module.Operation{
		module.Op("do", func(context.Context, fieldsReq) (fieldsResp, error) { return fieldsResp{}, nil }),
	}
}

func TestGenerate_SortsModulesByIDAndOperationsByName(t *testing.T) {
	infos := map[string]module.ModuleInfo{
		"zebra": (&zebraModule{}).HyfaeModule(),
		"apple": (&appleModule{}).HyfaeModule(),
	}

	docs := apidoc.Generate(infos)

	if len(docs) != 2 || docs[0].ID != "apple" || docs[1].ID != "zebra" {
		t.Fatalf("Generate module order = %+v, want [apple zebra]", docs)
	}
	zebra := docs[1]
	if len(zebra.Operations) != 2 || zebra.Operations[0].Name != "z1" || zebra.Operations[1].Name != "z2" {
		t.Fatalf("zebra operations = %+v, want [z1 z2] sorted", zebra.Operations)
	}
}

func TestGenerate_ModuleWithNoHandlerGetsEmptyOperations(t *testing.T) {
	infos := map[string]module.ModuleInfo{
		"bare": (&noHandlerModule{}).HyfaeModule(),
	}

	docs := apidoc.Generate(infos)

	if len(docs) != 1 || docs[0].ID != "bare" {
		t.Fatalf("Generate = %+v, want the bare module included", docs)
	}
	if len(docs[0].Operations) != 0 {
		t.Fatalf("bare.Operations = %+v, want empty (it implements no Handler)", docs[0].Operations)
	}
}

func TestGenerate_ReflectsFieldNamesAndTypesFromRequestAndResponse(t *testing.T) {
	infos := map[string]module.ModuleInfo{
		"fields": (&fieldsModule{}).HyfaeModule(),
	}

	docs := apidoc.Generate(infos)
	if len(docs) != 1 || len(docs[0].Operations) != 1 {
		t.Fatalf("Generate = %+v, want exactly one module with one operation", docs)
	}
	op := docs[0].Operations[0]

	req := fieldNames(op.Request)
	if !contains(req, "title") || !contains(req, "Untaggd") || !contains(req, "renamed") {
		t.Fatalf("Request fields = %+v, want title/Untaggd/renamed present", op.Request)
	}
	if contains(req, "Hidden") || contains(req, "-") {
		t.Fatalf("Request fields = %+v, want the json:\"-\" field excluded entirely", op.Request)
	}

	resp := fieldNames(op.Response)
	if !contains(resp, "items") || !contains(resp, "meta") {
		t.Fatalf("Response fields = %+v, want items/meta present", op.Response)
	}
	for _, f := range op.Response {
		if f.Name == "items" && f.Type != "[]string" {
			t.Fatalf("items type = %q, want []string", f.Type)
		}
		if f.Name == "meta" && f.Type != "map[string]string" {
			t.Fatalf("meta type = %q, want map[string]string", f.Type)
		}
	}
}

func TestGenerate_MarksRawForwardingOperationsAsUnknownRatherThanEmpty(t *testing.T) {
	infos := map[string]module.ModuleInfo{
		"raw": (&rawForwardingModule{}).HyfaeModule(),
	}

	docs := apidoc.Generate(infos)
	if len(docs) != 1 || len(docs[0].Operations) != 1 {
		t.Fatalf("Generate = %+v, want exactly one module with one operation", docs)
	}
	op := docs[0].Operations[0]

	if !op.RequestUnknown || !op.ResponseUnknown {
		t.Fatalf("operation built from a raw module.Operation literal (no module.Op) = %+v, want both Request/ResponseUnknown true", op)
	}
	if op.Request != nil || op.Response != nil {
		t.Fatalf("operation = %+v, want nil field lists (there is nothing to reflect over)", op)
	}
}

func fieldNames(fields []apidoc.FieldDoc) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = f.Name
	}
	return out
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
