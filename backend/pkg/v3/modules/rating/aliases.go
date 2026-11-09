package rating

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	// KindAlias is one permanent, public declaration that two literal tags name
	// the same community. It is not a canonical-name assertion.
	KindAlias = 8804
	// KindAliasWithdrawal refers to one original kind-8804 event id. It never
	// deletes either event and never withdraws another signer's declaration.
	KindAliasWithdrawal  = 8805
	aliasSuggestionFloor = 0.1
)

type DeclareAliasRequest struct {
	TagA string `json:"tagA"`
	TagB string `json:"tagB"`
}

type DeclareAliasResponse struct {
	Alias     repository.TagAlias `json:"alias"`
	Published bool                `json:"published"`
}

type AliasesForRequest struct {
	Tag string `json:"tag"`
}

type AliasEntry struct {
	EventID           string  `json:"eventId"`
	OtherTag          string  `json:"otherTag"`
	DeclarerPubkey    string  `json:"declarerPubkey"`
	CreatedAt         int64   `json:"createdAt"`
	WithdrawnBy       string  `json:"withdrawnBy,omitempty"`
	LocalState        string  `json:"localState"`
	PublicationStatus string  `json:"publicationStatus"`
	AliasingScore     float64 `json:"aliasingScore"`
}

type AliasesForResponse struct {
	Aliases []AliasEntry `json:"aliases"`
}

type AliasConflict struct {
	Kind string `json:"kind"`
	Tag  string `json:"tag"`
}

type AliasGroup struct {
	Members        []string `json:"members"`
	DisplayTag     string   `json:"displayTag,omitempty"`
	DeclarationIDs []string `json:"declarationIds"`
	BlockedTags    []string `json:"blockedTags"`
	// Key is exact-membership identity used by the future storage consumer and
	// local display/retention settings; it is independent of DisplayTag.
	Key string `json:"key"`
}

type AliasSuggestion struct {
	TagA            string                `json:"tagA"`
	TagB            string                `json:"tagB"`
	DeclarationIDs  []string              `json:"declarationIds"`
	StrongestScore  float64               `json:"strongestScore"`
	DeclarerCount   int                   `json:"declarerCount"`
	LatestAt        int64                 `json:"latestAt"`
	Declarations    []repository.TagAlias `json:"declarations"`
	Conflicts       []AliasConflict       `json:"conflicts"`
	ResultingGroups []AliasGroup          `json:"resultingGroups"`
	WantTags        []string              `json:"wantTags"`
}

type AliasOverviewRequest struct {
	Tag string `json:"tag"`
}
type AliasOverviewResponse struct {
	Declarations []repository.TagAlias           `json:"declarations"`
	Suggestions  []AliasSuggestion               `json:"suggestions"`
	Dismissed    []AliasSuggestion               `json:"dismissed"`
	Groups       []AliasGroup                    `json:"groups"`
	Withdrawals  []repository.TagAliasWithdrawal `json:"withdrawals"`
}

type AliasPreviewRequest struct {
	EventIDs   []string `json:"eventIds"`
	PinnedTags []string `json:"pinnedTags"`
}
type AliasPreviewResponse struct {
	Groups    []AliasGroup    `json:"groups"`
	Conflicts []AliasConflict `json:"conflicts"`
	WantTags  []string        `json:"wantTags"`
	Key       string          `json:"key"`
}
type AcceptAliasesRequest struct {
	EventIDs        []string `json:"eventIds"`
	PinnedTags      []string `json:"pinnedTags"`
	ConfirmGroupKey string   `json:"confirmGroupKey"`
}
type AcceptAliasesResponse struct {
	Accepted  bool            `json:"accepted"`
	Conflicts []AliasConflict `json:"conflicts"`
}
type AliasPairActionRequest struct {
	EventIDs []string `json:"eventIds"`
}
type AliasPairDismissUndoRequest struct {
	TagA string `json:"tagA"`
	TagB string `json:"tagB"`
}
type WithdrawAliasRequest struct {
	EventID string `json:"eventId"`
}
type WithdrawAliasResponse struct {
	Declaration repository.TagAlias `json:"declaration"`
	Published   bool                `json:"published"`
}
type SetAliasDisplayRequest struct {
	Members    []string `json:"members"`
	DisplayTag string   `json:"displayTag"`
}

