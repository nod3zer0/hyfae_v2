//go:build js && wasm

package rtc

// VNetHook's native twin: the js build has no SettingEngine and no
// vnet — the browser owns ICE — so the hook type is a plain func the
// config can carry without consequence (engine_js.go never reads it).
type VNetHook func() error
