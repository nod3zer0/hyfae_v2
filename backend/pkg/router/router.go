package router

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
)

// Module represents any feature/plugin that can handle FFI requests.
// This allows third-party developers to write their own Modules and register
// them without modifying the core EngineRouter.
type Module interface {
	Handle(operation string, payload json.RawMessage) (json.RawMessage, error)
}

// EngineRouter maintains a registry of dynamic modules.
type EngineRouter struct {
	mu      sync.RWMutex
	modules map[string]Module
}

func NewEngineRouter() *EngineRouter {
	return &EngineRouter{
		modules: make(map[string]Module),
	}
}

// Register adds a module under name. It returns an error (rather than crashing
// the process) if the name is already taken, so a misbehaving or duplicate
// module can't take the whole engine down.
func (r *EngineRouter) Register(name string, m Module) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.modules[name]; exists {
		return fmt.Errorf("module %q already registered", name)
	}
	r.modules[name] = m
	log.Printf("Registered module: %s\n", name)
	return nil
}

func (r *EngineRouter) Handle(moduleName string, operation string, payload json.RawMessage) (json.RawMessage, error) {
	r.mu.RLock()
	module, exists := r.modules[moduleName]
	r.mu.RUnlock()
	if !exists {
		return nil, fmt.Errorf("unknown module: %s", moduleName)
	}
	return module.Handle(operation, payload)
}