func normalizeAliasTag(s string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#")))
}

func canonicalAliasPair(a, b string) (string, string) {
	if b < a {
		return b, a
	}
	return a, b
}

func validatedAliasEvent(evt *nostr.Event, expectedKind int) (string, string, bool) {
	if evt == nil || evt.Kind != expectedKind {
		return "", "", false
	}
	ok, err := evt.CheckSignature()
	if err != nil || !ok || evt.ID == "" || evt.PubKey == "" {
		return "", "", false
	}
	tags := []string{}
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "t" {
			tags = append(tags, normalizeAliasTag(tag[1]))
		}
	}
	if len(tags) != 2 || tags[0] == "" || tags[1] == "" || tags[0] == tags[1] {
		return "", "", false
	}
	a, b := canonicalAliasPair(tags[0], tags[1])
	return a, b, true
}

func (r *Rating) handleDeclareAlias(ctx context.Context, req DeclareAliasRequest) (DeclareAliasResponse, error) {
	a, b := canonicalAliasPair(normalizeAliasTag(req.TagA), normalizeAliasTag(req.TagB))
	if a == "" || b == "" {
		return DeclareAliasResponse{}, fmt.Errorf("rating: both tags are required")
	}
	if a == b {
		return DeclareAliasResponse{}, fmt.Errorf("rating: tag cannot alias itself (%q)", a)
	}
	st := r.snapshot()
	if st.ratings == nil || st.identity == nil {
		return DeclareAliasResponse{}, fmt.Errorf("rating: no store configured")
	}
	evt := nostr.Event{PubKey: st.self, Kind: KindAlias, CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Tags: nostr.Tags{{"t", a}, {"t", b}}}
	if err := st.identity.Sign(&evt); err != nil {
		return DeclareAliasResponse{}, fmt.Errorf("rating: sign alias: %w", err)
	}
	before, err := r.currentGroupsTouching(ctx, []string{a, b})
	if err != nil {
		return DeclareAliasResponse{}, err
	}
	alias := repository.TagAlias{EventID: evt.ID, TagA: a, TagB: b,
		DeclarerPubkey: st.self, CreatedAt: int64(evt.CreatedAt),
		LocalState: repository.AliasStateAccepted, PublicationStatus: "unpublished"}
	if err := st.ratings.SaveAliasDeclaration(ctx, alias); err != nil {
		return DeclareAliasResponse{}, fmt.Errorf("rating: save alias: %w", err)
	}
	if err := st.ratings.SetAliasLocalState(ctx, evt.ID, repository.AliasStateAccepted); err != nil {
		return DeclareAliasResponse{}, fmt.Errorf("rating: accept own alias: %w", err)
	}
	published := true
	if err := st.publish.Publish(ctx, evt); err != nil {
		published = false
	} else {
		alias.PublicationStatus = "published"
		if err := st.ratings.SetAliasPublication(ctx, evt.ID, "published"); err != nil {
			return DeclareAliasResponse{}, fmt.Errorf("rating: record alias publication: %w", err)
		}
	}
	if err := r.aliasMembershipChanged(ctx, before, a, b); err != nil {
		return DeclareAliasResponse{}, fmt.Errorf("rating: accepted declaration and evidence saved, but storage policy reconciliation failed: %w", err)
	}
	return DeclareAliasResponse{Alias: alias, Published: published}, nil
}

func (r *Rating) ingestAlias(ctx module.Context, evt *nostr.Event) error {
	a, b, ok := validatedAliasEvent(evt, KindAlias)
	if !ok {
		return nil
	}
	st := r.snapshot()
	if st.ratings == nil {
		return nil
	}
	// SaveDeclaration is insertion-only and local decisions live in another
	// table: live delivery, backfill, and replay share this idempotent path.
	return st.ratings.SaveAliasDeclaration(ctx, repository.TagAlias{
		EventID: evt.ID, TagA: a, TagB: b, DeclarerPubkey: evt.PubKey,
		CreatedAt: int64(evt.CreatedAt), LocalState: repository.AliasStatePending,
		PublicationStatus: "received",
	})
}

