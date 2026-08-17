package wiki

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// defaultTrendingLimit bounds articles.trending's result set; matches the frontend's
// wikiTrendingProvider, which doesn't page.
const defaultTrendingLimit = 40

type Service struct {
	db    *store.DB
	trust *network.Service

	mu  sync.RWMutex
	mgr *relay.Manager
}

func NewService(db *store.DB, trust *network.Service) *Service {
	return &Service{db: db, trust: trust}
}

// SetManager wires the live relay Manager into the service once it's available (relay
// startup happens asynchronously after the service is registered with the router).
func (s *Service) SetManager(m *relay.Manager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mgr = m
}

func (s *Service) manager() *relay.Manager {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mgr
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "articles.trending":
		return s.articlesTrending(payload)
	case "articles.search":
		return s.articlesSearch(payload)
	case "article.edit":
		return s.articleEdit(payload)
	case "article.get":
		return s.articleGet(payload)
	case "article.fork":
		return s.articleFork(payload)
	case "get_wiki_versions":
		return s.getWikiVersions(payload)
	case "accept_wiki_version":
		return s.acceptWikiVersion(payload)
	case "create_wiki_from_post":
		return s.createWikiFromPost(payload)
	case "attach_wiki_context":
		return s.attachWikiContext(payload)
	case "get_post_wiki_context":
		return s.getPostWikiContext(payload)
	case "wiki.endorse":
		return s.wikiEndorse(payload)
	case "wiki.get_dag":
		return s.wikiGetDag(payload)
	case "wiki.propose_merge":
		return s.wikiProposeMerge(payload)
	case "wiki.list_merge_requests":
		return s.wikiListMergeRequests(payload)
	case "wiki.respond_merge":
		return s.wikiRespondMerge(payload)
	case "wiki.save_article":
		return s.wikiSaveArticle(payload)
	case "wiki.unsave_article":
		return s.wikiUnsaveArticle(payload)
	case "wiki.list_library":
		return s.wikiListLibrary(payload)
	case "wiki.get_backlinks":
		return s.wikiGetBacklinks(payload)
	}
	return nil, fmt.Errorf("unknown wiki operation: %s", operation)
}

