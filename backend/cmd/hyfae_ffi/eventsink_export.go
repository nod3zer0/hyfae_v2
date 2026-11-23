package main

// SetEventSink installs the function every serialized engine event
// (results, acks, feed events, notifications) is handed to. The c-shared
// build's main.go wires the FFI channel here; out-of-process drivers
// (the relay-run harness) wire their own collector. Call before
// InitEngine.
func SetEventSink(fn func([]byte)) {
	eventSink = fn
}