func (r *Rating) ingestAliasWithdrawal(ctx module.Context, evt *nostr.Event) error {
	a, b, ok := validatedAliasEvent(evt, KindAliasWithdrawal)
	if !ok {
		return nil
	}
	original := evt.Tags.Find("e")
	if len(original) < 2 || original[1] == "" {
		return nil
	}
	st := r.snapshot()
	if st.ratings == nil {
		return nil
	}
	if existing, err := st.ratings.AliasDeclaration(ctx, original[1]); err == nil {
		if existing.DeclarerPubkey != evt.PubKey || existing.TagA != a || existing.TagB != b {
			return nil // forged cross-signer or cross-pair withdrawal
		}
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	before, err := r.currentGroupsTouching(ctx, []string{a, b})
	if err != nil {
		return err
	}
	if err := st.ratings.SaveAliasWithdrawal(ctx, repository.TagAliasWithdrawal{
		EventID: evt.ID, OriginalEventID: original[1], TagA: a, TagB: b,
		WithdrawerPubkey: evt.PubKey, CreatedAt: int64(evt.CreatedAt),
	}); err != nil {
		return err
	}
	return r.aliasMembershipChanged(ctx, before, a, b)
}

// QueryAliasesFor retains the old raw consumer seam. New consumers use
// ResolveAliasGroup rather than deriving trust or acceptance from raw rows.
func (r *Rating) QueryAliasesFor(ctx context.Context, tag string) ([]repository.TagAlias, error) {
	st := r.snapshot()
	if st.ratings == nil {
		return []repository.TagAlias{}, nil
	}
	return st.ratings.ListAliases(ctx, normalizeAliasTag(tag))
}

func (r *Rating) handleAliasesFor(ctx context.Context, req AliasesForRequest) (AliasesForResponse, error) {
	tag := normalizeAliasTag(req.Tag)
	if tag == "" {
		return AliasesForResponse{}, fmt.Errorf("rating: tag is required")
	}
	rows, err := r.QueryAliasesFor(ctx, tag)
	if err != nil {
		return AliasesForResponse{}, fmt.Errorf("rating: list aliases for %q: %w", tag, err)
	}
	out := make([]AliasEntry, 0, len(rows))
	for _, row := range rows {
		other := row.TagA
		if other == tag {
			other = row.TagB
		}
		out = append(out, AliasEntry{EventID: row.EventID, OtherTag: other,
			DeclarerPubkey: row.DeclarerPubkey, CreatedAt: row.CreatedAt,
			WithdrawnBy: row.WithdrawnBy, LocalState: row.LocalState,
			PublicationStatus: row.PublicationStatus,
			AliasingScore:     r.aliasingScore(row.DeclarerPubkey, row.TagA, row.TagB)})
	}
	return AliasesForResponse{Aliases: out}, nil
}

// ResolveAliasGroup is the one cross-module accepted-group resolver. It returns
// the deterministic sorted transitive closure including the normalized input,
// or a singleton when no accepted, unwithdrawn edge touches it. Lexical order is
// only a stable identity, never a preferred display tag.
func (r *Rating) ResolveAliasGroup(ctx context.Context, tag string) ([]string, error) {
	tag = normalizeAliasTag(tag)
	if tag == "" {
		return []string{}, nil
	}
	st := r.snapshot()
	if st.ratings == nil {
		return []string{tag}, nil
	}
	decls, err := st.ratings.ListAliasDeclarations(ctx)
	if err != nil {
		return nil, err
	}
	groups := aliasGroups(decls, nil, nil, nil, nil)
	for _, group := range groups {
		for _, member := range group.Members {
			if member == tag {
				return append([]string(nil), group.Members...), nil
			}
		}
	}
	return []string{tag}, nil
}

func aliasGroupKey(members []string) string {
	encoded, _ := json.Marshal(members) // string slices cannot fail JSON encoding
	return string(encoded)
}

// acceptedOverride simulates preview acceptance without writing local state.
func aliasGroups(decls []repository.TagAlias, acceptedOverride map[string]bool, displays map[string]string, blocked []string, touched map[string]bool) []AliasGroup {
	adj := map[string]map[string]bool{}
	for _, d := range decls {
		accepted := d.LocalState == repository.AliasStateAccepted
		if acceptedOverride != nil && acceptedOverride[d.EventID] {
			accepted = true
		}
		if !accepted || d.WithdrawnBy != "" {
			continue
		}
		if adj[d.TagA] == nil {
			adj[d.TagA] = map[string]bool{}
		}
		if adj[d.TagB] == nil {
			adj[d.TagB] = map[string]bool{}
		}
		adj[d.TagA][d.TagB], adj[d.TagB][d.TagA] = true, true
	}
	visited := map[string]bool{}
	groups := []AliasGroup{}
	for start := range adj {
		if visited[start] {
			continue
		}
		queue, members := []string{start}, []string{}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if visited[cur] {
				continue
			}
			visited[cur] = true
			members = append(members, cur)
			for next := range adj[cur] {
				if !visited[next] {
					queue = append(queue, next)
				}
			}
		}
		sort.Strings(members)
		memberSet := map[string]bool{}
		include := touched == nil || len(touched) == 0
		for _, member := range members {
			memberSet[member] = true
			if touched != nil && touched[member] {
				include = true
			}
		}
		if !include {
			continue
		}
		group := AliasGroup{Members: members, DeclarationIDs: []string{}, BlockedTags: []string{}}
		group.Key = aliasGroupKey(members)
		if displays != nil {
			group.DisplayTag = displays[group.Key]
		}
		for _, d := range decls {
			accepted := d.LocalState == repository.AliasStateAccepted || (acceptedOverride != nil && acceptedOverride[d.EventID])
			if accepted && d.WithdrawnBy == "" && memberSet[d.TagA] && memberSet[d.TagB] {
				group.DeclarationIDs = append(group.DeclarationIDs, d.EventID)
			}
		}
		sort.Strings(group.DeclarationIDs)
		for _, tag := range blocked {
			if memberSet[tag] {
				group.BlockedTags = append(group.BlockedTags, tag)
			}
		}
		sort.Strings(group.BlockedTags)
		groups = append(groups, group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Key < groups[j].Key })
	return groups
}