func (s *Service) articlesTrending(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	rows, err := s.db.Q.ListTrendingWikiDTags(ctx, defaultTrendingLimit)
	if err != nil {
		return nil, fmt.Errorf("wiki: list trending: %w", err)
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		synth, err := Synthesize(ctx, s.db, s.trust, row.DTag)
		if err != nil || synth.Primary == nil {
			continue
		}
		items = append(items, map[string]interface{}{
			"id":       synth.DTag,
			"title":    primaryTitle(synth.Primary),
			"wotScore": synth.Primary.WotScore,
		})
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

func (s *Service) articlesSearch(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Query string `json:"query"`
		Limit int64  `json:"limit"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid articles.search payload: %w", err)
	}
	if req.Limit <= 0 {
		req.Limit = defaultTrendingLimit
	}

	ctx := context.Background()
	q := sql.NullString{String: req.Query, Valid: true}
	rows, err := s.db.Q.SearchWikiArticles(ctx, dbgen.SearchWikiArticlesParams{
		Column1: q,
		Column2: q,
		Limit:   req.Limit,
	})
	if err != nil {
		return nil, fmt.Errorf("wiki: search: %w", err)
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		synth, err := Synthesize(ctx, s.db, s.trust, row.DTag)
		if err != nil || synth.Primary == nil {
			continue
		}
		items = append(items, map[string]interface{}{
			"id":       synth.DTag,
			"title":    primaryTitle(synth.Primary),
			"wotScore": synth.Primary.WotScore,
		})
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

func primaryTitle(r *SynthesizedRevision) string {
	if r.Title != "" {
		return r.Title
	}
	return r.DTag
}

// publishArticle signs and publishes a wiki article revision, storing it locally the
// same way the sync subscription handler would (so the author sees their own edit
// immediately without waiting on a relay round trip).
func (s *Service) publishArticle(ctx context.Context, a WikiArticle) (nostr.Event, error) {
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nostr.Event{}, fmt.Errorf("wiki: no active user")
	}

	evt := BuildWikiArticle(a)
	evt.PubKey = me.NostrPub
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nostr.Event{}, fmt.Errorf("wiki: sign failed: %w", err)
	}

	// nil onUiEvent: this is our own just-published event, so the caller (which
	// already has the full result payload) doesn't need a redundant push notice.
	storeWikiArticle(ctx, s.db, &evt, nil)
	relay.PublishToRelays(ctx, s.manager(), &evt)

	return evt, nil
}

// articleEdit publishes a new or updated revision under the caller's own pubkey.
// Payload: {articleId(=dTag), title?, markdown}.
func (s *Service) articleEdit(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		ArticleID string `json:"articleId"`
		Title     string `json:"title"`
		Markdown  string `json:"markdown"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid article.edit payload: %w", err)
	}
	if req.ArticleID == "" || req.Markdown == "" {
		return nil, fmt.Errorf("wiki: articleId and markdown are required")
	}

	evt, err := s.publishArticle(context.Background(), WikiArticle{
		DTag:    req.ArticleID,
		Title:   req.Title,
		Content: req.Markdown,
	})
	if err != nil {
		return nil, err
	}

	log.Printf("[wiki] articleEdit: published d=%q event=%s", req.ArticleID, evt.ID)
	return json.Marshal(map[string]interface{}{"eventId": evt.ID, "dTag": req.ArticleID})
}

// articleFork publishes a new revision that forks an existing one. Kept as its own
// operation (rather than folded into article.edit) so the DAG inspector's "fork this
// revision" action has its own code path, distinct from a plain draft save.
// Payload: {dTag, title?, markdown, forkOfEventId, forkOfAuthorPub}.
func (s *Service) articleFork(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		DTag            string `json:"dTag"`
		Title           string `json:"title"`
		Markdown        string `json:"markdown"`
		ForkOfEventID   string `json:"forkOfEventId"`
		ForkOfAuthorPub string `json:"forkOfAuthorPub"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid article.fork payload: %w", err)
	}
	if req.DTag == "" || req.Markdown == "" || req.ForkOfEventID == "" || req.ForkOfAuthorPub == "" {
		return nil, fmt.Errorf("wiki: dTag, markdown, forkOfEventId and forkOfAuthorPub are required")
	}

	evt, err := s.publishArticle(context.Background(), WikiArticle{
		DTag:    req.DTag,
		Title:   req.Title,
		Content: req.Markdown,
		ForkOf: &EventCoordinate{
			EventID:   req.ForkOfEventID,
			AuthorPub: req.ForkOfAuthorPub,
			DTag:      req.DTag,
		},
	})
	if err != nil {
		return nil, err
	}

	log.Printf("[wiki] articleFork: published d=%q event=%s forkOf=%s", req.DTag, evt.ID, req.ForkOfEventID)
	return json.Marshal(map[string]interface{}{"eventId": evt.ID, "dTag": req.DTag})
}

// articleGet returns the WoT-synthesized primary revision for a d-tag, backing the
// reader screen. Payload: {dTag}.
func (s *Service) articleGet(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		DTag string `json:"dTag"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid article.get payload: %w", err)
	}
	if req.DTag == "" {
		return nil, fmt.Errorf("wiki: dTag is required")
	}

	synth, err := Synthesize(context.Background(), s.db, s.trust, req.DTag)
	if err != nil {
		return nil, fmt.Errorf("wiki: synthesize: %w", err)
	}

	authorCount := map[string]struct{}{}
	for _, r := range synth.Revisions {
		authorCount[r.AuthorPub] = struct{}{}
	}

	resp := map[string]interface{}{
		"revisionCount": len(synth.Revisions),
		"authorCount":   len(authorCount),
	}
	if synth.Primary != nil {
		resp["primary"] = revisionToJSON(synth.Primary)
	}
	return json.Marshal(resp)
}

