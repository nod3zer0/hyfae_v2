//go:build js

// Package sql's js-side mirror plane (the narrow-pipe fix, 2026-12-09):
// on the browser tier the OPFS VFS is single-connection by construction
// (locking_mode EXCLUSIVE, no shared memory), so every op — a tag pin, a
// feed read, an ingest write — queues behind whoever holds the one
// pooled connection, and an ingest burst can starve a foreground op past
// its whole deadline (the live "everything times out" storm).
//
// This file gives the js tier the shape the native tier gets from WAL:
// the LIVE database is a per-process in-memory SQLite (:memory:), where
// every op runs instantly with zero contention, and OPFS holds a SNAPSHOT
// of it that is:
//
//   - RESTORED at open (ncruces Restore, a whole-file copy the in-memory
//     db replays from), so a refresh or reboot finds the last persisted
//     state;
//   - CHECKPOINTED to OPFS at every durability beat: pagehide /
//     visibilitychange (the page is going away — flush now), a periodic
//     idle beat, engine shutdown, and after any large write batch (the
//     ingest checkpoints by count so a hard kill loses bounded work).
//
// The durability contract is therefore "checkpoint window", not
// commit-instant: a hard kill (tab force-closed mid-write, browser
// crash) loses at most what accrued since the last checkpoint. The
// mirror's own journal never rides SQLite's WAL — the snapshot copy is
// the journal — so the loss window is the checkpoint cadence, and the
// app's standing doctrine already holds the phrase as the real
// guarantee (hyfae_bridge's persistent-storage banner: Chrome may evict
// local data under disk pressure regardless).
//
// Build discipline: this plane is js-only. The native tier keeps WAL
// multi-connection (poolwidth_native.go) and never imports this file;
// NewStore's signature is build-agnostic, and the mirror activates
// through the DSN the js DSN mapper produces (dsn_mirror.go), so no
// caller changes and no native behavior shifts.
package sql

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"time"

	// No driver import here: driver_js.go's blank pair already registers
	// both the "sqlite3" driver and the "opfs" VFS in this package's
	// graph, and importing the ncruces driver again is a duplicate
	// registration panic. nsqlite3 is aliased from the same package the
	// blank import pulls, so driver.Open with hooks needs no new edge.
	sqlite3 "github.com/ncruces/go-sqlite3"
	nsqlite3 "github.com/ncruces/go-sqlite3/driver"
)

// mirrorSnapshotName is the OPFS filename the snapshot lives in: a
// sibling of the live DSN's database name, never the same file — the
// OPFS file the old OPFS-backed store wrote stays untouched until the
// first checkpoint succeeds, and a mirror boot that finds no snapshot
// yet (first run, or a checkpoint that never landed) starts empty
// rather than failing.
//
// The name rides the DSN's own database name ("file:hyfae_v3-<p8>.db?
// vfs=opfs" → "hyfae_v3-<p8>.db-mirror"), so two accounts still map to
// two snapshots and the worker's handle map keys stay bare names.
func mirrorSnapshotName(dsn string) (string, error) {
	uri := dsn
	if i := strings.Index(uri, "?"); i >= 0 {
		uri = uri[:i]
	}
	uri = strings.TrimPrefix(uri, "file:")
	uri = strings.TrimSuffix(uri, "-journal")
	uri = strings.TrimSuffix(uri, "-wal")
	if uri == "" || uri == ":memory:" {
		return "", fmt.Errorf("mirror: DSN names no OPFS database: %q", dsn)
	}
	return uri + "-mirror", nil
}

// mirrorPlane is the per-store durability half of the mirror: the OPFS
// snapshot file's name, the dirty flag its checkpoint tests, and the
// one mutex serializing checkpoints against each other. The live
// database itself is the pool NewStore built; this type never touches
// its queries.
type mirrorPlane struct {
	name string

	mu            sync.Mutex
	dirty         bool
	checkpointing bool
	opsSinceCp    int64

	// foregroundWait is the engine's front-of-queue gate (the
	// name-save freeze fix, 2026-12-10): non-nil on the js tier's
	// composition root, it returns true while a foreground engine op
	// is in flight. A checkpoint consults it before and between its
	// copy's waits and stands down for those windows — the copy holds
	// the pool's single connection for its whole duration, and the
	// beat that starts it runs behind no yield mechanism (it is not
	// an ingest loop), so an unqualified beat could sit on the
	// connection across a foreground op's entire retry budget (the
	// live shape: the reader waits on the name screen, the boot
	// burst dirties the mirror, the 10 s beat starts a copy, and
	// profile.set timed out three times into it).
	foregroundWait func() bool
}