func blendedAliasingExpertise(engineScore func(string, string) (float64, bool), declarer, tag string) (float64, bool) {
	global, hasGlobal := engineScore("fn:aliasing", declarer)
	local, hasLocal := engineScore("fn:aliasing:"+tag, declarer)
	switch {
	case hasGlobal && hasLocal:
		return (global + local) / 2, true
	case hasLocal:
		return local, true
	default:
		return global, hasGlobal
	}
}

func (r *Rating) aliasingScore(declarer, a, b string) float64 {
	st := r.snapshot()
	if st.engine == nil {
		return 0
	}
	score := func(tag, person string) (float64, bool) { return st.engine.GetScore(tag, person) }
	sa, oka := blendedAliasingExpertise(score, declarer, a)
	sb, okb := blendedAliasingExpertise(score, declarer, b)
	if !oka {
		sa = 0
	}
	if !okb {
		sb = 0
	}
	if sa < sb {
		return sa
	}
	return sb
}

func (r *Rating) suggestions(decls []repository.TagAlias, dismissed bool) []AliasSuggestion {
	type aggregate struct {
		rows      []repository.TagAlias
		strongest float64
		latest    int64
		declarers map[string]bool
		accepted  bool
	}
	byPair := map[string]*aggregate{}
	dismissedPairs := map[string]bool{}
	acceptedPairs := map[string]bool{}
	for _, d := range decls {
		if d.LocalState == repository.AliasStateDismissed {
			dismissedPairs[d.TagA+"\x00"+d.TagB] = true
		}
		if d.LocalState == repository.AliasStateAccepted && d.WithdrawnBy == "" {
			acceptedPairs[d.TagA+"\x00"+d.TagB] = true
		}
	}
	for _, d := range decls {
		if d.WithdrawnBy != "" || acceptedPairs[d.TagA+"\x00"+d.TagB] {
			continue
		}
		if d.LocalState == repository.AliasStateAccepted {
			byPair[d.TagA+"\x00"+d.TagB] = &aggregate{accepted: true}
			continue
		}
		if d.LocalState == repository.AliasStateRemoved {
			continue
		}
		if (d.LocalState == repository.AliasStateDismissed) != dismissed {
			continue
		}
		d.AliasingScore = r.aliasingScore(d.DeclarerPubkey, d.TagA, d.TagB)
		d.EndpointScores = map[string]float64{}
		st := r.snapshot()
		if st.engine != nil {
			score := func(tag, person string) (float64, bool) { return st.engine.GetScore(tag, person) }
			d.EndpointScores[d.TagA], _ = blendedAliasingExpertise(score, d.DeclarerPubkey, d.TagA)
			d.EndpointScores[d.TagB], _ = blendedAliasingExpertise(score, d.DeclarerPubkey, d.TagB)
		}
		key := d.TagA + "\x00" + d.TagB
		agg := byPair[key]
		if agg == nil || agg.accepted {
			agg = &aggregate{declarers: map[string]bool{}}
			byPair[key] = agg
		}
		agg.rows = append(agg.rows, d)
		agg.declarers[d.DeclarerPubkey] = true
		if d.AliasingScore > agg.strongest {
			agg.strongest = d.AliasingScore
		}
		if d.CreatedAt > agg.latest {
			agg.latest = d.CreatedAt
		}
	}
	out := []AliasSuggestion{}
	for pair, agg := range byPair {
		if !dismissed && dismissedPairs[pair] {
			continue
		}
		if agg.accepted || len(agg.rows) == 0 || agg.strongest < aliasSuggestionFloor {
			continue
		}
		parts := strings.Split(pair, "\x00")
		sort.Slice(agg.rows, func(i, j int) bool { return agg.rows[i].EventID < agg.rows[j].EventID })
		s := AliasSuggestion{TagA: parts[0], TagB: parts[1], Declarations: agg.rows,
			StrongestScore: agg.strongest, DeclarerCount: len(agg.declarers), LatestAt: agg.latest,
			DeclarationIDs: []string{}, ResultingGroups: []AliasGroup{}, WantTags: []string{}, Conflicts: []AliasConflict{}}
		for _, d := range agg.rows {
			s.DeclarationIDs = append(s.DeclarationIDs, d.EventID)
		}
		sort.Strings(s.DeclarationIDs)
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StrongestScore != out[j].StrongestScore {
			return out[i].StrongestScore > out[j].StrongestScore
		}
		if out[i].DeclarerCount != out[j].DeclarerCount {
			return out[i].DeclarerCount > out[j].DeclarerCount
		}
		if out[i].LatestAt != out[j].LatestAt {
			return out[i].LatestAt > out[j].LatestAt
		}
		return out[i].TagA+out[i].TagB < out[j].TagA+out[j].TagB
	})
	return out
}

func stringsSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		out[value] = true
	}
	return out
}

func (r *Rating) aliasPreview(ctx context.Context, req AliasPreviewRequest) (AliasPreviewResponse, error) {
	st := r.snapshot()
	if st.ratings == nil {
		return AliasPreviewResponse{}, fmt.Errorf("rating: no store configured")
	}
	decls, err := st.ratings.ListAliasDeclarations(ctx)
	if err != nil {
		return AliasPreviewResponse{}, err
	}
	ids := stringsSet(req.EventIDs)
	if len(ids) == 0 {
		return AliasPreviewResponse{}, fmt.Errorf("rating: declarationIds are required")
	}
	// Only declarations that are currently in the visible suggestion may be
	// accepted. Merely knowing a future/raw event id is not consent.
	eligible := map[string]bool{}
	for _, s := range r.suggestions(decls, false) {
		for _, id := range s.DeclarationIDs {
			eligible[id] = true
		}
	}
	touched := map[string]bool{}
	for _, d := range decls {
		if !ids[d.EventID] {
			continue
		}
		if !eligible[d.EventID] {
			return AliasPreviewResponse{}, fmt.Errorf("rating: declaration %s is not a current suggestion", d.EventID)
		}
		touched[d.TagA], touched[d.TagB] = true, true
	}
	blocked, err := st.notes.ListBlockedTags(ctx)
	if err != nil {
		return AliasPreviewResponse{}, err
	}
	displays, err := st.ratings.ListAliasDisplays(ctx)
	if err != nil {
		return AliasPreviewResponse{}, err
	}
	groups := aliasGroups(decls, ids, displays, blocked, touched)
	pins := stringsSet(req.PinnedTags)
	conflicts := []AliasConflict{}
	wants := map[string]bool{}
	keys := []string{}
	for _, group := range groups {
		keys = append(keys, group.Key)
		for _, member := range group.Members {
			wants[member] = true
			if pins[member] {
				for _, blockedTag := range group.BlockedTags {
					conflicts = append(conflicts, AliasConflict{Kind: "block-pin", Tag: blockedTag})
				}
			}
		}
	}
	sort.Slice(conflicts, func(i, j int) bool { return conflicts[i].Tag < conflicts[j].Tag })
	wantTags := []string{}
	for tag := range wants {
		wantTags = append(wantTags, tag)
	}
	sort.Strings(wantTags)
	sort.Strings(keys)
	return AliasPreviewResponse{Groups: groups, Conflicts: conflicts, WantTags: wantTags,
		Key: strings.Join(keys, "\x1e")}, nil
}