func revisionToJSON(r *SynthesizedRevision) map[string]interface{} {
	return map[string]interface{}{
		"eventId":   r.EventID,
		"dTag":      r.DTag,
		"authorPub": r.AuthorPub,
		"title":     r.Title,
		"content":   r.Content,
		"wotScore":  r.WotScore,
		"createdAt": time.Unix(r.CreatedAt, 0).UTC().Format(time.RFC3339),
	}
}

// getWikiVersions returns every author's current head under a d-tag, ranked by WoT
// score, matching the existing WikiVersion frontend model exactly (authorPub,
// authorNickname, dTag, content, wotScore, createdAt) — no frontend model change
// needed. Payload: {dTag}.
func (s *Service) getWikiVersions(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		DTag string `json:"dTag"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid get_wiki_versions payload: %w", err)
	}
	if req.DTag == "" {
		return nil, fmt.Errorf("wiki: dTag is required")
	}

	ctx := context.Background()
	synth, err := Synthesize(ctx, s.db, s.trust, req.DTag)
	if err != nil {
		return nil, fmt.Errorf("wiki: synthesize: %w", err)
	}

	items := make([]map[string]interface{}, 0, len(synth.Revisions))
	for _, r := range synth.Revisions {
		nickname := r.AuthorPub
		if node, err := s.db.Q.GetNodeByPub(ctx, r.AuthorPub); err == nil && node.Nickname != "" {
			nickname = node.Nickname
		}
		items = append(items, map[string]interface{}{
			"eventId":        r.EventID,
			"authorPub":      r.AuthorPub,
			"authorNickname": nickname,
			"dTag":           r.DTag,
			"title":          r.Title,
			"content":        r.Content,
			"wotScore":       r.WotScore,
			"createdAt":      time.Unix(r.CreatedAt, 0).UTC().Format(time.RFC3339),
		})
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// getPostWikiContext returns the wiki article(s) attached to a post, so the frontend
// can show that a post has been escalated to wiki — the write side (attachWikiContext)
// existed with no read counterpart until now. Response shape matches WikiBlock
// (id/author/content/wotScore) so the frontend can reuse ContextListWidget as-is.
func (s *Service) getPostWikiContext(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID string `json:"postId"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid get_post_wiki_context payload: %w", err)
	}
	if req.PostID == "" {
		return nil, fmt.Errorf("wiki: postId is required")
	}

	ctx := context.Background()
	rows, err := s.db.Q.ListPostWikiContext(ctx, req.PostID)
	if err != nil {
		return nil, fmt.Errorf("wiki: list post wiki context: %w", err)
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		synth, err := Synthesize(ctx, s.db, s.trust, row.DTag)
		if err != nil || synth.Primary == nil {
			continue
		}
		nickname := synth.Primary.AuthorPub
		if node, err := s.db.Q.GetNodeByPub(ctx, synth.Primary.AuthorPub); err == nil && node.Nickname != "" {
			nickname = node.Nickname
		}
		items = append(items, map[string]interface{}{
			"id":       synth.DTag,
			"author":   nickname,
			"content":  synth.Primary.Content,
			"wotScore": synth.Primary.WotScore,
		})
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// wikiGetDag returns the full revision DAG for a d-tag — every event ever seen (not
// just each author's current head), plus fork/defer edges — backing the multiverse
// inspector. Kept separate from get_wiki_versions, whose per-author-latest shape is a
// materially different, already-established model. Payload: {dTag}.
func (s *Service) wikiGetDag(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		DTag string `json:"dTag"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid wiki.get_dag payload: %w", err)
	}
	if req.DTag == "" {
		return nil, fmt.Errorf("wiki: dTag is required")
	}

	ctx := context.Background()
	revisions, err := s.db.Q.ListWikiRevisionsByDTag(ctx, req.DTag)
	if err != nil {
		return nil, fmt.Errorf("wiki: list revisions: %w", err)
	}

	nicknames := map[string]string{}
	wotScores := map[string]float64{}
	lastRevisionByAuthor := map[string]string{} // authorPub -> most recent event_id seen so far, for implicit revision-chain edges

	nodes := make([]map[string]interface{}, 0, len(revisions))
	edges := make([]map[string]interface{}, 0)

	for _, rev := range revisions {
		nickname, ok := nicknames[rev.AuthorPub]
		if !ok {
			nickname = rev.AuthorPub
			if node, err := s.db.Q.GetNodeByPub(ctx, rev.AuthorPub); err == nil && node.Nickname != "" {
				nickname = node.Nickname
			}
			nicknames[rev.AuthorPub] = nickname
		}

		wot, ok := wotScores[rev.AuthorPub]
		if !ok {
			wot = s.trust.CalculateOverallWoT(ctx, rev.AuthorPub)
			wotScores[rev.AuthorPub] = wot
		}

		counts, err := s.db.Q.CountWikiEndorsements(ctx, rev.EventID)
		endorseCount, debunkCount := int64(0), int64(0)
		if err == nil {
			endorseCount = asInt64(counts.EndorseCount)
			debunkCount = asInt64(counts.DebunkCount)
		}

		nodes = append(nodes, map[string]interface{}{
			"eventId":        rev.EventID,
			"authorPub":      rev.AuthorPub,
			"authorNickname": nickname,
			"title":          rev.Title,
			"content":        rev.Content,
			"wotScore":       wot,
			"endorseCount":   endorseCount,
			"debunkCount":    debunkCount,
			"createdAt":      time.Unix(rev.CreatedAt, 0).UTC().Format(time.RFC3339),
		})

		switch {
		case rev.ForkOfEventID != "":
			edges = append(edges, map[string]interface{}{"from": rev.ForkOfEventID, "to": rev.EventID, "kind": "fork"})
		case rev.DeferOfEventID != "":
			edges = append(edges, map[string]interface{}{"from": rev.DeferOfEventID, "to": rev.EventID, "kind": "defer"})
		default:
			// A plain re-edit (not a fork/defer of anyone) has no lineage tag at all.
			// Without an implicit edge, every such revision would be an isolated node —
			// besides losing the "this is my own edit history" relationship, several
			// layout algorithms (including graphview's Sugiyama) collapse unconnected
			// nodes on top of each other rather than spacing them out. ListWikiRevisionsByDTag
			// orders by created_at ASC, so the last-seen event per author here is always
			// chronologically before the current one.
			if prev, ok := lastRevisionByAuthor[rev.AuthorPub]; ok {
				edges = append(edges, map[string]interface{}{"from": prev, "to": rev.EventID, "kind": "revision"})
			}
		}
		lastRevisionByAuthor[rev.AuthorPub] = rev.EventID
	}

	return json.Marshal(map[string]interface{}{"nodes": nodes, "edges": edges})
}

func asInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

// acceptWikiVersion records the reader's explicit preference for one author's revision
// as a local direct-trust bump. Local-only for v1: it does not publish a federated
// NIP-54 defer marker. Payload: {authorPub, dTag, score} where score is 1(spam)-5
// (insightful), matching the app-wide WotRatingValue scale.
func (s *Service) acceptWikiVersion(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		AuthorPub string `json:"authorPub"`
		DTag      string `json:"dTag"`
		Score     int    `json:"score"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid accept_wiki_version payload: %w", err)
	}
	if req.AuthorPub == "" {
		return nil, fmt.Errorf("wiki: authorPub is required")
	}
	if req.Score < 1 || req.Score > 5 {
		return nil, fmt.Errorf("wiki: score must be between 1 and 5")
	}

	weight := float64(req.Score-1) / 4.0
	evalPayload, err := json.Marshal(map[string]interface{}{
		"subjectPub": req.AuthorPub,
		"tag":        "", // no per-tag category for wiki articles — feeds CalculateOverallWoT directly
		"weight":     weight,
		"source":     "wiki-accept",
	})
	if err != nil {
		return nil, err
	}
	if _, err := s.trust.Handle("trust.evaluate", evalPayload); err != nil {
		return nil, fmt.Errorf("wiki: record trust evaluation: %w", err)
	}

	return json.Marshal(map[string]interface{}{"success": true})
}