// mirrorCheckpointEvery is the write count that forces a checkpoint even
// without a lifecycle beat: the ingest storm's bounded-loss window. One
// full OPFS copy of a v3 store runs in the hundreds of milliseconds at
// realistic sizes (the whole database is a few MB), so this cadence adds
// seconds across a 1432-event backfill while bounding a hard kill's loss
// to those writes.
const mirrorCheckpointEvery = 500

// newMirrorPlane derives the snapshot plane from the OPFS DSN the js
// mapper produced. A DSN that names no OPFS database is a programming
// error at this tier (the worker always passes vfs=opfs); the error
// propagates so the boot fails loudly rather than silently losing
// persistence.
func newMirrorPlane(dsn string) (*mirrorPlane, error) {
	name, err := mirrorSnapshotName(dsn)
	if err != nil {
		return nil, err
	}
	return &mirrorPlane{name: name}, nil
}

// markDirty records that live-database writes happened since the last
// checkpoint. Called from the commit hook the pool's one connection
// carries; advisory only — a lost race just defers a checkpoint to the
// next beat.
func (m *mirrorPlane) markDirty() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.dirty = true
	m.opsSinceCp++
	m.mu.Unlock()
}

// due reports whether a checkpoint is owed: anything written since the
// last one, or the write-count threshold regardless (the dirty flag can
// lag under races, but a heavy ingest must not ride past its window).
func (m *mirrorPlane) due() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dirty || m.opsSinceCp >= mirrorCheckpointEvery
}

// checkpoint copies the live database into the OPFS snapshot file via
// ncruces' online backup (a whole-file copy that opens the destination
// through the same "opfs" VFS the worker registered). Serialized
// against itself; re-entrant calls while one is running coalesce (the
// second returns and lets the first's result stand — the beat and the
// shutdown path racing here must not queue two full copies).
//
// The copy runs against the pool's one connection through db.Conn: the
// mirror's pool is always single-connection (poolwidth_js), so the Conn
// obtained is the live database's only connection and the backup sees a
// transactionally consistent snapshot of it (SQLite's online backup
// reads through the connection's own read transaction).
func (m *mirrorPlane) checkpoint(ctx context.Context, pool *sql.DB, interruptible bool) error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	if m.checkpointing {
		m.mu.Unlock()
		return nil
	}
	m.checkpointing = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.checkpointing = false
		m.mu.Unlock()
	}()

	// The stepped copy's connection discipline: the copy holds the
	// pool's single connection for its whole duration — stepping bounds
	// each synchronous wasm call so the EVENT LOOP keeps turning
	// (requests enter, timers fire, the drain runs), and the breath
	// between steps keeps the loop live, but the connection itself
	// cannot be released mid-copy: the ncruces backup handle carries
	// the source connection's raw state (no mutex on that side), so
	// foreground Execs landing on the same underlying connection during
	// the copy would corrupt the copy and the pool state both. The
	// failure form stays the ctx deadline's "abort, retry next beat".
	// The copy's bound is the page count: tens of steps, sub-second at
	// realistic sizes — the deadline never waits a full ladder.
	//
	// The stand-down is BOUNDED (mirrorForegroundBound): the home
	// feed's refresh loop re-fires every couple of seconds, and an
	// unbounded wait let the beat starve behind that stream — every
	// tick saw an op in flight, the copy never started, and every
	// session write after the first beat sat uncheckpointed until a
	// reload dropped it (the 01:2x live run: joins confirmed in the
	// UI, gone after reload, mirror file untouched for 34 minutes).
	// After the bound the copy runs anyway: a bounded fight beats an
	// uncheckpointed store.
	if m.foregroundWait != nil {
		deadline := time.Now().Add(mirrorForegroundBound)
		for m.foregroundWait() {
			if time.Now().After(deadline) {
				break
			}
			// Gosched before the sleep: on the wasm runtime the
			// scheduler only advances through the event loop, and a
			// bare sleep between two parked goroutines can starve the
			// releaser — an explicit yield each round keeps the loop
			// live.
			runtime.Gosched()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
	}

	conn, err := pool.Conn(ctx)
	if err != nil {
		return fmt.Errorf("mirror: acquire connection: %w", err)
	}
	defer conn.Close() // returns the connection to the pool

	// Only the periodic idle beat is interruptible. Pagehide and shutdown use
	// CheckpointMirror directly and still finish their durability flush. The
	// watcher starts here, after the pre-acquisition gate, so its grace window
	// measures connection-holding copy time rather than time spent waiting.
	copyCtx := ctx
	cancel := func() {}
	if interruptible && m.foregroundWait != nil {
		copyCtx, cancel = context.WithCancel(ctx)
		go m.cancelCheckpointOnForeground(copyCtx, cancel, mirrorCheckpointCopyGrace)
	}
	defer cancel()

	err = conn.Raw(func(driverConn any) error {
		nc, ok := driverConn.(nsqlite3.Conn)
		if !ok {
			return fmt.Errorf("mirror: connection is not the ncruces driver")
		}
		b, err := nc.Raw().BackupInit("main", "file:"+m.name+"?vfs=opfs")
		if err != nil {
			return err
		}
		return driveBackupSteps(copyCtx, b)
	})
	if err != nil {
		// A failed checkpoint leaves the last good snapshot standing —
		// Backup either completes the whole copy or the destination's
		// previous content survives (SQLite's backup API writes into a
		// fresh transaction on the destination). The next beat retries.
		return fmt.Errorf("mirror: checkpoint %s: %w", m.name, err)
	}
	m.mu.Lock()
	m.dirty = false
	m.opsSinceCp = 0
	m.mu.Unlock()
	return nil
}

