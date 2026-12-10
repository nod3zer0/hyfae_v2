package sql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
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
	// once after the burst, not once per write. Reads force the
	// rebuild immediately (stale rows never serve), so the debounce
	// costs freshness only for writes nobody reads between.
	feedPoolRebuildDebounce = 2 * time.Second
)

type sqlFeedPoolRepo struct {
	pool *sql.DB
	q    *db.Queries
	self string

	mu     sync.Mutex
	engine *wot.WoTEngine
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
}

// refresh recomputes derived rows at write time. It never mutates notes,
// ratings, follows or WoT; those remain canonical. Projection failures leave
// the facts-only row produced by the previous successful write, and the boot
// rebuild is the full recovery backstop.
func (r *sqlFeedPoolRepo) refresh(ctx context.Context) error {
	if r == nil || r.pool == nil {
		return nil
	}
	r.mu.Lock()
	// A read (or a Rebuild call) while the projection carries unbuilt
	// mutations forces the pass regardless of the debounce window: the
	// reader is about to see the rows, so staleness serves nobody.
	force := r.dirty
	r.mu.Unlock()
	if !force {
		r.mu.Lock()
		fresh := !r.lastRebuild.IsZero() && time.Since(r.lastRebuild) < feedPoolRebuildDebounce
		r.mu.Unlock()
		if fresh {
			return nil
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.engine == nil {
		engine, err := wot.Rehydrate(ctx, &sqlWoTRepo{pool: r.pool, q: r.q})
		if err == nil {
			r.engine = engine
		}
	}
	err := r.rebuildLocked(ctx)
	if err == nil {
		r.dirty = false
		r.lastRebuild = time.Now()
	}
	return err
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

	tagsByID := make(map[string][]string, len(ids))
	tagRows, err := r.pool.QueryContext(ctx, `SELECT note_id, tag FROM note_tags ORDER BY note_id, tag`)
	if err != nil {
		return err
	}
	for tagRows.Next() {
		var id, tag string
		if err := tagRows.Scan(&id, &tag); err != nil {
			tagRows.Close()
			return err
		}
		tagsByID[id] = append(tagsByID[id], tag)
	}
	if err := tagRows.Close(); err != nil {
		return err
	}

	ratingsByPost := make(map[string][]repository.QualityRating)
	authorsRated := make(map[string]bool)
	ratingRows, err := r.pool.QueryContext(ctx, `SELECT post_id, rater_pubkey, author_pubkey, agreement, quality FROM ratings`)
	if err != nil {
		return err
	}
	for ratingRows.Next() {
		var postID, rater, author string
		var agreement, quality float64
		if err := ratingRows.Scan(&postID, &rater, &author, &agreement, &quality); err != nil {
			ratingRows.Close()
			return err
		}
		ratingsByPost[postID] = append(ratingsByPost[postID], repository.QualityRating{
			PostID: postID, RaterPubkey: rater, AuthorPubkey: author,
			Agreement: agreement, Quality: quality,
		})
		authorsRated[author] = true
	}
	if err := ratingRows.Close(); err != nil {
		return err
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

	rates := map[string]float64{}
	rateRows, err := r.pool.QueryContext(ctx, `SELECT author_pubkey, COUNT(*) FROM notes
		WHERE kind = 1 AND timestamp >= ? GROUP BY author_pubkey`, now.Add(-feedPoolRateWindow).Unix())
	if err != nil {
		return err
	}
	for rateRows.Next() {
		var author string
		var count int64
		if err := rateRows.Scan(&author, &count); err != nil {
			rateRows.Close()
			return err
		}
		rates[author] = float64(count) / feedPoolRateWindow.Hours() * 24
	}
	if err := rateRows.Close(); err != nil {
		return err
	}

	// The repost spread signal (W2): distinct reposters per post, the
	// materialized field the composed feeds weigh. One grouped read,
	// never per-post.
	reposts := map[string]int{}
	repostRows, err := r.pool.QueryContext(ctx, `SELECT post_id, COUNT(*) FROM post_reposts GROUP BY post_id`)
	if err != nil {
		return err
	}
	for repostRows.Next() {
		var postID string
		var count int64
		if err := repostRows.Scan(&postID, &count); err != nil {
			repostRows.Close()
			return err
		}
		reposts[postID] = int(count)
	}
	if err := repostRows.Close(); err != nil {
		return err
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
			 own_agreement, trust, in_graph, followed, unknown, posting_rate_day, campaign_key, reposts)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			row.Note.ID, row.created, boolInt(row.Rated), row.CrowdQuality, row.Quality, row.Lean,
			boolInt(row.OwnRated), row.OwnAgreement, row.Trust, boolInt(row.InGraph),
			boolInt(row.Followed), boolInt(row.Unknown), row.PostingRatePerDay, row.CampaignKey, row.Reposts); err != nil {
			return err
		}
	}
	return tx.Commit()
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
	// A dirty projection serves stale rows; the read path forces the
	// rebuild first (refresh's dirty check), so List's rows always
	// reflect every mutation committed before the call. The debounce
	// only ever deferred rebuilds for writes nobody had read between.
	if err := r.refresh(ctx); err != nil {
		return nil, err
	}
	rows, err := r.pool.QueryContext(ctx, `SELECT p.note_id, p.rated, p.crowd_quality,
		p.projected_quality, p.lean, p.own_rated, p.own_agreement, p.trust, p.in_graph,
		p.followed, p.unknown, p.posting_rate_day, p.campaign_key, p.reposts,
		n.content, n.timestamp, n.author_pubkey, n.kind, n.raw_event
		FROM feed_pool_posts p JOIN notes n ON n.id = p.note_id
		ORDER BY n.timestamp DESC, n.id DESC`)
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
		if err := rows.Scan(&row.Note.ID, &rated, &row.CrowdQuality, &row.Quality, &row.Lean,
			&ownRated, &row.OwnAgreement, &row.Trust, &inGraph, &followed, &unknown,
			&row.PostingRatePerDay, &row.CampaignKey, &reposts, &row.Note.Content, &stamp,
			&author, &kind, &raw); err != nil {
			return nil, err
		}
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
	encoded, _ := json.Marshal(ids)
	tagRows, err := r.pool.QueryContext(ctx, `SELECT note_id, tag FROM note_tags
		WHERE note_id IN (SELECT value FROM json_each(?)) ORDER BY note_id, tag`, string(encoded))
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

func (r *sqlFeedPoolRepo) refreshAfterMutation(ctx context.Context) {
	// Materialized state is a derived availability aid, never a reason to reject
	// the canonical write that triggered it. Rebuild at boot retries a failed
	// projection; the existing facts-only rows meanwhile keep the feed readable.
	//
	// Debounced: inside the window the write only marks the projection dirty;
	// the rebuild runs when the window closes or a read forces it (refresh's
	// dirty check). A burst of N writes coalesces into one rebuild instead of
	// N full-table passes.
	r.mu.Lock()
	if !r.lastRebuild.IsZero() && time.Since(r.lastRebuild) < feedPoolRebuildDebounce {
		r.dirty = true
		r.mu.Unlock()
		return
	}
	r.lastRebuild = time.Now()
	r.dirty = false
	r.mu.Unlock()
	_ = r.refresh(ctx)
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
