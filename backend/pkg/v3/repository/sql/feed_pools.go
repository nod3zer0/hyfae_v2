package sql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/feedpool"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// errPoolPassDeferred reports a projection pass that aborted at a
// preemption boundary because a foreground op is waiting. Not a
// failure: the previous rows keep serving, the projection stays dirty,
// and the drain re-arms. Never wraps a more specific error — the drain
// keys on identity.
var errPoolPassDeferred = errors.New("pool pass deferred for foreground")

const (
	feedPoolRowLimit        = 600 // ten maximum-sized 60-row browsing batches; actual wire pages cap at 100
	feedPoolReservedPerPool = 60
	feedPoolReservedPerTag  = 12
	feedPoolMaxAge          = 90 * 24 * time.Hour
	feedPoolRateWindow      = 7 * 24 * time.Hour
	feedAskTTL              = 30 * 24 * time.Hour

	// feedPoolRebuildDebounce coalesces write-triggered rebuilds: a
	// burst of ingest (the world-scale run's shape — hundreds of
	// backfilled posts arriving inside one sweep) rebuilds the pool
	// once after the burst, not once per write. The pass runs on the
	// background drain (standDownForForeground gates it against UI
	// ops); reads serve the last built rows and Provisional covers
	// writes the table has not caught up with, so the debounce costs
	// only table-lag freshness, never a foreground wait.
	// 8s, not the old 2s (the 03:2x live run): every read and every
	// ingest kick arms the drain, and a pass's DELETE+INSERT of the
	// whole table plus its WoT rehydrate held the single connection so
	// often that ten unrelated ops burned their ladders in steady
	// state. The reads bridge the lag through Provisional; 8s keeps
	// the pass an occasional background chore instead of a competing
	// neighbor.
	feedPoolRebuildDebounce = 8 * time.Second

	// poolDrainForegroundBound caps the drain's stand-down: a
	// foreground op in flight delays the pass this long at most, then
	// the pass runs anyway (a bounded fight beats a permanently stale
	// projection — and the foreground op's own ladder is 4s, so half
	// of one is the ceiling that keeps the pass from landing mid-op).
	poolDrainForegroundBound = 2 * time.Second

	// poolForegroundQuiet is how long the foreground counter must stay
	// down before the drain believes the UI is actually idle. The
	// counter dips to zero in the gap between two queued UI ops (the
	// Dart ladder re-fires right after a timeout); a bare check let the
	// multi-second pass slip into that gap and the next UI op timed out
	// behind it. 400ms spans several op-gap shapes while keeping the
	// pass's added latency bounded by the 2s outer stand-down.
	poolForegroundQuiet = 400 * time.Millisecond
)

type sqlFeedPoolRepo struct {
	pool *sql.DB
	q    *db.Queries
	self string

	mu     sync.Mutex
	engine *wot.WoTEngine
	// wotCache is the shared trust engine (ticket 16): the drain's
	// load rides the (trust-write epoch, UTC day) validation instead
	// of the boot-only/nil-only shape; invalidateTrust above stays as
	// the explicit belt (the repo hooks know their own writes).
	wotCache *wot.CachedEngine
	// Mutation-coalescing state: a write marks the projection dirty and
	// refreshes at most once per feedPoolRebuildDebounce, instead of
	// running the full rebuild (notes + note_tags + ratings +
	// follow_edges scans, DELETE + INSERT of every row) per kind-1
	// save. The world-scale run's profile: 16.3s CPU (8.1%) for a
	// rebuild per note. Reads (List pools) never serve stale rows —
	// a dirty mark forces the rebuild inline on the next read — so
	// the projection's contract with its readers is unchanged; the
	// debounce only skips the intermediate rebuilds between two
	// reads that would have been thrown away before serving anyway.
	dirty       bool
	lastRebuild time.Time

	// rehydrateTried guards Provisional's one-shot on-demand WoT load:
	// without it a failing boot load retried on every read, and each
	// retry held the single connection until the worker stopped
	// answering (the 01:5x live run's seizure).
	rehydrateTried bool

	// Background-drain scheduling (the 2026-12-10 demotion): the
	// rebuild's full scan + DELETE + re-INSERT holds the wasm tier's
	// single store connection for its whole pass, so running it inline
	// on a write or a read made every UI op queue behind it (the 23:10
	// log's storm: `home feed refresh failed` while the pool pass ran).
	// Now the write path only marks dirty and kicks the drain; the
	// read path serves the last built rows and kicks. The drain
	// goroutine stands down while a foreground op is in flight — the
	// same waitGate the mirror checkpoint consults — and re-arms on
	// the debounce window, so the pass never starts under a UI op and
	// a UI op arriving mid-pass makes it fail fast (foreground gate)
	// and retry after the burst.
	kick       chan struct{}
	draining   bool
	waitGate   func() bool
	stop       chan struct{}
	drainDone  chan struct{}
	drainStart sync.Once
	closeOnce  sync.Once
	// lastOpEnd is the engine's foreground-op-end stamp (wired with
	// the waitGate at composition); the stand-down's quiet window
	// consults it. Nil keeps the counter-only predicate (tests).
	lastOpEnd func() time.Time
}