func (r *Rating) handleAliasPreview(ctx context.Context, req AliasPreviewRequest) (AliasPreviewResponse, error) {
	return r.aliasPreview(ctx, req)
}

func (r *Rating) handleAcceptAliases(ctx context.Context, req AcceptAliasesRequest) (AcceptAliasesResponse, error) {
	preview, err := r.aliasPreview(ctx, AliasPreviewRequest{EventIDs: req.EventIDs, PinnedTags: req.PinnedTags})
	if err != nil {
		return AcceptAliasesResponse{}, err
	}
	if preview.Key != req.ConfirmGroupKey {
		return AcceptAliasesResponse{}, fmt.Errorf("rating: alias preview changed; review the new group before accepting")
	}
	if len(preview.Conflicts) > 0 {
		return AcceptAliasesResponse{Accepted: false, Conflicts: preview.Conflicts}, nil
	}
	st := r.snapshot()
	decls, err := st.ratings.ListAliasDeclarations(ctx)
	if err != nil {
		return AcceptAliasesResponse{}, err
	}
	touched := []string{}
	for _, id := range req.EventIDs {
		for _, d := range decls {
			if d.EventID == id {
				touched = append(touched, d.TagA, d.TagB)
			}
		}
	}
	before := groupsTouching(decls, touched)
	r.mutateMu.Lock()
	defer r.mutateMu.Unlock()
	// Revalidate after taking the mutation lock: trust/live ingest cannot forge
	// consent, but a simultaneous withdrawal must not race a stale preview.
	for _, id := range req.EventIDs {
		d, err := st.ratings.AliasDeclaration(ctx, id)
		if err != nil || d.WithdrawnBy != "" {
			return AcceptAliasesResponse{}, fmt.Errorf("rating: declaration %s changed before acceptance", id)
		}
		if err := st.ratings.SetAliasLocalState(ctx, id, repository.AliasStateAccepted); err != nil {
			return AcceptAliasesResponse{}, err
		}
	}
	if err := r.aliasMembershipChanged(ctx, before, touched...); err != nil {
		return AcceptAliasesResponse{}, fmt.Errorf("rating: accepted choices and evidence saved, but storage policy reconciliation failed: %w", err)
	}
	return AcceptAliasesResponse{Accepted: true, Conflicts: []AliasConflict{}}, nil
}

func (r *Rating) handleDismissAliases(ctx context.Context, req AliasPairActionRequest) error {
	st := r.snapshot()
	decls, err := st.ratings.ListAliasDeclarations(ctx)
	if err != nil {
		return err
	}
	eligible := map[string]bool{}
	for _, s := range r.suggestions(decls, false) {
		for _, id := range s.DeclarationIDs {
			eligible[id] = true
		}
	}
	for _, id := range req.EventIDs {
		if !eligible[id] {
			return fmt.Errorf("rating: declaration %s is not a pending suggestion", id)
		}
		if err := st.ratings.SetAliasLocalState(ctx, id, repository.AliasStateDismissed); err != nil {
			return err
		}
	}
	return nil
}

