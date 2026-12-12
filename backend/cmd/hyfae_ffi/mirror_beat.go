//go:build js

package main

import (
	"context"
	"errors"
	"log"
	"sync/atomic"
	"time"
)

// The mirror's durability beats (the narrow-pipe fix, 2026-12-09): the
// live in-memory database survives process death only through the OPFS
// snapshot, so the engine checkpoints it at every beat the lifecycle
// offers — worker shutdown (engine.go's teardown), the periodic idle
// beat here, and the pagehide/visibilitychange flush the bridge
// forwards as hy_checkpoint (main_js.go's export). Heavy writes
// checkpoint themselves through markDirty's count threshold inside
// mirrorPlane.
//
// Native builds compile this file's API as no-ops (mirror_beat_native.go):
// CheckpointMirror is a nil-plane no-op there, but the beat goroutine
// itself never starts — no timer, no wakeups, no log noise.

// mirrorBeatInterval is the idle beat: frequent enough that a browser
// crash's loss window stays seconds-scale, rare enough that a full OPFS
// copy never competes with real work. 10 s against a measured few-hundred
// ms copy keeps the duty cycle trivial.
const mirrorBeatInterval = 10 * time.Second

var mirrorBeatStop atomic.Value // chan struct{}

// startMirrorBeat begins the periodic checkpoint loop for the booted
// store. Called from InitEngine while it holds lifecycleMu; a prior
// beat (a re-init that found a live engine and tore it down first) is
// already stopped by the teardown.
func startMirrorBeat() {
	if store == nil {
		return
	}
	stop := make(chan struct{})
	mirrorBeatStop.Store(stop)
	go func() {
		ticker := time.NewTicker(mirrorBeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				lifecycleMu.Lock()
				s := store
				lifecycleMu.Unlock()
				if s == nil {
					return
				}
				// The live-schema canary runs BEFORE the due() gate:
				// a store that lost its schema writes nothing, so
				// due() would never fire and the empty-database
				// shape would go unnoticed forever (the 2026-12-11
				// saved-posts/network-map/evaluations "load forever"
				// report). Recovery re-runs the boot sequence and
				// restores the last snapshot; a healthy store costs
				// one sqlite_master read.
				if !s.LiveSchemaHealthy() {
					if err := s.RecoverLiveSchema(context.Background()); err != nil {
						log.Printf("mirror: live schema recovery failed: %v", err)
					}
				}
				// The beat's due() gate keeps an idle store's
				// tick a cheap flag read: a full OPFS copy runs
				// only when writes happened since the last one
				// (or a heavy ingest crossed the count threshold).
				if !s.MirrorDue() {
					continue
				}
				if err := s.CheckpointMirrorIdle(context.Background()); err != nil && !errors.Is(err, context.Canceled) {
					log.Printf("mirror: beat checkpoint failed: %v", err)
				}
			}
		}
	}()
}

// stopMirrorBeat ends the periodic loop. Called from shutdownLocked
// before the store closes, so the beat never races the pool close.
func stopMirrorBeat() {
	if v, ok := mirrorBeatStop.Load().(chan struct{}); ok && v != nil {
		select {
		case <-v:
		default:
			close(v)
		}
	}
}

// hyCheckpoint is the pagehide/visibilitychange door: the worker calls
// it when the page is going away, before its runtime can be killed. The
// store is nil-safe (nothing booted yet), and the checkpoint runs
// synchronously in the caller's goroutine — pagehide gives no second
// chance.
func hyCheckpoint() {
	lifecycleMu.Lock()
	s := store
	lifecycleMu.Unlock()
	if s == nil {
		return
	}
	if err := s.CheckpointMirror(context.Background()); err != nil {
		log.Printf("mirror: pagehide checkpoint failed: %v", err)
	}
}