// mirrorBackupBreath is the event-loop pause between backup steps. Long
// enough that queued worker messages (a UI request, a socket event) are
// dispatched while the copy runs; short enough that a several-MB store
// keeps its copy sub-second overall.
const mirrorBackupBreath = 15 * time.Millisecond

// mirrorForegroundBound caps the checkpoint's foreground stand-down:
// past it the copy runs even if an op is mid-flight (the feed loop's
// re-fires would otherwise starve the beat forever — see
// checkpoint's comment).
const mirrorForegroundBound = 2 * time.Second

const mirrorForegroundPoll = 25 * time.Millisecond

// mirrorCheckpointCopyGrace bounds how long an idle copy may keep the sole
// connection after a foreground request arrives. The pre-acquisition durability
// gate remains mirrorForegroundBound; this is only the in-flight UI stall cap.
const mirrorCheckpointCopyGrace = 250 * time.Millisecond

// cancelCheckpointOnForeground aborts an idle copy that has already held the
// connection for grace when foreground work arrives. driveBackupSteps observes
// the cancellation between steps and closes the backup; checkpoint leaves the
// plane dirty so the next beat retries. An idle copy may run past grace.
func (m *mirrorPlane) cancelCheckpointOnForeground(ctx context.Context, cancel context.CancelFunc, grace time.Duration) {
	started := time.Now()
	ticker := time.NewTicker(mirrorForegroundPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if time.Since(started) < grace {
				continue
			}
			if m.foregroundWait != nil && m.foregroundWait() {
				cancel()
				return
			}
		}
	}
}

// driveBackupSteps steps the backup in page batches and breathes
// between steps, instead of the whole-file Backup(-1) the checkpoint
// used before (the 16:29 freeze log). The wasm constraint it answers:
// a single sqlite3_backup_step(-1) is one synchronous wasm call, and on
// this tier each synchronous call holds the worker's JS event loop for
// its whole duration. A copy blocked that way is the one store holder
// no foreground mechanism can see - handleRequest cannot even enter to
// raise foregroundOps (the request's postMessage sits in the worker
// queue until the call returns), the ingest loops' per-note yields
// wait on a counter that cannot move, and every Dart-side timer
// (EngineHelper's 4s timeout, its retry ladder, profile.get's 10s)
// expires while the worker answers nothing. The relay anchors'
// "context deadline exceeded" entries in the same log are the same
// block seen from the network goroutines.
//
// Deliberately NO foreground stand-down inside the loop: the copy holds
// the pool's single connection for its whole duration no matter how it
// is stepped, so a foreground op arriving mid-copy cannot run until the
// copy releases anyway - pausing for it would only deadlock the copy
// against its own gate until the deadline aborts it. The copy's job
// here is to stay SHORT (tens of steps, sub-second) and keep the event
// loop turning so queued requests at least enter and wait in line; the
// pre-acquisition gate in checkpoint owns the stand-down, and a
// released connection wakes the waiters database/sql parked.
//
// The connection stays acquired for the whole copy - an interrupted
// backup aborts its destination transaction (SQLite's backup API
// leaves the previous snapshot standing on an unfinished backup), so
// the failure form is the checkpoint's existing "retry next beat", not
// a torn snapshot.
//
// mirrorBackupStepPages is the batch size. SQLite's default page size
// makes 128 pages a few hundred KiB per step - one step is sub-10ms
// against OPFS, and a few-MB store finishes in tens of steps.
const mirrorBackupStepPages = 128

