package module_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

type fakeModule struct {
	id string
}

func (f fakeModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  f.id,
		New: func() module.Module { return fakeModule{id: f.id} },
	}
}

func TestRegister_AddsToCatalogue(t *testing.T) {
	module.Register(fakeModule{id: "registry-test-a"})

	got := module.Registered()
	info, ok := got["registry-test-a"]
	if !ok {
		t.Fatal("registered module not present in catalogue")
	}
	if info.New == nil {
		t.Fatal("catalogue entry has a nil constructor")
	}
	if inst := info.New(); inst == nil {
		t.Fatal("constructor produced a nil module")
	}
}

func TestRegister_DuplicateIDPanics(t *testing.T) {
	module.Register(fakeModule{id: "registry-test-b"})

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected Register to panic on duplicate ID")
		}
	}()
	module.Register(fakeModule{id: "registry-test-b"})
}

func TestRegister_NilConstructorPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected Register to panic on a nil constructor")
		}
	}()
	module.Register(nilCtorModule{})
}

type nilCtorModule struct{}

func (nilCtorModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "registry-test-nil-ctor", New: nil}
}

func TestRegister_EmptyIDPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected Register to panic on an empty ID")
		}
	}()
	module.Register(fakeModule{id: ""})
}

func TestRegistered_ReturnsACopyNotTheLiveMap(t *testing.T) {
	module.Register(fakeModule{id: "registry-test-c"})

	got := module.Registered()
	delete(got, "registry-test-c")

	stillThere := module.Registered()
	if _, ok := stillThere["registry-test-c"]; !ok {
		t.Fatal("mutating the returned map affected the registry itself")
	}
}