// createWikiFromPost seeds a new article from a post's content. Payload:
// {postId, title, markdown}.
func (s *Service) createWikiFromPost(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID   string `json:"postId"`
		Title    string `json:"title"`
		Markdown string `json:"markdown"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid create_wiki_from_post payload: %w", err)
	}
	if req.Title == "" || req.Markdown == "" {
		return nil, fmt.Errorf("wiki: title and markdown are required")
	}

	dTag := NormalizeSlug(req.Title)
	if dTag == "" {
		return nil, fmt.Errorf("wiki: title normalizes to an empty slug")
	}

	ctx := context.Background()
	if req.PostID != "" {
		if _, err := s.db.Q.GetPostById(ctx, req.PostID); err != nil {
			log.Printf("[wiki] createWikiFromPost: source post %q not found locally: %v", req.PostID, err)
		}
	}

	evt, err := s.publishArticle(ctx, WikiArticle{
		DTag:         dTag,
		Title:        req.Title,
		Content:      req.Markdown,
		SourcePostID: req.PostID,
	})
	if err != nil {
		return nil, err
	}

	log.Printf("[wiki] createWikiFromPost: published d=%q event=%s from post=%s", dTag, evt.ID, req.PostID)
	return json.Marshal(map[string]interface{}{"eventId": evt.ID, "dTag": dTag})
}

// attachWikiContext records (locally only, not federated) that a post's context menu
// attached a wiki article as supporting context. Payload:
// {postId, articleId(=dTag), wotRating}.
func (s *Service) attachWikiContext(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		PostID    string `json:"postId"`
		ArticleID string `json:"articleId"`
		WotRating *int64 `json:"wotRating"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid attach_wiki_context payload: %w", err)
	}
	if req.PostID == "" || req.ArticleID == "" {
		return nil, fmt.Errorf("wiki: postId and articleId are required")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("wiki: no active user")
	}

	rating := sql.NullInt64{}
	if req.WotRating != nil {
		rating = sql.NullInt64{Int64: *req.WotRating, Valid: true}
	}

	var wikiEventID string
	if head, err := s.db.Q.GetWikiArticleHead(ctx, dbgen.GetWikiArticleHeadParams{DTag: req.ArticleID, AuthorPub: me.NostrPub}); err == nil {
		wikiEventID = head.EventID
	}

	if err := s.db.Q.InsertPostWikiContext(ctx, dbgen.InsertPostWikiContextParams{
		PostEventID: req.PostID,
		DTag:        req.ArticleID,
		WikiEventID: wikiEventID,
		AttachedBy:  me.NostrPub,
		WotRating:   rating,
	}); err != nil {
		return nil, fmt.Errorf("wiki: attach context: %w", err)
	}

	return nil, nil
}