// refresh runs the projection pass when the debounce window allows.
// Foreground paths (Save, List) call markDirty/refreshAfterMutation or
// List only; this body now runs on the background drain goroutine and
// at boot — never inline under a UI op.
func (r *sqlFeedPoolRepo) refresh(ctx context.Context) error {
	if r == nil || r.pool == nil {
		return nil
	}
	r.mu.Lock()
	// The pass rehydrates the WoT engine when the stored one is nil
	// (the trust-ranking contract): ratings and follows land after
	// boot, and a nil engine would rank every author neutral. The
	// drain runs at most once per debounce window, off the read path,
	// so the two scans + two recomputes never ride a UI op.
	if r.engine == nil {
		if engine, err := r.wotCache.Get(ctx, &sqlWoTRepo{pool: r.pool, q: r.q}); err == nil {
			r.engine = engine
		}
	}
	r.mu.Unlock()
	err := r.rebuildLocked(ctx)
	if err == nil {
		r.mu.Lock()
		r.dirty = false
		r.lastRebuild = time.Now()
		r.mu.Unlock()
	}
	return err
}

// markDirty records a mutation and schedules the background drain. The
// debounce window still coalesces a burst into one pass; the pass
// itself now waits for the window on the drain goroutine, not on the
// writer.
func (r *sqlFeedPoolRepo) markDirty() {
	r.mu.Lock()
	r.dirty = true
	r.mu.Unlock()
	r.kickDrain()
}

// kickDrain starts the drain goroutine once and pokes it. Non-blocking:
// a poke while the drain is already awake is a no-op (the drain
// re-checks dirty before sleeping).
func (r *sqlFeedPoolRepo) kickDrain() {
	r.drainStart.Do(func() {
		r.stop = make(chan struct{})
		r.drainDone = make(chan struct{})
		go r.drainLoop()
	})
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// drainLoop is the projection's only worker after boot. Each wake:
// wait out the debounce window since the last rebuild (a kick inside
// the window schedules the remainder, so the last write of a burst
// still gets its pass), stand down while a foreground op is in flight
// (the waitGate, bounded), then run one pass if the projection is
// still dirty.
func (r *sqlFeedPoolRepo) drainLoop() {
	defer close(r.drainDone)
	for {
		select {
		case <-r.stop:
			return
		case <-r.kick:
		}
		for {
			r.mu.Lock()
			dirty := r.dirty
			r.mu.Unlock()
			if !dirty {
				break
			}
			if wait, due := r.drainDelay(); !due {
				if !r.sleepCancellable(wait) {
					return
				}
				continue
			}
			if r.standDownForForeground() {
				// Foreground still busy after the bound; the next
				// kick (or a later pass) re-arms instead of
				// spinning against the UI op.
				break
			}
			if err := r.refresh(context.Background()); err != nil {
				// A deferred pass (a foreground op showed up
				// mid-pass) is not a failure: the projection stays
				// dirty and the drain loops straight back to the
				// gate — the pass resumes at the next boundary the
				// gate opens, rather than waiting for a fresh kick
				// the op stream may never send. Any other error
				// leaves the previous rows serving and retries on
				// the next kick.
				if errors.Is(err, errPoolPassDeferred) {
					continue
				}
				select {
				case <-r.stop:
					return
				case <-r.kick:
				}
				continue
			}
			break
		}
	}
}

// drainDelay reports how long the drain must wait before a pass is
// due: (0, true) when the debounce window has closed, (remainder,
// false) while it is open.
func (r *sqlFeedPoolRepo) drainDelay() (time.Duration, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lastRebuild.IsZero() {
		return 0, true
	}
	elapsed := time.Since(r.lastRebuild)
	if elapsed >= feedPoolRebuildDebounce {
		return 0, true
	}
	return feedPoolRebuildDebounce - elapsed, false
}

// sleepCancellable waits d or until stop closes. Reports whether the
// sleep completed (false = the drain should exit).
func (r *sqlFeedPoolRepo) sleepCancellable(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-r.stop:
		return false
	case <-t.C:
		return true
	}
}

