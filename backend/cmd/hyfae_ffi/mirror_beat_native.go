//go:build !js

package main

// The native twin of mirror_beat.go: native stores persist through WAL
// directly, so there is no snapshot plane and no beat. The start/stop
// pair keeps engine.go's call sites build-agnostic.

func startMirrorBeat() {}

func stopMirrorBeat() {}

// hyCheckpoint no-ops natively (mirror_beat.go's js twin explains).
func hyCheckpoint() {}
