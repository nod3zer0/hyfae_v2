package moderation

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

type curatedListBody struct {
	Name           string                           `json:"name"`
	Scope          string                           `json:"scope"`
	Policy         string                           `json:"policy"`
	ForkedFrom     string                           `json:"forkedFrom,omitempty"`
	ParentRevision string                           `json:"parentRevision,omitempty"`
	Entries        []repository.ModerationListEntry `json:"entries"`
}

type CuratedListView struct {
	Author          string                           `json:"author"`
	ListID          string                           `json:"listId"`
	Name            string                           `json:"name"`
	Scope           string                           `json:"scope"`
	Policy          string                           `json:"policy"`
	ForkedFrom      string                           `json:"forkedFrom,omitempty"`
	RevisionEventID string                           `json:"revisionEventId"`
	UpdatedAt       int64                            `json:"updatedAt"`
	Entries         []repository.ModerationListEntry `json:"entries"`
	Subscription    string                           `json:"subscription,omitempty"`
}

type CuratedListRevision struct {
	EventID        string                           `json:"eventId"`
	ParentRevision string                           `json:"parentRevision,omitempty"`
	CreatedAt      int64                            `json:"createdAt"`
	Entries        []repository.ModerationListEntry `json:"entries"`
}

type ModerationProposal struct {
	EventID       string `json:"eventId"`
	Author        string `json:"author"`
	ListAuthor    string `json:"listAuthor,omitempty"`
	ListID        string `json:"listId,omitempty"`
	ReportEventID string `json:"reportEventId"`
	SubjectPubkey string `json:"subjectPubkey"`
	Action        string `json:"action"`
	Reason        string `json:"reason"`
	CreatedAt     int64  `json:"createdAt"`
}

type ModerationDecision struct {
	EventID    string `json:"eventId"`
	ProposalID string `json:"proposalId"`
	Curator    string `json:"curator"`
	Accept     bool   `json:"accept"`
	Note       string `json:"note"`
	CreatedAt  int64  `json:"createdAt"`
}

type CuratedListProposalView struct {
	Proposal ModerationProposal  `json:"proposal"`
	Decision *ModerationDecision `json:"decision,omitempty"`
}

type CuratedListDetailResponse struct {
	List      CuratedListView           `json:"list"`
	Revisions []CuratedListRevision     `json:"revisions"`
	Proposals []CuratedListProposalView `json:"proposals"`
}

type CuratedListSaveRequest struct {
	ListID       string `json:"listId"`
	Name         string `json:"name"`
	Scope        string `json:"scope"`
	Policy       string `json:"policy"`
	ForkedAuthor string `json:"forkedAuthor"`
	ForkedListID string `json:"forkedListId"`
}

type CuratedListSaveResponse struct {
	List      CuratedListView `json:"list"`
	Published bool            `json:"published"`
}

type CuratedListGetRequest struct {
	Author string `json:"author"`
	ListID string `json:"listId"`
}

type CuratedListIndexResponse struct {
	Items []CuratedListView `json:"items"`
}

type CuratedListProposeRequest struct {
	Author        string `json:"author"`
	ListID        string `json:"listId"`
	ReportEventID string `json:"reportEventId"`
	Action        string `json:"action"`
	Reason        string `json:"reason"`
}

type CuratedListProposeResponse struct {
	Proposal  ModerationProposal `json:"proposal"`
	Published bool               `json:"published"`
}

type CuratedListDecideRequest struct {
	ProposalEventID string `json:"proposalEventId"`
	Accept          bool   `json:"accept"`
	Note            string `json:"note"`
}

type CuratedListDecideResponse struct {
	Decision  ModerationDecision `json:"decision"`
	List      CuratedListView    `json:"list"`
	Published bool               `json:"published"`
}

type CuratedListSubscribeRequest struct {
	Author string `json:"author"`
	ListID string `json:"listId"`
	Policy string `json:"policy"`
}

type CuratedListSubscribeResponse struct {
	Author string `json:"author"`
	ListID string `json:"listId"`
	Policy string `json:"policy"`
}

