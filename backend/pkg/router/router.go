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

func (r *EngineRouter) Register(name string, m Module) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.modules[name]; exists {
		log.Fatalf("Module '%s' is already registered", name)
	}
	r.modules[name] = m
	log.Printf("Registered module: %s\n", name)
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
