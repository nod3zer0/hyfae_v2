package router

import (
	"encoding/json"
	"fmt"
	"log"
)

// Module represents any feature/plugin that can handle FFI requests.
// This allows third-party developers to write their own Modules and register
// them without modifying the core EngineRouter.
type Module interface {
	Handle(operation string, payload json.RawMessage) (json.RawMessage, error)
}

// EngineRouter maintains a registry of dynamic modules.
type EngineRouter struct {
	modules map[string]Module
}

func NewEngineRouter() *EngineRouter {
	return &EngineRouter{
		modules: make(map[string]Module),
	}
}

// Register adds a new module to the router.
// If a module with the same name already exists, it will panic to prevent silent overwrites.
func (r *EngineRouter) Register(name string, m Module) {
	if _, exists := r.modules[name]; exists {
		log.Fatalf("Module '%s' is already registered", name)
	}
	r.modules[name] = m
	log.Printf("Registered module: %s\n", name)
}

// Handle routes the incoming request to the dynamically registered module.
func (r *EngineRouter) Handle(moduleName string, operation string, payload json.RawMessage) (json.RawMessage, error) {
	module, exists := r.modules[moduleName]
	if !exists {
		return nil, fmt.Errorf("unknown module: %s", moduleName)
	}
	
	return module.Handle(operation, payload)
}