func (r *Rating) handleUndoDismissAlias(ctx context.Context, req AliasPairDismissUndoRequest) error {
	a, b := canonicalAliasPair(normalizeAliasTag(req.TagA), normalizeAliasTag(req.TagB))
	st := r.snapshot()
	decls, err := st.ratings.ListAliasDeclarations(ctx)
	if err != nil {
		return err
	}
	for _, d := range decls {
		if d.TagA == a && d.TagB == b && d.LocalState == repository.AliasStateDismissed {
			if err := st.ratings.SetAliasLocalState(ctx, d.EventID, repository.AliasStatePending); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Rating) handleRemoveAliases(ctx context.Context, req AliasPairActionRequest) error {
	st := r.snapshot()
	before, err := r.currentGroupsTouching(ctx, aliasPairTags(st, ctx, req.EventIDs))
	if err != nil {
		return err
	}
	for _, id := range req.EventIDs {
		d, err := st.ratings.AliasDeclaration(ctx, id)
		if err != nil {
			return err
		}
		if d.LocalState != repository.AliasStateAccepted {
			return fmt.Errorf("rating: declaration %s is not accepted", id)
		}
		// Deliberately no network publication: withdrawing a foreign declaration
		// would be a protocol lie; own signed withdrawal is the separate op below.
		if err := st.ratings.SetAliasLocalState(ctx, id, repository.AliasStateRemoved); err != nil {
			return err
		}
	}
	return r.aliasMembershipChanged(ctx, before, aliasPairTags(st, ctx, req.EventIDs)...)
}

func (r *Rating) handleUndoRemoveAliases(ctx context.Context, req AliasPairActionRequest) error {
	st := r.snapshot()
	tags := aliasPairTags(st, ctx, req.EventIDs)
	before, err := r.currentGroupsTouching(ctx, tags)
	if err != nil {
		return err
	}
	for _, id := range req.EventIDs {
		d, err := st.ratings.AliasDeclaration(ctx, id)
		if err != nil {
			return err
		}
		if d.LocalState != repository.AliasStateRemoved {
			continue
		}
		restore := d.PreviousState
		if restore != repository.AliasStateAccepted && restore != repository.AliasStatePending {
			restore = repository.AliasStateAccepted
		}
		if err := st.ratings.SetAliasLocalState(ctx, id, restore); err != nil {
			return err
		}
	}
	return r.aliasMembershipChanged(ctx, before, tags...)
}

func (r *Rating) handleWithdrawAlias(ctx context.Context, req WithdrawAliasRequest) (WithdrawAliasResponse, error) {
	st := r.snapshot()
	d, err := st.ratings.AliasDeclaration(ctx, req.EventID)
	if err != nil {
		return WithdrawAliasResponse{}, err
	}
	if d.DeclarerPubkey != st.self || strings.HasPrefix(d.EventID, "legacy:") {
		return WithdrawAliasResponse{}, fmt.Errorf("rating: only the original signed declaration's declarer can withdraw it")
	}
	before, err := r.currentGroupsTouching(ctx, []string{d.TagA, d.TagB})
	if err != nil {
		return WithdrawAliasResponse{}, err
	}
	evt := nostr.Event{PubKey: st.self, Kind: KindAliasWithdrawal, CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Tags: nostr.Tags{{"e", d.EventID}, {"t", d.TagA}, {"t", d.TagB}}}
	if err := st.identity.Sign(&evt); err != nil {
		return WithdrawAliasResponse{}, fmt.Errorf("rating: sign withdrawal: %w", err)
	}
	withdrawal := repository.TagAliasWithdrawal{EventID: evt.ID, OriginalEventID: d.EventID,
		TagA: d.TagA, TagB: d.TagB, WithdrawerPubkey: st.self, CreatedAt: int64(evt.CreatedAt),
		PublicationStatus: "unpublished"}
	if err := st.ratings.SaveAliasWithdrawal(ctx, withdrawal); err != nil {
		return WithdrawAliasResponse{}, err
	}
	if d.LocalState == repository.AliasStateAccepted {
		if err := st.ratings.SetAliasLocalState(ctx, d.EventID, repository.AliasStateRemoved); err != nil {
			return WithdrawAliasResponse{}, err
		}
	}
	published := st.publish.Publish(ctx, evt) == nil
	if published {
		if err := st.ratings.SetAliasWithdrawalPublication(ctx, evt.ID, "published"); err != nil {
			return WithdrawAliasResponse{}, err
		}
	}
	d.WithdrawnBy, d.WithdrawnAt = evt.ID, int64(evt.CreatedAt)
	d.LocalState = repository.AliasStateRemoved
	if err := r.aliasMembershipChanged(ctx, before, d.TagA, d.TagB); err != nil {
		return WithdrawAliasResponse{}, fmt.Errorf("rating: withdrawal and alias evidence saved, but storage policy reconciliation failed: %w", err)
	}
	return WithdrawAliasResponse{Declaration: d, Published: published}, nil
}

// AliasDisplayForGroup returns only an explicit local choice for the exact
// accepted membership. There is deliberately no lexical/preferred fallback.
func (r *Rating) AliasDisplayForGroup(ctx context.Context, members []string) (string, error) {
	st := r.snapshot()
	if st.ratings == nil {
		return "", nil
	}
	displays, err := st.ratings.ListAliasDisplays(ctx)
	if err != nil {
		return "", err
	}
	members = append([]string(nil), members...)
	sort.Strings(members)
	return displays[aliasGroupKey(members)], nil
}

func (r *Rating) handleSetAliasDisplay(ctx context.Context, req SetAliasDisplayRequest) error {
	if len(req.Members) == 0 {
		return fmt.Errorf("rating: group members are required")
	}
	members := append([]string(nil), req.Members...)
	for i := range members {
		members[i] = normalizeAliasTag(members[i])
	}
	sort.Strings(members)
	for i := range members {
		if members[i] == "" || (i > 0 && members[i] == members[i-1]) {
			return fmt.Errorf("rating: group members must be distinct tags")
		}
	}
	resolved, err := r.ResolveAliasGroup(ctx, members[0])
	if err != nil {
		return err
	}
	if aliasGroupKey(resolved) != aliasGroupKey(members) {
		return fmt.Errorf("rating: display choice must name the complete current accepted group")
	}
	replacement := normalizeAliasTag(req.DisplayTag)
	if replacement != "" {
		found := false
		for _, member := range members {
			found = found || member == replacement
		}
		if !found {
			return fmt.Errorf("rating: display spelling must be an exact group member")
		}
	}
	return r.snapshot().ratings.SetAliasDisplay(ctx, aliasGroupKey(members), replacement)
}

func (r *Rating) handleAliasOverview(ctx context.Context, req AliasOverviewRequest) (AliasOverviewResponse, error) {
	st := r.snapshot()
	decls, err := st.ratings.ListAliasDeclarations(ctx)
	if err != nil {
		return AliasOverviewResponse{}, err
	}
	tag := normalizeAliasTag(req.Tag)
	touched := map[string]bool{}
	filtered := []repository.TagAlias{}
	for _, d := range decls {
		if tag == "" || d.TagA == tag || d.TagB == tag {
			d.AliasingScore = r.aliasingScore(d.DeclarerPubkey, d.TagA, d.TagB)
			d.EndpointScores = map[string]float64{}
			if st.engine != nil {
				score := func(axis, person string) (float64, bool) { return st.engine.GetScore(axis, person) }
				d.EndpointScores[d.TagA], _ = blendedAliasingExpertise(score, d.DeclarerPubkey, d.TagA)
				d.EndpointScores[d.TagB], _ = blendedAliasingExpertise(score, d.DeclarerPubkey, d.TagB)
			}
			filtered = append(filtered, d)
			touched[d.TagA], touched[d.TagB] = true, true
		}
	}
	blocked, err := st.notes.ListBlockedTags(ctx)
	if err != nil {
		return AliasOverviewResponse{}, err
	}
	displays, err := st.ratings.ListAliasDisplays(ctx)
	if err != nil {
		return AliasOverviewResponse{}, err
	}
	groups := aliasGroups(decls, nil, displays, blocked, touched)
	withdrawals, err := st.ratings.ListAliasWithdrawals(ctx)
	if err != nil {
		return AliasOverviewResponse{}, err
	}
	out := AliasOverviewResponse{Declarations: filtered, Suggestions: r.suggestions(filtered, false),
		Dismissed: r.suggestions(filtered, true), Groups: groups, Withdrawals: withdrawals}
	// Previews are data, not unsolicited acceptance: the sheet uses them to
	// disclose resulting membership, conflicts and network expansion up front.
	for _, list := range [][]AliasSuggestion{out.Suggestions, out.Dismissed} {
		for i := range list {
			preview, err := r.aliasPreview(ctx, AliasPreviewRequest{EventIDs: list[i].DeclarationIDs})
			if err == nil {
				list[i].ResultingGroups, list[i].Conflicts, list[i].WantTags = preview.Groups, preview.Conflicts, preview.WantTags
			}
		}
	}
	return out, nil
}