// wikiEndorse publishes an endorse/debunk NIP-32 label on a specific wiki article
// revision. Payload: {targetEventId, targetCoordinate?, value:"endorse"|"debunk", reason?}.
func (s *Service) wikiEndorse(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		TargetEventID    string `json:"targetEventId"`
		TargetCoordinate string `json:"targetCoordinate"`
		Value            string `json:"value"`
		Reason           string `json:"reason"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid wiki.endorse payload: %w", err)
	}
	value := WikiLabelValue(req.Value)
	if req.TargetEventID == "" || (value != WikiEndorse && value != WikiDebunk) {
		return nil, fmt.Errorf("wiki: targetEventId is required and value must be endorse or debunk")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("wiki: no active user")
	}

	evt := BuildWikiEndorsement(WikiEndorsement{
		TargetEventID:    req.TargetEventID,
		TargetCoordinate: req.TargetCoordinate,
		Value:            value,
		Reason:           req.Reason,
	})
	evt.PubKey = me.NostrPub
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("wiki: sign failed: %w", err)
	}

	storeWikiEndorsement(ctx, s.db, &evt, nil)
	relay.PublishToRelays(ctx, s.manager(), &evt)

	log.Printf("[wiki] wikiEndorse: published %s on target=%s event=%s", value, req.TargetEventID, evt.ID)
	return json.Marshal(map[string]interface{}{"eventId": evt.ID})
}

// wikiProposeMerge publishes a kind:818 merge request proposing that targetAuthorPub
// adopt proposedEventId (one of the caller's own already-published revisions) as an
// update to their article, built on top of baseEventId. This is the optional "publish
// back" step after a fork — the fork itself (article.fork) already published
// unconditionally under the caller's own pubkey; this just additionally asks the
// original author to review and adopt it. Payload: {targetDTag, targetAuthorPub,
// baseEventId, proposedEventId, message?}.
func (s *Service) wikiProposeMerge(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		TargetDTag      string `json:"targetDTag"`
		TargetAuthorPub string `json:"targetAuthorPub"`
		BaseEventID     string `json:"baseEventId"`
		ProposedEventID string `json:"proposedEventId"`
		Message         string `json:"message"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid wiki.propose_merge payload: %w", err)
	}
	if req.TargetDTag == "" || req.TargetAuthorPub == "" || req.BaseEventID == "" || req.ProposedEventID == "" {
		return nil, fmt.Errorf("wiki: targetDTag, targetAuthorPub, baseEventId and proposedEventId are required")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("wiki: no active user")
	}

	evt := BuildWikiMergeRequest(WikiMergeRequest{
		TargetCoordinate: EventCoordinate{AuthorPub: req.TargetAuthorPub, DTag: req.TargetDTag},
		BaseEventID:      req.BaseEventID,
		ProposedEventID:  req.ProposedEventID,
		Message:          req.Message,
	})
	evt.PubKey = me.NostrPub
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("wiki: sign failed: %w", err)
	}

	// nil onUiEvent: this is our own just-published request, mirrors publishArticle.
	storeWikiMergeRequest(ctx, s.db, &evt, nil)
	relay.PublishToRelays(ctx, s.manager(), &evt)

	log.Printf("[wiki] wikiProposeMerge: published d=%q event=%s target=%s", req.TargetDTag, evt.ID, req.TargetAuthorPub)
	return json.Marshal(map[string]interface{}{"eventId": evt.ID})
}