type CuratedListExceptionRequest struct {
	Pubkey string `json:"pubkey"`
	Except bool   `json:"except"`
}

type CuratedListExceptionResponse struct {
	Pubkey string `json:"pubkey"`
	Except bool   `json:"except"`
}

type ReportResponseRequest struct {
	ReportEventID string `json:"reportEventId"`
	Reason        string `json:"reason"`
}

type ReportDetailRequest struct {
	ReportEventID string `json:"reportEventId"`
}

type ReportDetailResponse struct {
	Label          repository.PersonLabel           `json:"label"`
	AgreeVoters    []string                         `json:"agreeVoters"`
	DisagreeVoters []string                         `json:"disagreeVoters"`
	Evidence       []repository.PostLabel           `json:"evidence"`
	Responses      []ModerationProposal             `json:"responses"`
	Proposals      []ModerationProposal             `json:"proposals"`
	Citations      []repository.ModerationListEntry `json:"citations"`
}

func decodeCuratedListBody(raw string) (curatedListBody, bool) {
	var body curatedListBody
	if json.Unmarshal([]byte(raw), &body) != nil || strings.TrimSpace(body.Name) == "" || len(body.Name) > 200 || len(body.Scope) > 2000 || len(body.Policy) > 4000 {
		return curatedListBody{}, false
	}
	return body, true
}

func currentListEntries(author, listID string, input []repository.ModerationListEntry) ([]repository.ModerationListEntry, bool) {
	out := make([]repository.ModerationListEntry, 0, len(input))
	seen := map[string]bool{}
	for _, entry := range input {
		if entry.ReportEventID == "" || entry.SubjectPubkey == "" || entry.Value == "" || seen[entry.ReportEventID] || entry.AddedAt == 0 {
			return nil, false
		}
		entry.Author, entry.ListID = author, listID
		seen[entry.ReportEventID] = true
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AddedAt != out[j].AddedAt {
			return out[i].AddedAt < out[j].AddedAt
		}
		return out[i].ReportEventID < out[j].ReportEventID
	})
	return out, true
}

func (m *Moderation) curatedListView(ctx context.Context, repo repository.ModerationArtifactRepository, artifact repository.ModerationArtifact) (CuratedListView, error) {
	body, ok := decodeCuratedListBody(artifact.Body)
	if !ok {
		return CuratedListView{}, fmt.Errorf("moderation: malformed list revision %s", artifact.EventID)
	}
	entries, err := repo.CurrentEntries(ctx, artifact.Author, artifact.Coordinate)
	if err != nil {
		return CuratedListView{}, err
	}
	return CuratedListView{
		Author: artifact.Author, ListID: artifact.Coordinate, Name: body.Name,
		Scope: body.Scope, Policy: body.Policy, ForkedFrom: body.ForkedFrom,
		RevisionEventID: artifact.EventID, UpdatedAt: artifact.CreatedAt, Entries: entries,
		Subscription: m.listSubscriptions(ctx)[listCoordinate(artifact.Author, artifact.Coordinate)],
	}, nil
}

func (m *Moderation) publishConnected(ctx context.Context, evt nostr.Event, entries []repository.ModerationListEntry) (nostr.Event, bool, error) {
	if m.identity == nil || m.publish == nil {
		return nostr.Event{}, false, fmt.Errorf("moderation: no identity or publisher configured")
	}
	if err := m.identity.Sign(&evt); err != nil {
		return nostr.Event{}, false, fmt.Errorf("moderation: sign connected event: %w", err)
	}
	repo, err := m.artifactRepo()
	if err != nil {
		return nostr.Event{}, false, err
	}
	artifact := artifactForEvent(evt)
	if evt.Kind == KindModerationList {
		err = repo.SaveListRevision(ctx, artifact, entries)
	} else {
		err = repo.Save(ctx, artifact)
	}
	if err != nil {
		return nostr.Event{}, false, fmt.Errorf("moderation: save connected event: %w", err)
	}
	published := true
	if err := m.publish.Publish(ctx, evt); err != nil {
		published = false
	}
	return evt, published, nil
}

