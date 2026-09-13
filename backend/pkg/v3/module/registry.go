package module

import (
	"fmt"
	"sync"
)

var (
	registryMu sync.Mutex
	registry   = map[string]ModuleInfo{}
)

// Register adds a module to the pure catalogue. It performs no
// instantiation and no wiring — only a name gets reserved. Register
// panics on an empty ID, a nil constructor, or a duplicate ID, since all
// three indicate a programming error that should be caught at process
// startup, not handled at runtime.
func Register(m Module) {
	info := m.HyfaeModule()
	if info.ID == "" {
		panic("module: registered module has empty ID")
	}
	if info.New == nil {
		panic(fmt.Sprintf("module: %q registered with a nil constructor", info.ID))
	}

	registryMu.Lock()
	defer registryMu.Unlock()
	if _, exists := registry[info.ID]; exists {
		panic(fmt.Sprintf("module: duplicate registration for %q", info.ID))
	}
	registry[info.ID] = info
}

// Registered returns a copy of the catalogue built so far — every module
// registered via Register, typically triggered by the manifest's blank
// imports at process startup.
func Registered() map[string]ModuleInfo {
	registryMu.Lock()
	defer registryMu.Unlock()
	out := make(map[string]ModuleInfo, len(registry))
	for k, v := range registry {
		out[k] = v
	}
	return out
}