// wikiListMergeRequests returns merge requests either targeting the caller's own
// articles (direction=incoming) or proposed by the caller (direction=outgoing), joined
// with the base/proposed revision content so the frontend can render a diff without a
// second round trip. Payload: {direction:"incoming"|"outgoing", dTag?}.
func (s *Service) wikiListMergeRequests(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Direction string `json:"direction"`
		DTag      string `json:"dTag"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid wiki.list_merge_requests payload: %w", err)
	}
	if req.Direction != "incoming" && req.Direction != "outgoing" {
		return nil, fmt.Errorf("wiki: direction must be incoming or outgoing")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("wiki: no active user")
	}

	var rows []dbgen.WikiMergeRequest
	if req.Direction == "incoming" {
		rows, err = s.db.Q.ListIncomingMergeRequests(ctx, me.NostrPub)
	} else {
		rows, err = s.db.Q.ListOutgoingMergeRequests(ctx, me.NostrPub)
	}
	if err != nil {
		return nil, fmt.Errorf("wiki: list merge requests: %w", err)
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		if req.DTag != "" && row.TargetDTag != req.DTag {
			continue
		}

		verdict := "pending"
		if responses, err := s.db.Q.ListMergeRequestResponses(ctx, row.EventID); err == nil {
			for _, resp := range responses {
				if resp.ResponderPub == row.TargetAuthorPub {
					verdict = resp.Verdict
				}
			}
		}

		item := map[string]interface{}{
			"eventId":         row.EventID,
			"targetDTag":      row.TargetDTag,
			"targetAuthorPub": row.TargetAuthorPub,
			"proposerPub":     row.ProposerPub,
			"message":         row.Message,
			"verdict":         verdict,
			"createdAt":       time.Unix(row.CreatedAt, 0).UTC().Format(time.RFC3339),
		}
		if base, err := s.db.Q.GetWikiArticleByEventID(ctx, row.BaseEventID); err == nil {
			item["baseTitle"] = base.Title
			item["baseContent"] = base.Content
		}
		if proposed, err := s.db.Q.GetWikiArticleByEventID(ctx, row.ProposedEventID); err == nil {
			item["proposedTitle"] = proposed.Title
			item["proposedContent"] = proposed.Content
		}
		items = append(items, item)
	}

	return json.Marshal(map[string]interface{}{"items": items})
}

// wikiRespondMerge publishes a NIP-25 kind-7 reaction accepting or rejecting a merge
// request. Note this doesn't itself change any content — per NIP-54, adopting the
// proposed revision is a separate, deliberate publish (the frontend's "Apply to my
// article" action, which pre-fills WikiEditScreen from the proposed revision so the
// target author still explicitly chooses to publish it as their own new head).
// Payload: {mrEventId, verdict:"accept"|"reject"}.
func (s *Service) wikiRespondMerge(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		MrEventID string `json:"mrEventId"`
		Verdict   string `json:"verdict"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid wiki.respond_merge payload: %w", err)
	}
	if req.MrEventID == "" || (req.Verdict != "accept" && req.Verdict != "reject") {
		return nil, fmt.Errorf("wiki: mrEventId is required and verdict must be accept or reject")
	}

	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("wiki: no active user")
	}

	mr, err := s.db.Q.GetWikiMergeRequest(ctx, req.MrEventID)
	if err != nil {
		return nil, fmt.Errorf("wiki: merge request not found: %w", err)
	}

	evt := BuildWikiMergeResponse(req.MrEventID, mr.ProposerPub, req.Verdict == "accept")
	evt.PubKey = me.NostrPub
	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		return nil, fmt.Errorf("wiki: sign failed: %w", err)
	}

	storeWikiMergeResponse(ctx, s.db, &evt, nil)
	relay.PublishToRelays(ctx, s.manager(), &evt)

	log.Printf("[wiki] wikiRespondMerge: published %s on mr=%s", req.Verdict, req.MrEventID)
	return json.Marshal(map[string]interface{}{"eventId": evt.ID})
}

