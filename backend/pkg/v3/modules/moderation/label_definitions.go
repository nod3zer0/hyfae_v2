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

const (
	EffectCollapse      = "collapse"
	EffectHideAuthor    = "hide_author"
	EffectHideAuthorTag = "hide_author_tag"
	LabelTargetPerson   = "person"
	LabelTargetPost     = "post"
	LabelTargetMedia    = "media"
	LabelTargetObject   = "object"
)

type LabelDefinition struct {
	Author           string   `json:"author"`
	Value            string   `json:"value"`
	DisplayName      string   `json:"displayName"`
	Description      string   `json:"description"`
	Targets          []string `json:"targets"`
	EvidenceGuidance string   `json:"evidenceGuidance"`
	Effect           string   `json:"effect"`
	TagScopes        []string `json:"tagScopes"`
	RevisionEventID  string   `json:"revisionEventId"`
	UpdatedAt        int64    `json:"updatedAt"`
}

type LabelDefinitionSaveRequest struct {
	Value            string   `json:"value"`
	DisplayName      string   `json:"displayName"`
	Description      string   `json:"description"`
	Targets          []string `json:"targets"`
	EvidenceGuidance string   `json:"evidenceGuidance"`
	Effect           string   `json:"effect"`
	TagScopes        []string `json:"tagScopes"`
}

type LabelDefinitionSaveResponse struct {
	Definition LabelDefinition `json:"definition"`
	Published  bool            `json:"published"`
}

type LabelDefinitionListResponse struct {
	Items []LabelDefinition `json:"items"`
}

func validLabelTarget(target string) bool {
	return target == LabelTargetPerson || target == LabelTargetPost || target == LabelTargetMedia || target == LabelTargetObject
}

func validEffectForTarget(effect, target string) bool {
	if effect == prefNone || effect == EffectBadge {
		return true
	}
	switch target {
	case LabelTargetPerson:
		return effect == EffectBlur || effect == EffectCollapse || effect == EffectHideAuthor || effect == EffectHideAuthorTag
	case LabelTargetPost, LabelTargetMedia, LabelTargetObject:
		return effect == EffectBlur || effect == EffectCollapse || effect == EffectHide || effect == EffectDetach
	default:
		return false
	}
}

func validateLabelDefinition(def LabelDefinition) error {
	if strings.TrimSpace(def.Value) == "" || len(def.Value) > 1024 || strings.TrimSpace(def.DisplayName) == "" || len(def.DisplayName) > 200 || strings.TrimSpace(def.Description) == "" || len(def.Description) > 4000 || len(def.EvidenceGuidance) > 4000 {
		return fmt.Errorf("moderation: invalid label definition text")
	}
	if len(def.Targets) == 0 {
		return fmt.Errorf("moderation: label definition needs a target")
	}
	seen := map[string]bool{}
	for _, target := range def.Targets {
		if !validLabelTarget(target) || seen[target] || !validEffectForTarget(def.Effect, target) {
			return fmt.Errorf("moderation: effect %q is invalid for target %q", def.Effect, target)
		}
		seen[target] = true
	}
	tags := map[string]bool{}
	for _, tag := range def.TagScopes {
		tag = strings.TrimSpace(strings.TrimPrefix(tag, "#"))
		if tag == "" || len(tag) > 200 || tags[tag] {
			return fmt.Errorf("moderation: invalid label tag scope")
		}
		tags[tag] = true
	}
	if (def.Effect == EffectHideAuthorTag || def.Effect == EffectDetach) && len(def.TagScopes) == 0 && !strings.HasPrefix(def.Value, offTopicPrefix) {
		return fmt.Errorf("moderation: tag-scoped effects need at least one tag")
	}
	return nil
}

func labelDefinitionFromArtifact(artifact repository.ModerationArtifact) (LabelDefinition, bool) {
	var def LabelDefinition
	if json.Unmarshal([]byte(artifact.Body), &def) != nil || def.Value != artifact.Coordinate || validateLabelDefinition(def) != nil {
		return LabelDefinition{}, false
	}
	def.Author, def.RevisionEventID, def.UpdatedAt = artifact.Author, artifact.EventID, artifact.CreatedAt
	return def, true
}

func (m *Moderation) handleLabelDefinitionSave(ctx context.Context, req LabelDefinitionSaveRequest) (LabelDefinitionSaveResponse, error) {
	def := LabelDefinition{
		Author: m.self, Value: strings.TrimSpace(req.Value), DisplayName: strings.TrimSpace(req.DisplayName),
		Description: strings.TrimSpace(req.Description), Targets: req.Targets,
		EvidenceGuidance: strings.TrimSpace(req.EvidenceGuidance), Effect: req.Effect,
		TagScopes: req.TagScopes,
	}
	if def.Effect == "" {
		def.Effect = prefNone
	}
	if err := validateLabelDefinition(def); err != nil {
		return LabelDefinitionSaveResponse{}, err
	}
	at := m.connectedNow()
	if repo, err := m.artifactRepo(); err == nil {
		if latest, err := repo.Latest(ctx, KindModerationLabelDefinition, m.self, def.Value); err == nil && at.Unix() <= latest.CreatedAt {
			at = time.Unix(latest.CreatedAt+1, 0)
		}
	}
	raw, _ := json.Marshal(def)
	evt := nostr.Event{
		PubKey: m.self, Kind: KindModerationLabelDefinition, Content: string(raw),
		CreatedAt: nostr.Timestamp(at.Unix()), Tags: nostr.Tags{{"d", def.Value}},
	}
	evt, published, err := m.publishConnected(ctx, evt, nil)
	if err != nil {
		return LabelDefinitionSaveResponse{}, err
	}
	stored, _ := labelDefinitionFromArtifact(artifactForEvent(evt))
	return LabelDefinitionSaveResponse{Definition: stored, Published: published}, nil
}

func (m *Moderation) labelDefinitions(ctx context.Context) ([]LabelDefinition, error) {
	repo, err := m.artifactRepo()
	if err != nil {
		return []LabelDefinition{}, nil
	}
	artifacts, err := repo.ByKind(ctx, KindModerationLabelDefinition)
	if err != nil {
		return nil, err
	}
	latest := map[string]LabelDefinition{}
	for _, artifact := range artifacts {
		def, ok := labelDefinitionFromArtifact(artifact)
		if !ok {
			continue
		}
		key := def.Author + "\x00" + def.Value
		current, exists := latest[key]
		if !exists || def.UpdatedAt > current.UpdatedAt || (def.UpdatedAt == current.UpdatedAt && def.RevisionEventID > current.RevisionEventID) {
			latest[key] = def
		}
	}
	out := make([]LabelDefinition, 0, len(latest))
	for _, def := range latest {
		out = append(out, def)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Value != out[j].Value {
			return out[i].Value < out[j].Value
		}
		return out[i].Author < out[j].Author
	})
	return out, nil
}

func (m *Moderation) handleLabelDefinitionList(ctx context.Context, _ struct{}) (LabelDefinitionListResponse, error) {
	items, err := m.labelDefinitions(ctx)
	return LabelDefinitionListResponse{Items: items}, err
}