// backupStepper is the slice of ncruces' *sqlite3.Backup the stepped
// copy drives. A structural seam, not an abstraction for its own sake:
// the js contract tests drive a fake to pin the stepping/breathing
// policy without an OPFS file (the real VFS needs a Worker host).
type backupStepper interface {
	Step(nPage int) (done bool, err error)
	Close() error
}

func driveBackupSteps(ctx context.Context, b backupStepper) error {
	defer b.Close()
	for {
		// Step first, breathe after: a copy that finishes on step one
		// (a tiny store) pays no sleep at all, and the breath only ever
		// runs when more pages remain - the last step's completion
		// returns immediately.
		done, err := b.Step(mirrorBackupStepPages)
		if err != nil || done {
			return err
		}
		// The breath: yield to turn the event loop, then a bounded park
		// queued messages land inside. The caller's ctx bounds the whole
		// copy - a deadline landing mid-copy aborts it (the destination
		// rolls back; the next beat retries).
		runtime.Gosched()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(mirrorBackupBreath):
		}
	}
}

// restore loads the OPFS snapshot into the fresh in-memory database:
// the inverse copy, run once at open before any query of the live
// store. A snapshot that does not exist yet (first run on this account,
// or every checkpoint so far failed) is NOT an error — Restore against
// an absent file reports CANTOPEN through the VFS, and an empty live
// database is exactly what first run means. The old OPFS-backed
// database file the pre-mirror build wrote is deliberately not read
// here: its schema and this tier's snapshot diverge, and honoring it
// would need a one-time migration the phrase-first custody doctrine
// does not owe (recorded in the spec; raise it explicitly if the owner
// wants live data carried over).
//
// The recovery gate runs first, through a READWRITE open: a checkpoint
// killed mid-copy (the page dies while the backup holds the mirror's
// journal) leaves a HOT journal on the snapshot, and Restore — which
// ncruces opens READONLY — cannot roll it back; the open surfaces
// "attempt to write a readonly database" and every boot of that
// session fails (live 2026-12-11, repro'd twice). One quick_check
// through a READWRITE connection rolls the journal back and reports
// the snapshot's integrity; a malformed snapshot (killed copy without
// a journal, torn pages) answers "malformed" and the restore falls
// back to the empty live database — the mirror is a durability aid,
// never a boot-bricker (the sealed key lives in IndexedDB, not here).
func (m *mirrorPlane) restore(ctx context.Context, pool *sql.DB) error {
	if m == nil {
		return nil
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return fmt.Errorf("mirror: acquire connection: %w", err)
	}
	defer conn.Close() // returns the connection to the pool
	return m.restoreConn(ctx, conn)
}

// restoreConn restores over a caller-held connection. Live-schema recovery
// keeps that connection through its schema and migration steps; otherwise a
// queued reader can acquire it here and see the old snapshot before recovery
// has added the current schema.
func (m *mirrorPlane) restoreConn(ctx context.Context, conn *sql.Conn) error {
	if m == nil {
		return nil
	}
	recovered := ""
	rcerr := func() error {
		// A second connection over the snapshot URI. The live pool's
		// single connection must not ride this open: SQLite rolls back
		// a hot journal inside open, and the pool's connection belongs
		// to the live database (its journal lives elsewhere). On this
		// tier one extra transient connection to an OPFS file is safe —
		// it closes before any live query runs.
		src, err := nsqlite3.Open("file:" + m.name + "?vfs=opfs")
		if err != nil {
			return err
		}
		defer src.Close()
		var check string
		if err := src.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check); err != nil {
			return err
		}
		recovered = check
		return nil
	}()
	if rcerr != nil {
		// CANTOPEN: no snapshot file yet — first run, keep the empty
		// live database. Anything else opening the snapshot is fatal:
		// the data is there and unreadable, guessing at it would risk
		// the sealed key's slot bookkeeping.
		if strings.Contains(rcerr.Error(), "CANTOPEN") || strings.Contains(rcerr.Error(), "cannot open") {
			return nil
		}
		return fmt.Errorf("mirror: recover %s: %w", m.name, rcerr)
	}
	if strings.Contains(recovered, "malformed") || strings.Contains(recovered, "corrupt") {
		// Torn snapshot (a checkpoint killed mid-page-write): boot
		// EMPTY. Restoring a malformed snapshot boots a database whose
		// notes tree hangs every query while smaller tables survive —
		// the account looks haunted (the 12:0x live run: feed reads
		// burn their ladders forever on held data). The empty boot is
		// the honest loss window: the checkpoint cadence bounded what
		// died with the old session, and the next session re-ingests
		// through the standing queries and the widen queue. The hot-
		// journal case above is different — a journal the recovery
		// open rolls back leaves a CLEAN snapshot; quick_check passes
		// and the restore proceeds normally.
		log.Printf("mirror: snapshot %s failed quick_check (%s); booting empty", m.name, recovered)
		return nil
	}

	rerr := conn.Raw(func(driverConn any) error {
		nc, ok := driverConn.(nsqlite3.Conn)
		if !ok {
			return fmt.Errorf("mirror: connection is not the ncruces driver")
		}
		return nc.Raw().Restore("main", "file:"+m.name+"?vfs=opfs")
	})
	if rerr == nil {
		return nil
	}
	// CANTOPEN: no snapshot file yet. First run — keep the empty live db.
	if strings.Contains(rerr.Error(), "CANTOPEN") || strings.Contains(rerr.Error(), "cannot open") {
		return nil
	}
	return fmt.Errorf("mirror: restore %s: %w", m.name, rerr)
}