// wikiSaveArticle bookmarks a d-tag into the local reading library, distinct from
// authoring it. Local-only, not federated. Payload: {dTag}.
func (s *Service) wikiSaveArticle(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		DTag string `json:"dTag"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid wiki.save_article payload: %w", err)
	}
	if req.DTag == "" {
		return nil, fmt.Errorf("wiki: dTag is required")
	}
	if err := s.db.Q.SaveWikiArticle(context.Background(), req.DTag); err != nil {
		return nil, fmt.Errorf("wiki: save article: %w", err)
	}
	return json.Marshal(map[string]interface{}{"success": true})
}

// wikiUnsaveArticle removes a d-tag from the local reading library. Payload: {dTag}.
func (s *Service) wikiUnsaveArticle(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		DTag string `json:"dTag"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid wiki.unsave_article payload: %w", err)
	}
	if req.DTag == "" {
		return nil, fmt.Errorf("wiki: dTag is required")
	}
	if err := s.db.Q.UnsaveWikiArticle(context.Background(), req.DTag); err != nil {
		return nil, fmt.Errorf("wiki: unsave article: %w", err)
	}
	return json.Marshal(map[string]interface{}{"success": true})
}

// wikiListLibrary returns the caller's personal wiki library: articles they've
// authored (any d-tag they currently have a head for) and articles they've explicitly
// saved, each WoT-synthesized the same way articles.trending is. The two sets can
// overlap (you can save your own article) and are returned separately rather than
// merged/deduped, since "authored" and "saved" are different facts worth showing
// distinctly in the library UI.
func (s *Service) wikiListLibrary(payload json.RawMessage) (json.RawMessage, error) {
	ctx := context.Background()
	me, err := s.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("wiki: no active user")
	}

	authoredHeads, err := s.db.Q.ListAuthoredWikiDTags(ctx, me.NostrPub)
	if err != nil {
		return nil, fmt.Errorf("wiki: list authored: %w", err)
	}
	savedRows, err := s.db.Q.ListSavedWikiDTags(ctx)
	if err != nil {
		return nil, fmt.Errorf("wiki: list saved: %w", err)
	}

	summarize := func(dTag string) map[string]interface{} {
		synth, err := Synthesize(ctx, s.db, s.trust, dTag)
		if err != nil || synth.Primary == nil {
			return nil
		}
		return map[string]interface{}{
			"id":       synth.DTag,
			"title":    primaryTitle(synth.Primary),
			"wotScore": synth.Primary.WotScore,
		}
	}

	authored := make([]map[string]interface{}, 0, len(authoredHeads))
	for _, h := range authoredHeads {
		if item := summarize(h.DTag); item != nil {
			authored = append(authored, item)
		}
	}

	saved := make([]map[string]interface{}, 0, len(savedRows))
	for _, row := range savedRows {
		if item := summarize(row.DTag); item != nil {
			saved = append(saved, item)
		}
	}

	return json.Marshal(map[string]interface{}{"authored": authored, "saved": saved})
}