func (m *Moderation) publishListRevision(ctx context.Context, current CuratedListView, entries []repository.ModerationListEntry, at time.Time) (CuratedListView, bool, error) {
	if at.Unix() <= current.UpdatedAt {
		at = time.Unix(current.UpdatedAt+1, 0)
	}
	body := curatedListBody{
		Name: current.Name, Scope: current.Scope, Policy: current.Policy,
		ForkedFrom: current.ForkedFrom, ParentRevision: current.RevisionEventID, Entries: entries,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return CuratedListView{}, false, err
	}
	evt := nostr.Event{
		PubKey: m.self, Kind: KindModerationList, Content: string(raw), CreatedAt: nostr.Timestamp(at.Unix()),
		Tags: nostr.Tags{{"d", current.ListID}},
	}
	evt, published, err := m.publishConnected(ctx, evt, entries)
	if err != nil {
		return CuratedListView{}, false, err
	}
	repo, _ := m.artifactRepo()
	view, err := m.curatedListView(ctx, repo, artifactForEvent(evt))
	return view, published, err
}

func (m *Moderation) handleCuratedListSave(ctx context.Context, req CuratedListSaveRequest) (CuratedListSaveResponse, error) {
	if m.self == "" {
		return CuratedListSaveResponse{}, fmt.Errorf("moderation: no identity configured")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 200 || len(req.Scope) > 2000 || len(req.Policy) > 4000 {
		return CuratedListSaveResponse{}, fmt.Errorf("moderation: invalid list name, scope, or policy")
	}
	repo, err := m.artifactRepo()
	if err != nil {
		return CuratedListSaveResponse{}, err
	}
	at := m.connectedNow()
	current := CuratedListView{Name: name, Scope: req.Scope, Policy: req.Policy, Entries: []repository.ModerationListEntry{}}
	listID := req.ListID
	if listID != "" {
		artifact, err := repo.CurrentList(ctx, m.self, listID)
		if err != nil {
			return CuratedListSaveResponse{}, fmt.Errorf("moderation: only your existing list can be revised: %w", err)
		}
		old, err := m.curatedListView(ctx, repo, artifact)
		if err != nil {
			return CuratedListSaveResponse{}, err
		}
		old.Name, old.Scope, old.Policy = name, req.Scope, req.Policy
		current = old
	} else {
		listID, err = newConnectedID()
		if err != nil {
			return CuratedListSaveResponse{}, err
		}
		if req.ForkedAuthor != "" || req.ForkedListID != "" {
			artifact, err := repo.CurrentList(ctx, req.ForkedAuthor, req.ForkedListID)
			if err != nil {
				return CuratedListSaveResponse{}, fmt.Errorf("moderation: fork source: %w", err)
			}
			source, err := m.curatedListView(ctx, repo, artifact)
			if err != nil {
				return CuratedListSaveResponse{}, err
			}
			current.Entries = source.Entries
			current.ForkedFrom = listCoordinate(source.Author, source.ListID)
		}
	}
	current.Author, current.ListID = m.self, listID
	if at.Unix() <= current.UpdatedAt {
		at = time.Unix(current.UpdatedAt+1, 0)
	}
	entries, ok := currentListEntries(m.self, listID, current.Entries)
	if !ok {
		return CuratedListSaveResponse{}, fmt.Errorf("moderation: invalid list entries")
	}
	body := curatedListBody{
		Name: current.Name, Scope: current.Scope, Policy: current.Policy,
		ForkedFrom: current.ForkedFrom, ParentRevision: current.RevisionEventID, Entries: entries,
	}
	raw, _ := json.Marshal(body)
	evt := nostr.Event{PubKey: m.self, Kind: KindModerationList, Content: string(raw), CreatedAt: nostr.Timestamp(at.Unix()), Tags: nostr.Tags{{"d", listID}}}
	evt, published, err := m.publishConnected(ctx, evt, entries)
	if err != nil {
		return CuratedListSaveResponse{}, err
	}
	view, err := m.curatedListView(ctx, repo, artifactForEvent(evt))
	return CuratedListSaveResponse{List: view, Published: published}, err
}

func (m *Moderation) handleCuratedListIndex(ctx context.Context, _ struct{}) (CuratedListIndexResponse, error) {
	repo, err := m.artifactRepo()
	if err != nil {
		return CuratedListIndexResponse{}, err
	}
	artifacts, err := repo.CurrentLists(ctx)
	if err != nil {
		return CuratedListIndexResponse{}, err
	}
	out := CuratedListIndexResponse{Items: []CuratedListView{}}
	for _, artifact := range artifacts {
		view, err := m.curatedListView(ctx, repo, artifact)
		if err == nil {
			out.Items = append(out.Items, view)
		}
	}
	return out, nil
}

func proposalFromArtifact(artifact repository.ModerationArtifact) (ModerationProposal, bool) {
	var body struct {
		Action string `json:"action"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal([]byte(artifact.Body), &body) != nil || artifact.ReferenceID == "" || artifact.SubjectPubkey == "" {
		return ModerationProposal{}, false
	}
	if body.Action != "add" && body.Action != "remove" && body.Action != "response" {
		return ModerationProposal{}, false
	}
	if body.Action == "response" {
		return ModerationProposal{EventID: artifact.EventID, Author: artifact.Author, ReportEventID: artifact.ReferenceID, SubjectPubkey: artifact.SubjectPubkey, Action: body.Action, Reason: body.Reason, CreatedAt: artifact.CreatedAt}, len(body.Reason) <= 8000 && strings.TrimSpace(body.Reason) != ""
	}
	if artifact.TargetAuthor == "" || artifact.Coordinate == "" || len(body.Reason) > 8000 {
		return ModerationProposal{}, false
	}
	return ModerationProposal{
		EventID: artifact.EventID, Author: artifact.Author, ListAuthor: artifact.TargetAuthor,
		ListID: artifact.Coordinate, ReportEventID: artifact.ReferenceID, SubjectPubkey: artifact.SubjectPubkey,
		Action: body.Action, Reason: body.Reason, CreatedAt: artifact.CreatedAt,
	}, true
}

func decisionFromArtifact(artifact repository.ModerationArtifact) (ModerationDecision, bool) {
	var body struct {
		Accept bool   `json:"accept"`
		Note   string `json:"note"`
	}
	if json.Unmarshal([]byte(artifact.Body), &body) != nil || artifact.ReferenceID == "" || artifact.Author == "" || len(body.Note) > 4000 {
		return ModerationDecision{}, false
	}
	return ModerationDecision{EventID: artifact.EventID, ProposalID: artifact.ReferenceID, Curator: artifact.Author, Accept: body.Accept, Note: body.Note, CreatedAt: artifact.CreatedAt}, true
}

func (m *Moderation) proposalView(ctx context.Context, repo repository.ModerationArtifactRepository, proposal ModerationProposal) (CuratedListProposalView, error) {
	out := CuratedListProposalView{Proposal: proposal}
	rows, err := repo.ByReference(ctx, KindModerationDecision, proposal.EventID)
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		if decision, ok := decisionFromArtifact(row); ok && decision.Curator == proposal.ListAuthor {
			copy := decision
			out.Decision = &copy
		}
	}
	return out, nil
}

func (m *Moderation) handleCuratedListGet(ctx context.Context, req CuratedListGetRequest) (CuratedListDetailResponse, error) {
	repo, err := m.artifactRepo()
	if err != nil {
		return CuratedListDetailResponse{}, err
	}
	current, err := repo.CurrentList(ctx, req.Author, req.ListID)
	if err != nil {
		return CuratedListDetailResponse{}, err
	}
	view, err := m.curatedListView(ctx, repo, current)
	if err != nil {
		return CuratedListDetailResponse{}, err
	}
	out := CuratedListDetailResponse{List: view, Revisions: []CuratedListRevision{}, Proposals: []CuratedListProposalView{}}
	history, err := repo.History(ctx, KindModerationList, req.Author, req.ListID)
	if err != nil {
		return out, err
	}
	for _, artifact := range history {
		if body, ok := decodeCuratedListBody(artifact.Body); ok {
			out.Revisions = append(out.Revisions, CuratedListRevision{EventID: artifact.EventID, ParentRevision: body.ParentRevision, CreatedAt: artifact.CreatedAt, Entries: body.Entries})
		}
	}
	artifacts, err := repo.ByKind(ctx, KindModerationProposal)
	if err != nil {
		return out, err
	}
	for _, artifact := range artifacts {
		proposal, ok := proposalFromArtifact(artifact)
		if !ok || proposal.ListAuthor != req.Author || proposal.ListID != req.ListID {
			continue
		}
		row, err := m.proposalView(ctx, repo, proposal)
		if err != nil {
			return out, err
		}
		out.Proposals = append(out.Proposals, row)
	}
	return out, nil
}

func (m *Moderation) personLabelByEvent(ctx context.Context, eventID string) (repository.PersonLabel, error) {
	lookup, ok := m.notes.(repository.PersonLabelEventLookup)
	if !ok {
		return repository.PersonLabel{}, fmt.Errorf("moderation: report event lookup unavailable")
	}
	return lookup.PersonLabelByEvent(ctx, eventID)
}

func (m *Moderation) handleCuratedListPropose(ctx context.Context, req CuratedListProposeRequest) (CuratedListProposeResponse, error) {
	if req.Action != "add" && req.Action != "remove" {
		return CuratedListProposeResponse{}, fmt.Errorf("moderation: proposal action must be add or remove")
	}
	if req.Author == "" || req.ListID == "" || req.ReportEventID == "" || len(req.Reason) > 8000 {
		return CuratedListProposeResponse{}, fmt.Errorf("moderation: invalid list proposal")
	}
	repo, err := m.artifactRepo()
	if err != nil {
		return CuratedListProposeResponse{}, err
	}
	if _, err := repo.CurrentList(ctx, req.Author, req.ListID); err != nil {
		return CuratedListProposeResponse{}, err
	}
	label, err := m.personLabelByEvent(ctx, req.ReportEventID)
	if err != nil {
		return CuratedListProposeResponse{}, fmt.Errorf("moderation: proposal report: %w", err)
	}
	at := m.connectedNow()
	body, _ := json.Marshal(map[string]string{"action": req.Action, "reason": req.Reason})
	evt := nostr.Event{
		PubKey: m.self, Kind: KindModerationProposal, Content: string(body), CreatedAt: nostr.Timestamp(at.Unix()),
		Tags: nostr.Tags{{"e", req.ReportEventID}, {"p", label.SubjectPubkey}, {"d", req.ListID}, {"curator", req.Author}},
	}
	evt, published, err := m.publishConnected(ctx, evt, nil)
	if err != nil {
		return CuratedListProposeResponse{}, err
	}
	proposal, _ := proposalFromArtifact(artifactForEvent(evt))
	return CuratedListProposeResponse{Proposal: proposal, Published: published}, nil
}

func (m *Moderation) handleCuratedListDecide(ctx context.Context, req CuratedListDecideRequest) (CuratedListDecideResponse, error) {
	if req.ProposalEventID == "" || len(req.Note) > 4000 {
		return CuratedListDecideResponse{}, fmt.Errorf("moderation: invalid proposal decision")
	}
	repo, err := m.artifactRepo()
	if err != nil {
		return CuratedListDecideResponse{}, err
	}
	artifact, err := repo.Artifact(ctx, req.ProposalEventID)
	if err != nil {
		return CuratedListDecideResponse{}, err
	}
	proposal, ok := proposalFromArtifact(artifact)
	if !ok || proposal.Action == "response" {
		return CuratedListDecideResponse{}, fmt.Errorf("moderation: not a list proposal")
	}
	if proposal.ListAuthor != m.self {
		return CuratedListDecideResponse{}, fmt.Errorf("moderation: only the list curator can decide")
	}
	existing, err := repo.ByReference(ctx, KindModerationDecision, proposal.EventID)
	if err != nil {
		return CuratedListDecideResponse{}, err
	}
	for _, row := range existing {
		if decision, ok := decisionFromArtifact(row); ok && decision.Curator == m.self {
			return CuratedListDecideResponse{}, fmt.Errorf("moderation: proposal already decided")
		}
	}
	currentArtifact, err := repo.CurrentList(ctx, m.self, proposal.ListID)
	if err != nil {
		return CuratedListDecideResponse{}, err
	}
	current, err := m.curatedListView(ctx, repo, currentArtifact)
	if err != nil {
		return CuratedListDecideResponse{}, err
	}
	at := m.connectedNow()
	published := true
	if req.Accept {
		entries := append([]repository.ModerationListEntry(nil), current.Entries...)
		if proposal.Action == "add" {
			for _, entry := range entries {
				if entry.ReportEventID == proposal.ReportEventID {
					return CuratedListDecideResponse{}, fmt.Errorf("moderation: report is already listed")
				}
			}
			entries = append(entries, repository.ModerationListEntry{
				Author: m.self, ListID: proposal.ListID, ReportEventID: proposal.ReportEventID,
				SubjectPubkey: proposal.SubjectPubkey, Value: currentReportValue(ctx, m, proposal),
				ProposalEventID: proposal.EventID, Note: req.Note, AddedAt: at.Unix(),
			})
		} else {
			found := false
			for i := range entries {
				if entries[i].ReportEventID == proposal.ReportEventID {
					entries = append(entries[:i], entries[i+1:]...)
					found = true
					break
				}
			}
			if !found {
				return CuratedListDecideResponse{}, fmt.Errorf("moderation: report is not listed")
			}
		}
		current, published, err = m.publishListRevision(ctx, current, entries, at)
		if err != nil {
			return CuratedListDecideResponse{}, err
		}
	}
	body, _ := json.Marshal(map[string]any{"accept": req.Accept, "note": req.Note})
	evt := nostr.Event{
		PubKey: m.self, Kind: KindModerationDecision, Content: string(body), CreatedAt: nostr.Timestamp(at.Unix()),
		Tags: nostr.Tags{{"e", proposal.EventID}, {"p", proposal.SubjectPubkey}, {"d", proposal.ListID}, {"curator", m.self}},
	}
	evt, decisionPublished, err := m.publishConnected(ctx, evt, nil)
	if err != nil {
		return CuratedListDecideResponse{}, err
	}
	decision, _ := decisionFromArtifact(artifactForEvent(evt))
	return CuratedListDecideResponse{Decision: decision, List: current, Published: published && decisionPublished}, nil
}

func currentReportValue(ctx context.Context, m *Moderation, proposal ModerationProposal) string {
	label, err := m.personLabelByEvent(ctx, proposal.ReportEventID)
	if err != nil {
		return ""
	}
	return label.Value
}

func (m *Moderation) handleCuratedListSubscribe(ctx context.Context, req CuratedListSubscribeRequest) (CuratedListSubscribeResponse, error) {
	if req.Policy != "" && !validListPolicy(req.Policy) {
		return CuratedListSubscribeResponse{}, fmt.Errorf("moderation: invalid list subscription policy")
	}
	repo, err := m.artifactRepo()
	if err != nil {
		return CuratedListSubscribeResponse{}, err
	}
	if _, err := repo.CurrentList(ctx, req.Author, req.ListID); err != nil {
		return CuratedListSubscribeResponse{}, err
	}
	subscriptions := m.listSubscriptions(ctx)
	coordinate := listCoordinate(req.Author, req.ListID)
	if req.Policy == "" {
		delete(subscriptions, coordinate)
	} else {
		subscriptions[coordinate] = req.Policy
	}
	if err := saveListSubscriptions(ctx, m, subscriptions); err != nil {
		return CuratedListSubscribeResponse{}, err
	}
	return CuratedListSubscribeResponse{Author: req.Author, ListID: req.ListID, Policy: req.Policy}, nil
}

func (m *Moderation) handleCuratedListException(ctx context.Context, req CuratedListExceptionRequest) (CuratedListExceptionResponse, error) {
	pubkey, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return CuratedListExceptionResponse{}, err
	}
	exceptions := m.listExceptions(ctx)
	if req.Except {
		exceptions[pubkey] = true
	} else {
		delete(exceptions, pubkey)
	}
	if err := saveListExceptions(ctx, m, exceptions); err != nil {
		return CuratedListExceptionResponse{}, err
	}
	return CuratedListExceptionResponse{Pubkey: pubkey, Except: req.Except}, nil
}

func (m *Moderation) handleReportResponse(ctx context.Context, req ReportResponseRequest) (CuratedListProposeResponse, error) {
	if strings.TrimSpace(req.Reason) == "" || len(req.Reason) > 8000 {
		return CuratedListProposeResponse{}, fmt.Errorf("moderation: a subject response requires text")
	}
	label, err := m.personLabelByEvent(ctx, req.ReportEventID)
	if err != nil {
		return CuratedListProposeResponse{}, err
	}
	if label.SubjectPubkey != m.self {
		return CuratedListProposeResponse{}, fmt.Errorf("moderation: only the reported account can publish a subject response")
	}
	body, _ := json.Marshal(map[string]string{"action": "response", "reason": req.Reason})
	evt := nostr.Event{
		PubKey: m.self, Kind: KindModerationProposal, Content: string(body), CreatedAt: nostr.Timestamp(m.connectedNow().Unix()),
		Tags: nostr.Tags{{"e", req.ReportEventID}, {"p", label.SubjectPubkey}},
	}
	evt, published, err := m.publishConnected(ctx, evt, nil)
	if err != nil {
		return CuratedListProposeResponse{}, err
	}
	response, _ := proposalFromArtifact(artifactForEvent(evt))
	return CuratedListProposeResponse{Proposal: response, Published: published}, nil
}

func (m *Moderation) handleReportDetail(ctx context.Context, req ReportDetailRequest) (ReportDetailResponse, error) {
	label, err := m.personLabelByEvent(ctx, req.ReportEventID)
	if err != nil {
		return ReportDetailResponse{}, err
	}
	out := ReportDetailResponse{
		Label: label, AgreeVoters: []string{}, DisagreeVoters: []string{},
		Evidence: []repository.PostLabel{}, Responses: []ModerationProposal{},
		Proposals: []ModerationProposal{}, Citations: []repository.ModerationListEntry{},
	}
	votes, err := m.notes.ListPersonFlagVotes(ctx, label.EventID, label.LabelerPubkey, label.Namespace, label.Value)
	if err != nil {
		return out, err
	}
	for _, vote := range votes {
		if vote.Agree {
			out.AgreeVoters = append(out.AgreeVoters, vote.VoterPubkey)
		} else {
			out.DisagreeVoters = append(out.DisagreeVoters, vote.VoterPubkey)
		}
	}
	postLabels, err := m.notes.ListPostLabelsByNamespaceValue(ctx, label.Namespace, label.Value)
	if err == nil {
		for _, candidate := range postLabels {
			if candidate.Reason != label.Reason {
				continue
			}
			note, err := m.notes.Get(ctx, candidate.PostID)
			if err == nil && note.Author.Node.Pubkey == label.SubjectPubkey {
				out.Evidence = append(out.Evidence, candidate)
			}
		}
	}
	if repo, err := m.artifactRepo(); err == nil {
		artifacts, err := repo.ByReference(ctx, KindModerationProposal, label.EventID)
		if err != nil {
			return out, err
		}
		for _, artifact := range artifacts {
			proposal, ok := proposalFromArtifact(artifact)
			if !ok {
				continue
			}
			if proposal.Action == "response" {
				out.Responses = append(out.Responses, proposal)
			} else {
				out.Proposals = append(out.Proposals, proposal)
			}
		}
		entries, err := repo.EntriesForSubject(ctx, label.SubjectPubkey)
		if err != nil {
			return out, err
		}
		for _, entry := range entries {
			if entry.ReportEventID == label.EventID {
				out.Citations = append(out.Citations, entry)
			}
		}
	}
	return out, nil
}