// mirrorDSNNeeded reports whether this DSN should take the mirrored
// path: a js-tier DSN naming an OPFS database (the worker's
// "file:<name>.db?vfs=opfs" shape, and demo seeding's same-shaped DSN).
// Anything else — ":memory:", "file::memory:", a bare filename — is a
// process-local database whose callers manage their own lifetime, and
// it keeps the plain single-connection path.
func mirrorDSNNeeded(dsn string) bool {
	return strings.Contains(dsn, "vfs=opfs")
}

// newMirroredStore is NewStore's mirrored arm: identical pool/schema/
// ensure sequence as the plain path, over an in-memory live database,
// with the snapshot plane restoring before the schema apply and
// attached to the store for the engine's durability beats.
//
// The ordering is load-bearing: restore FIRST (the snapshot may carry
// rows an ensure* pass then migrates), then schema, then the ensure
// passes, then the pool rebuild — exactly the plain path's sequence,
// just with the restore slotted in before any of it.
func newMirroredStore(dsn string, opts ...StoreOption) (*SQLStore, error) {
	plane, err := newMirrorPlane(dsn)
	if err != nil {
		return nil, err
	}
	liveDSN := mirrorDSN(dsn)
	// driver.Open (not the registered-name path) is what carries the
	// commit hook: every successful write transaction on the live
	// database marks the plane dirty, so the beat's checkpoint test is
	// a plain atomic read rather than any store-level instrumentation
	// of the ~40 repo write sites. The DSN decoration sqliteDSN builds
	// rides the same URI the registered driver would parse.
	pool, err := nsqlite3.Open(sqliteDSN(liveDSN), func(conn *sqlite3.Conn) error {
		conn.CommitHook(func() bool {
			plane.markDirty()
			return true
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("sql.Open: %w", err)
	}
	// The live database is in-memory: one connection (a second one gets
	// a private empty database), and no WAL — the snapshot copy is the
	// journal.
	pool.SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := plane.restore(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}

	st, err := finishStore(pool, false, opts...)
	if err != nil {
		return nil, err
	}
	st.mirror = plane
	// The composition root's foreground gate (the name-save freeze
	// fix): parked by WithForegroundWaitGate before NewStore ran, read
	// here onto the plane the checkpoint consults. A store built
	// without the option (tests, the demo seed) keeps a nil gate and
	// checkpoints unconditionally, as before.
	plane.foregroundWait = waitGate
	return st, nil
}

// CheckpointMirror is the engine-side durability beat (mirror_js.go):
// a no-op natively, a full snapshot copy on js. Exported because the
// durability beats live in cmd/hyfae_ffi, across the package boundary.
func (s *SQLStore) CheckpointMirror(ctx context.Context) error {
	return s.mirror.checkpoint(ctx, s.pool, false)
}

// CheckpointMirrorIdle is the periodic beat's checkpoint. A copy that keeps
// the sole connection beyond the foreground grace aborts between steps when a
// user request arrives, leaving the previous snapshot valid and the plane dirty
// for the next idle retry. Lifecycle flushes use CheckpointMirror.
func (s *SQLStore) CheckpointMirrorIdle(ctx context.Context) error {
	return s.mirror.checkpoint(ctx, s.pool, true)
}

// MirrorDue reports whether a checkpoint is owed (the periodic beat's
// gate); a nil plane is never due. Exported like CheckpointMirror for
// the beat in cmd/hyfae_ffi.
func (s *SQLStore) MirrorDue() bool { return s.mirror.due() }

// Pool exposes the store's live connection pool to the js tier's own
// tests (the canary's dropped-schema simulation drops tables through
// it); production code reaches the repositories, never this.
func (s *SQLStore) Pool() *sql.DB { return s.pool }