// wikiGetBacklinks surfaces two kinds of inbound reference for a d-tag in-place on the
// article, rather than requiring a trip to the full revision DAG
// (ui-ux-principles.md #6): other authors who forked/deferred to the caller's own head
// under this d-tag, and other articles (different d-tags) whose content links here via
// an Obsidian-style [[wikilink]] naming this article by d-tag or title.
// Payload: {dTag}.
func (s *Service) wikiGetBacklinks(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		DTag string `json:"dTag"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("wiki: invalid wiki.get_backlinks payload: %w", err)
	}
	if req.DTag == "" {
		return nil, fmt.Errorf("wiki: dTag is required")
	}

	ctx := context.Background()
	synth, err := Synthesize(ctx, s.db, s.trust, req.DTag)
	if err != nil {
		return nil, fmt.Errorf("wiki: synthesize: %w", err)
	}

	seen := map[string]struct{}{}
	items := make([]map[string]interface{}, 0)
	add := func(dTag, authorPub, title string) {
		key := dTag + "|" + authorPub
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		if title == "" {
			title = dTag
		}
		items = append(items, map[string]interface{}{"dTag": dTag, "authorPub": authorPub, "title": title})
	}

	title := ""
	if synth.Primary != nil {
		title = synth.Primary.Title
		coord := EventCoordinate{AuthorPub: synth.Primary.AuthorPub, DTag: req.DTag}.String()
		forkRows, err := s.db.Q.ListForkBacklinks(ctx, dbgen.ListForkBacklinksParams{
			ForkOfCoordinate:  coord,
			DeferOfCoordinate: coord,
		})
		if err == nil {
			for _, row := range forkRows {
				add(row.DTag, row.AuthorPub, row.Title)
			}
		}
	}

	linkRows, err := s.db.Q.ListWikilinkBacklinks(ctx, dbgen.ListWikilinkBacklinksParams{
		DTag:    req.DTag,
		Column2: sql.NullString{String: req.DTag, Valid: true},
		Column3: sql.NullString{String: title, Valid: title != ""},
	})
	if err == nil {
		for _, row := range linkRows {
			add(row.DTag, row.AuthorPub, row.Title)
		}
	}

	return json.Marshal(map[string]interface{}{"items": items})
}