// standDownForForeground yields to foreground ops, bounded. Mirrors the
// mirror checkpoint's gate loop, with one hardening the live run
// showed: the counter dips to zero in the gap between two queued UI
// ops (the Dart ladder re-fires immediately after a timeout), and a
// bare instantaneous check lets the pass slip into exactly that gap —
// the next op then queues behind the whole multi-second scan. So the
// drain requires the counter to stay down for poolForegroundQuiet
// before it starts: a UI op stream keeps it waiting; a real idle
// clears it in one quiet window.
func (r *sqlFeedPoolRepo) standDownForForeground() bool {
	if r.waitGate == nil {
		return false
	}
	deadline := time.Now().Add(poolDrainForegroundBound)
	quietSince := time.Time{}
	for {
		// The post-op quiet window (the retention gate's rule): the
		// counter dips to zero in the gap between two queued UI ops,
		// and a pass slipping into that gap is what the next op then
		// queues behind. The drain reads the engine's last-op stamp
		// through the same predicate composition the mirror
		// checkpoint uses.
		if r.waitGate() || (r.lastOpEnd != nil && time.Since(r.lastOpEnd()) < poolForegroundQuiet) {
			quietSince = time.Time{}
		} else if quietSince.IsZero() {
			quietSince = time.Now()
		} else if time.Since(quietSince) >= poolForegroundQuiet {
			return false
		}
		if time.Now().After(deadline) {
			return true
		}
		runtime.Gosched()
		select {
		case <-r.stop:
			return true
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// Close stops the drain goroutine and waits for the pass in flight to
// finish (bounded), so a store close never races a pool write.
func (r *sqlFeedPoolRepo) Close() {
	r.closeOnce.Do(func() {
		if r.stop == nil {
			return
		}
		close(r.stop)
		select {
		case <-r.drainDone:
		case <-time.After(5 * time.Second):
		}
	})
}

// mustMarshal marshals v, returning "[]" on error (a rater set that
// cannot encode is an empty set, never a failed rebuild).
func mustMarshal(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("[]")
	}
	return b
}

func (r *sqlFeedPoolRepo) invalidateTrust() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.engine = nil
	r.mu.Unlock()
}

func (r *sqlFeedPoolRepo) Rebuild(ctx context.Context) error {
	if err := r.refresh(ctx); err != nil {
		return err
	}
	return r.rebuildAsks(ctx)
}

type poolWriteRow struct {
	repository.FeedPoolRow
	created int64
	pool    string
}

func (r *sqlFeedPoolRepo) rebuildLocked(ctx context.Context) error {
	now := time.Now()
	rows, err := r.pool.QueryContext(ctx, `SELECT id, content, timestamp, author_pubkey, kind, raw_event
		FROM notes WHERE kind = 1 AND timestamp >= ? ORDER BY timestamp DESC, id DESC`, now.Add(-feedPoolMaxAge).Unix())
	if err != nil {
		return fmt.Errorf("pool candidate notes: %w", err)
	}
	// The pass is preemptible (the live-run fix): between scan batches
	// and before the write phase it asks whether a foreground op is
	// waiting; if one is, the pass aborts WITHOUT writing (the whole
	// DELETE+INSERT is one transaction, so an abort leaves the previous
	// rows serving untouched) and reports errPoolPassDeferred — the
	// drain treats that as the re-arm signal. This is what stops a UI
	// op from queueing behind a pass that started a second before the
	// tap: the pass it would have met either never started or is
	// torn down at the next phase boundary.
	deferred := func() bool {
		if r.waitGate == nil {
			return false
		}
		return r.waitGate()
	}
	type candidate struct {
		note network.Note
		tags []string
	}
	var candidates []candidate
	ids := make([]string, 0, 128)
	for rows.Next() {
		var id, content, author string
		var stamp int64
		var kind int
		var raw []byte
		if err := rows.Scan(&id, &content, &stamp, &author, &kind, &raw); err != nil {
			rows.Close()
			return err
		}
		// One parse per row (NoteFromRaw): the five per-field helpers
		// each re-unmarshaled the same raw_event, and on the wasm tier
		// that was five synchronous parses per note across the whole
		// rebuild — seconds of captive worker per pass (the
		// "subscriptions cleared" storm's per-note crawl amplifier).
		//
		// An empty raw is a legitimate row shape (the tests save Notes
		// without one, and raw_event is nullable): the scanned columns
		// are the note's canonical fields, so the projection builds
		// from them exactly as it did before the single-parse change.
		// A PRESENT-but-unparseable raw is the only skip: nothing
		// honest can be projected from bytes no event could derive
		// from.
		note, ok := network.NoteFromRaw(raw)
		if !ok {
			if len(raw) != 0 {
				continue // present but not a wire event; skip
			}
			note = network.Note{
				ID: id, Content: content, Timestamp: time.Unix(stamp, 0).UTC(), Kind: kind,
				Author: social.Contact{Node: social.NewNode(author, "")},
			}
		}
		if note.ID == "" {
			note.ID = id
		}
		candidates = append(candidates, candidate{note: note})
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if deferred() {
		return errPoolPassDeferred
	}

	tagsByID := make(map[string][]string, len(ids))
	if err := queryNoteIDBatch(ctx, r.pool, ids, `SELECT note_id, tag FROM note_tags
		WHERE note_id IN (%s) ORDER BY note_id, tag`, func(rows *sql.Rows) error {
		var id, tag string
		if err := rows.Scan(&id, &tag); err != nil {
			return err
		}
		tagsByID[id] = append(tagsByID[id], tag)
		return nil
	}); err != nil {
		return err
	}
	if deferred() {
		return errPoolPassDeferred
	}

	ratingsByPost := make(map[string][]repository.QualityRating)
	authorsRated := make(map[string]bool)
	if err := queryNoteIDBatch(ctx, r.pool, ids, `SELECT post_id, rater_pubkey, author_pubkey, agreement, quality
		FROM ratings WHERE post_id IN (%s)`, func(rows *sql.Rows) error {
		var postID, rater, author string
		var agreement, quality float64
		if err := rows.Scan(&postID, &rater, &author, &agreement, &quality); err != nil {
			return err
		}
		ratingsByPost[postID] = append(ratingsByPost[postID], repository.QualityRating{
			PostID: postID, RaterPubkey: rater, AuthorPubkey: author,
			Agreement: agreement, Quality: quality,
		})
		authorsRated[author] = true
		return nil
	}); err != nil {
		return err
	}
	if deferred() {
		return errPoolPassDeferred
	}

	followed := map[string]bool{}
	followRows, err := r.pool.QueryContext(ctx, `SELECT DISTINCT followed FROM follow_edges`)
	if err != nil {
		return err
	}
	for followRows.Next() {
		var pubkey string
		if err := followRows.Scan(&pubkey); err != nil {
			followRows.Close()
			return err
		}
		followed[pubkey] = true
	}
	if err := followRows.Close(); err != nil {
		return err
	}
	if deferred() {
		return errPoolPassDeferred
	}

	authorSet := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		authorSet[candidate.note.Author.Node.Pubkey] = true
	}
	authorIDs := make([]string, 0, len(authorSet))
	for author := range authorSet {
		authorIDs = append(authorIDs, author)
	}
	rates := map[string]float64{}
	if err := queryNoteIDBatch(ctx, r.pool, authorIDs, `SELECT author_pubkey, COUNT(*) FROM notes
		WHERE author_pubkey IN (%s) AND kind = 1 AND timestamp >= ? GROUP BY author_pubkey`, func(rows *sql.Rows) error {
		var author string
		var count int64
		if err := rows.Scan(&author, &count); err != nil {
			return err
		}
		rates[author] = float64(count) / feedPoolRateWindow.Hours() * 24
		return nil
	}, now.Add(-feedPoolRateWindow).Unix()); err != nil {
		return err
	}
	if deferred() {
		return errPoolPassDeferred
	}

	// The repost spread signal (W2): distinct reposters per post, the
	// materialized field the composed feeds weigh. One grouped read,
	// never per-post.
	reposts := map[string]int{}
	if err := queryNoteIDBatch(ctx, r.pool, ids, `SELECT post_id, COUNT(*) FROM post_reposts
		WHERE post_id IN (%s) GROUP BY post_id`, func(rows *sql.Rows) error {
		var postID string
		var count int64
		if err := rows.Scan(&postID, &count); err != nil {
			return err
		}
		reposts[postID] = int(count)
		return nil
	}); err != nil {
		return err
	}
	if deferred() {
		return errPoolPassDeferred
	}

	out := make([]poolWriteRow, 0, len(candidates))
	for _, candidate := range candidates {
		note := candidate.note
		note.Tags = tagsByID[note.ID]
		author := note.Author.Node.Pubkey
		ratings := ratingsByPost[note.ID]
		row := poolWriteRow{created: note.Timestamp.Unix(), FeedPoolRow: repository.FeedPoolRow{
			Note: note, CampaignKey: feedpool.CampaignKey(note.Content),
			Trust:             feedpool.AuthorTrust(r.engine, note.Tags, author),
			Followed:          followed[author] || (r.self != "" && author == r.self),
			PostingRatePerDay: rates[author],
			Reposts:           reposts[note.ID],
		}}
		row.InGraph = row.Followed || authorsRated[author] || (r.engine != nil && r.engine.Known(author))
		row.Unknown = !row.InGraph
		if len(ratings) > 0 {
			var quality, agreement float64
			for _, rating := range ratings {
				quality += rating.Quality
				agreement += rating.Agreement
				row.RaterPubkeys = append(row.RaterPubkeys, rating.RaterPubkey)
				if r.self != "" && rating.RaterPubkey == r.self {
					row.OwnRated, row.OwnAgreement = true, rating.Agreement
				}
			}
			row.Rated = true
			row.CrowdQuality = quality / float64(len(ratings))
			row.Quality = row.CrowdQuality
			row.Lean = agreement / float64(len(ratings))
			projection := feedpool.ProjectQuality(ratings, r.engine, note.Tags, author)
			if projection.Qualified {
				row.Quality = projection.P
			}
		}
		if row.OwnRated {
			row.Lean = row.OwnAgreement
		}
		row.pool = poolFor(row.FeedPoolRow, 0.4, 0.15)
		out = append(out, row)
	}
	out = boundPoolRows(out, tagsByID)

	if deferred() {
		// Abort BEFORE the write phase: the previous rows keep serving
		// and the drain re-arms, so a UI op never queues behind this
		// pass's DELETE+INSERT.
		return errPoolPassDeferred
	}
	// The write phase yields-and-retries on SQLITE_BUSY: on the native
	// multi-connection tiers the drain's transaction races real writers
	// (the fake-bus boot race's "post.create: database is locked") —
	// the drain is the derived side, it retries and the user's write
	// wins, never the reverse.
	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 50 * time.Millisecond):
			}
		}
		err := func() error {
			tx, err := r.pool.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			if _, err := tx.ExecContext(ctx, `DELETE FROM feed_pool_posts`); err != nil {
				return err
			}
			for _, row := range out {
				if _, err := tx.ExecContext(ctx, `INSERT INTO feed_pool_posts
					(note_id, created_at, rated, crowd_quality, projected_quality, lean, own_rated,
					 own_agreement, trust, in_graph, followed, unknown, posting_rate_day, campaign_key, reposts, rater_pubkeys)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					row.Note.ID, row.created, boolInt(row.Rated), row.CrowdQuality, row.Quality, row.Lean,
					boolInt(row.OwnRated), row.OwnAgreement, row.Trust, boolInt(row.InGraph),
					boolInt(row.Followed), boolInt(row.Unknown), row.PostingRatePerDay, row.CampaignKey, row.Reposts,
					string(mustMarshal(row.RaterPubkeys))); err != nil {
					return err
				}
			}
			return tx.Commit()
		}()
		if err == nil {
			return nil
		}
		// A foreground waiting (the gate) or a busy database: retry,
		// bounded by the caller's deadline. After eight attempts the
		// failure is real — report it (the projection stays stale and
		// the next kick retries, as always).
		if attempt >= 8 || !strings.Contains(err.Error(), "locked") && !strings.Contains(err.Error(), "busy") {

			return err
		}
	}
}

func poolFor(row repository.FeedPoolRow, qualityFloor, distrustFloor float64) string {
	return row.Pool(qualityFloor, distrustFloor)
}

// boundPoolRows enforces a hard global cap while reserving depth for each
// first-match pool and each tag. Reservations compete by recency once the cap
// is reached, so a large tag set cannot turn the cap into an unbounded table.
func boundPoolRows(rows []poolWriteRow, tags map[string][]string) []poolWriteRow {
	if len(rows) <= feedPoolRowLimit {
		return rows
	}
	poolSeen, tagSeen := map[string]int{}, map[string]int{}
	reserved := make([]poolWriteRow, 0, feedPoolRowLimit)
	var remainder []poolWriteRow
	for _, row := range rows {
		keep := poolSeen[row.pool] < feedPoolReservedPerPool
		for _, tag := range tags[row.Note.ID] {
			if tagSeen[tag] < feedPoolReservedPerTag {
				keep = true
			}
		}
		if keep {
			poolSeen[row.pool]++
			for _, tag := range tags[row.Note.ID] {
				tagSeen[tag]++
			}
			reserved = append(reserved, row)
		} else {
			remainder = append(remainder, row)
		}
	}
	if len(reserved) > feedPoolRowLimit {
		reserved = reserved[:feedPoolRowLimit]
		return reserved
	}
	need := feedPoolRowLimit - len(reserved)
	if need > len(remainder) {
		need = len(remainder)
	}
	return append(reserved, remainder[:need]...)
}

func boolInt(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

func (r *sqlFeedPoolRepo) List(ctx context.Context) ([]repository.FeedPoolRow, error) {
	// The last built rows serve directly: the read path never forces
	// the projection pass anymore — a dirty mark used to make List run
	// the full scan inline, the other half of the storm (the home feed
	// read itself was the op holding the connection). Writes the table
	// has not caught up with come back through composedFeed's
	// Provisional merge, so freshness is bounded by the drain's
	// debounce, not by a foreground wait.
	r.kickDrain()
	rows, err := r.pool.QueryContext(ctx, `SELECT p.note_id, p.rated, p.crowd_quality,
		p.projected_quality, p.lean, p.own_rated, p.own_agreement, p.trust, p.in_graph,
		p.followed, p.unknown, p.posting_rate_day, p.campaign_key, p.reposts, p.rater_pubkeys,
		n.content, n.timestamp, n.author_pubkey, n.kind, n.raw_event
		FROM feed_pool_posts p JOIN notes n ON n.id = p.note_id
		ORDER BY n.timestamp DESC, n.id DESC`)
	// rater_pubkeys rides the row as a JSON array (the 6c bridge-agreement
	// visibility term's endorsement set).
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.FeedPoolRow{}
	for rows.Next() {
		var row repository.FeedPoolRow
		var rated, ownRated, inGraph, followed, unknown int64
		var stamp int64
		var kind int
		var author string
		var raw []byte
		var reposts int64
		var raterJSON string
		if err := rows.Scan(&row.Note.ID, &rated, &row.CrowdQuality, &row.Quality, &row.Lean,
			&ownRated, &row.OwnAgreement, &row.Trust, &inGraph, &followed, &unknown,
			&row.PostingRatePerDay, &row.CampaignKey, &reposts, &raterJSON, &row.Note.Content, &stamp,
			&author, &kind, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raterJSON), &row.RaterPubkeys)
		row.Rated, row.OwnRated = rated != 0, ownRated != 0
		row.InGraph, row.Followed, row.Unknown = inGraph != 0, followed != 0, unknown != 0
		row.Reposts = int(reposts)
		row.Note.Timestamp = time.Unix(stamp, 0).UTC()
		row.Note.Author = social.Contact{Node: social.NewNode(author, "")}
		row.Note.Kind, row.Note.Raw = kind, raw
		// One parse per row (NoteFromRaw), the same rule the candidate
		// pass keeps: five per-field helpers re-unmarshaled the same
		// bytes five times per row.
		if note, ok := network.NoteFromRaw(raw); ok {
			row.Note.Media, row.Note.URLs = note.Media, note.URLs
			row.Note.ContentWarnings = note.ContentWarnings
			row.Note.Anchor, row.Note.Lang = note.Anchor, note.Lang
			row.Note.QuoteID, row.Note.Tags = note.QuoteID, note.Tags
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]string, len(out))
	for i := range out {
		ids[i] = out[i].Note.ID
	}
	// The tags read is a plain parameter IN-list: json_each
	// materializes a temp b-tree, and on the wasm tier that path was
	// the "disk I/O error: open /tmp/….db" family (see Provisional's
	// comment) — a rebuild that fails here leaves the table empty and
	// every read provisional forever. The row set is bounded by
	// feedPoolRowLimit, so the IN-list stays under SQLite's variable
	// cap.
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	tagRows, err := r.pool.QueryContext(ctx, `SELECT note_id, tag FROM note_tags
		WHERE note_id IN (`+placeholders+`) ORDER BY note_id, tag`, args...)
	if err != nil {
		return nil, err
	}
	defer tagRows.Close()
	byID := make(map[string]int, len(out))
	for i := range out {
		byID[out[i].Note.ID] = i
	}
	for tagRows.Next() {
		var id, tag string
		if err := tagRows.Scan(&id, &tag); err != nil {
			return nil, err
		}
		if index, ok := byID[id]; ok {
			out[index].Note.Tags = append(out[index].Note.Tags, tag)
		}
	}
	return out, tagRows.Err()
}

// Provisional projects rows for notes the materialized table does not
// hold yet — the freshness bridge while the background drain waits out
// its debounce. The math is the rebuild's per-note body verbatim
// (feedpool.AuthorTrust / ProjectQuality / poolFor), fed by batched
// lookups over only the requested ids; the drain is kicked so the full
// pass lands behind it and the rows stop being provisional. A missing
// WoT engine (Rehydrate failed at boot) projects neutral trust — the
// same fallback the rebuild keeps.
func (r *sqlFeedPoolRepo) Provisional(ctx context.Context, noteIDs []string) ([]repository.FeedPoolRow, error) {
	if r == nil || r.pool == nil || len(noteIDs) == 0 {
		return nil, nil
	}
	r.kickDrain()

	// The engine: the drain owns the rehydrate, but a repo whose boot
	// rebuild has not reached the refresh yet (tests read immediately
	// after saving ratings) would rank every provisional author
	// neutral and fail the trust contracts. One attempt per repo
	// instance, best-effort: a failed boot load does NOT retry here
	// (that retry-on-every-read was the 01:5x worker seizure — the
	// failing load held the single connection past every op's ladder);
	// the drain's own pass keeps retrying off the read path.
	r.mu.Lock()
	engine := r.engine
	if engine == nil && !r.rehydrateTried {
		r.rehydrateTried = true
		r.mu.Unlock()
		if loaded, err := r.wotCache.Get(ctx, &sqlWoTRepo{pool: r.pool, q: r.q}); err == nil {
			r.mu.Lock()
			if r.engine == nil {
				r.engine = loaded
			}
			engine = r.engine
			r.mu.Unlock()
		}
	} else {
		r.mu.Unlock()
	}

	// Read only the requested ids, in the same recency window as before.
	// Plain IN lists avoid the json_each temp b-tree that caused WASM disk-I/O
	// failures, without scanning 90 days of notes just to discard most of them.
	type candidate struct {
		note network.Note
	}
	candidates := make([]candidate, 0, len(noteIDs))
	err := queryNoteIDBatch(ctx, r.pool, noteIDs, `SELECT id, content, timestamp, author_pubkey, kind, raw_event
		FROM notes WHERE id IN (%s) AND kind = 1 AND timestamp >= ? ORDER BY timestamp DESC, id DESC`, func(rows *sql.Rows) error {
		var id, content, author string
		var stamp int64
		var kind int
		var raw []byte
		if err := rows.Scan(&id, &content, &stamp, &author, &kind, &raw); err != nil {
			return err
		}
		note, ok := network.NoteFromRaw(raw)
		if !ok {
			if len(raw) != 0 {
				return nil
			}
			note = network.Note{
				ID: id, Content: content, Timestamp: time.Unix(stamp, 0).UTC(), Kind: kind,
				Author: social.Contact{Node: social.NewNode(author, "")},
			}
		}
		if note.ID == "" {
			note.ID = id
		}
		candidates = append(candidates, candidate{note: note})
		return nil
	}, time.Now().Add(-feedPoolMaxAge).Unix())
	if err != nil {
		return nil, fmt.Errorf("pool provisional candidates: %w", err)
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.note.ID)
	}
	tagsByID := make(map[string][]string, len(ids))
	tagArgs := make([]any, len(ids))
	for i, id := range ids {
		tagArgs[i] = id
	}
	tagRows, err := r.pool.QueryContext(ctx, `SELECT note_id, tag FROM note_tags
		WHERE note_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`) ORDER BY note_id, tag`, tagArgs...)
	if err != nil {
		return nil, err
	}
	for tagRows.Next() {
		var id, tag string
		if err := tagRows.Scan(&id, &tag); err != nil {
			tagRows.Close()
			return nil, err
		}
		tagsByID[id] = append(tagsByID[id], tag)
	}
	tagRows.Close()

	ratingsByPost := make(map[string][]repository.QualityRating)
	ratingArgs := make([]any, len(ids))
	for i, id := range ids {
		ratingArgs[i] = id
	}
	ratingRows, err := r.pool.QueryContext(ctx, `SELECT post_id, rater_pubkey, author_pubkey, agreement, quality FROM ratings
		WHERE post_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`)`, ratingArgs...)
	if err != nil {
		return nil, err
	}
	for ratingRows.Next() {
		var postID, rater, author string
		var agreement, quality float64
		if err := ratingRows.Scan(&postID, &rater, &author, &agreement, &quality); err != nil {
			ratingRows.Close()
			return nil, err
		}
		ratingsByPost[postID] = append(ratingsByPost[postID], repository.QualityRating{
			PostID: postID, RaterPubkey: rater, AuthorPubkey: author,
			Agreement: agreement, Quality: quality,
		})
	}
	ratingRows.Close()

	followed := map[string]bool{}
	followRows, err := r.pool.QueryContext(ctx, `SELECT DISTINCT followed FROM follow_edges`)
	if err != nil {
		return nil, err
	}
	for followRows.Next() {
		var pubkey string
		if err := followRows.Scan(&pubkey); err != nil {
			followRows.Close()
			return nil, err
		}
		followed[pubkey] = true
	}
	followRows.Close()

	out := make([]repository.FeedPoolRow, 0, len(candidates))
	for _, candidate := range candidates {
		note := candidate.note
		note.Tags = tagsByID[note.ID]
		author := note.Author.Node.Pubkey
		ratings := ratingsByPost[note.ID]
		row := repository.FeedPoolRow{
			Note: note, CampaignKey: feedpool.CampaignKey(note.Content),
			Trust:    feedpool.AuthorTrust(engine, note.Tags, author),
			Followed: followed[author] || (r.self != "" && author == r.self),
		}
		row.InGraph = row.Followed || (engine != nil && engine.Known(author))
		row.Unknown = !row.InGraph
		if len(ratings) > 0 {
			var quality, agreement float64
			for _, rating := range ratings {
				quality += rating.Quality
				agreement += rating.Agreement
				if r.self != "" && rating.RaterPubkey == r.self {
					row.OwnRated, row.OwnAgreement = true, rating.Agreement
				}
			}
			row.Rated = true
			row.CrowdQuality = quality / float64(len(ratings))
			row.Quality = row.CrowdQuality
			row.Lean = agreement / float64(len(ratings))
			projection := feedpool.ProjectQuality(ratings, engine, note.Tags, author)
			if projection.Qualified {
				row.Quality = projection.P
			}
		}
		if row.OwnRated {
			row.Lean = row.OwnAgreement
		}
		out = append(out, row)
	}
	return out, nil
}

func (r *sqlFeedPoolRepo) refreshAfterMutation(ctx context.Context) {
	// Materialized state is a derived availability aid, never a reason to reject
	// the canonical write that triggered it. Rebuild at boot retries a failed
	// projection; the existing facts-only rows meanwhile keep the feed readable.
	//
	// Debounced AND demoted (the 2026-12-10 storm fix): the write only
	// marks the projection dirty and pokes the background drain — the
	// full-table pass (notes + note_tags + ratings + follow_edges
	// scans, DELETE + INSERT of every row) never runs under the
	// writer's request, which on the wasm tier held the single store
	// connection across the whole scan and timed out every UI op in
	// the burst.
	r.markDirty()
}

type sqlFeedAskRepo struct {
	pool *sql.DB
	self string
}

func (r *sqlFeedAskRepo) Offer(ctx context.Context, ask repository.FeedAsk) error {
	if strings.TrimSpace(ask.ID) == "" || strings.TrimSpace(ask.Kind) == "" || strings.TrimSpace(ask.ReferenceID) == "" {
		return fmt.Errorf("feed ask requires id, kind and reference id")
	}
	if ask.AskedAt <= 0 {
		ask.AskedAt = time.Now().Unix()
	}
	_, err := r.pool.ExecContext(ctx, `INSERT INTO feed_asks
		(id, kind, reference_id, asked_at, subject_pubkey, labeler_pubkey, namespace, value, reason, tag, tag_a, tag_b)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET subject_pubkey=excluded.subject_pubkey,
		 labeler_pubkey=excluded.labeler_pubkey, namespace=excluded.namespace,
		 value=excluded.value, reason=excluded.reason, tag=excluded.tag,
		 tag_a=excluded.tag_a, tag_b=excluded.tag_b`,
		ask.ID, ask.Kind, ask.ReferenceID, ask.AskedAt, ask.SubjectPubkey,
		ask.LabelerPubkey, ask.Namespace, ask.Value, ask.Reason, ask.Tag, ask.TagA, ask.TagB)
	return err
}

func (r *sqlFeedAskRepo) Resolve(ctx context.Context, id string) error {
	_, err := r.pool.ExecContext(ctx, `DELETE FROM feed_asks WHERE id = ?`, id)
	return err
}

func (r *sqlFeedAskRepo) ListUnresolved(ctx context.Context) ([]repository.FeedAsk, error) {
	rows, err := r.pool.QueryContext(ctx, `SELECT id, kind, reference_id, asked_at,
		subject_pubkey, labeler_pubkey, namespace, value, reason, tag, tag_a, tag_b
		FROM feed_asks WHERE asked_at >= ? ORDER BY asked_at, id`, time.Now().Add(-feedAskTTL).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.FeedAsk{}
	for rows.Next() {
		var ask repository.FeedAsk
		if err := rows.Scan(&ask.ID, &ask.Kind, &ask.ReferenceID, &ask.AskedAt,
			&ask.SubjectPubkey, &ask.LabelerPubkey, &ask.Namespace, &ask.Value,
			&ask.Reason, &ask.Tag, &ask.TagA, &ask.TagB); err != nil {
			return nil, err
		}
		out = append(out, ask)
	}
	return out, rows.Err()
}

func (r *sqlFeedPoolRepo) rebuildAsks(ctx context.Context) error {
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM feed_asks WHERE kind IN ('person_flag', 'alias')`); err != nil {
		return err
	}
	selector := ""
	args := []any{}
	if r.self != "" {
		selector = " AND voter_pubkey = ?"
		args = append(args, r.self)
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO feed_asks
		(id, kind, reference_id, asked_at, subject_pubkey, labeler_pubkey, namespace, value, reason)
		SELECT CASE WHEN event_id <> '' THEN 'person:' || event_id ELSE
		 'person:' || subject_pubkey || ':' || labeler_pubkey || ':' || namespace || ':' || value END,
		 'person_flag', event_id, created_at, subject_pubkey, labeler_pubkey, namespace, value, reason
		FROM person_labels l
		WHERE created_at >= ? AND NOT EXISTS (
		 SELECT 1 FROM person_flag_votes v WHERE v.label_event_id = l.event_id`+selector+`)`, append([]any{time.Now().Add(-feedAskTTL).Unix()}, args...)...); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO feed_asks
		(id, kind, reference_id, asked_at, tag_a, tag_b)
		SELECT 'alias:' || d.event_id, 'alias', d.event_id, d.created_at, d.tag_a, d.tag_b
		FROM tag_alias_declarations d
		LEFT JOIN tag_alias_local_states s ON s.event_id = d.event_id
		WHERE d.created_at >= ? AND d.withdrawn_by = ''
		  AND COALESCE(s.state, 'pending') = 'pending'`, time.Now().Add(-feedAskTTL).Unix()); err != nil {
		return err
	}
	return tx.Commit()
}
