package sql

// The foreground-wait gate option (the name-save freeze fix,
// 2026-12-10): the composition root hands the store the engine's
// front-of-queue predicate (cmd/hyfae_ffi's foregroundOps), and the
// js tier's mirror checkpoint consults it before it takes the pool's
// single connection. Native builds never checkpoint (WAL is the
// durability story), so the gate only matters on js — but the option
// itself is tier-neutral and carries no build tag, so NewStore's
// signature stays one shape everywhere.

// waitGate carries the option's predicate across NewStore's mirror
// branch into the plane: StoreOption applies to *SQLStore, but the
// mirrored path builds the plane BEFORE any store exists, so the
// option parks the predicate here for newMirroredStore to pick up.
// Single-boot by construction (the worker terminates a failed boot),
// and the value is write-once at composition time — a plain var with
// a set-then-read shape is exact enough.
var waitGate func() bool

// WithForegroundWaitGate wires the foreground predicate the mirror
// checkpoint stands down for. The predicate answers "a foreground
// engine op is in flight" — the js mirror's copy holds the pool's
// single connection for its whole duration, so starting one while a
// UI op waits would sit on the connection across that op's entire
// retry budget. See mirror_js.go's checkpoint for the consumer.
func WithForegroundWaitGate(waiting func() bool) StoreOption {
	return func(s *SQLStore) {
		waitGate = waiting
	}
}
