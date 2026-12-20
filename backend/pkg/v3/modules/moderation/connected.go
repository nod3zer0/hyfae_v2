package moderation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	KindModerationList            = 30012
	KindModerationLabelDefinition = 30013
	KindModerationProposal        = 8826
	KindModerationDecision        = 8827

	ListPolicyEvidence        = "evidence"
	ListPolicyAnnotate        = "annotate"
	ListPolicyCollapse        = "collapse"
	ListPolicyHide            = "hide"
	listSubscriptionsSetting  = "moderation.curatedListSubscriptions"
	listExceptionsSetting     = "moderation.curatedListExceptions"
	maxConnectedArtifactBytes = 256 << 10
)

func validListPolicy(policy string) bool {
	return policy == ListPolicyEvidence || policy == ListPolicyAnnotate || policy == ListPolicyCollapse || policy == ListPolicyHide
}

func listCoordinate(author, listID string) string {
	return fmt.Sprintf("%d:%s:%s", KindModerationList, author, listID)
}

func (m *Moderation) artifactRepo() (repository.ModerationArtifactRepository, error) {
	if m.artifacts != nil {
		return m.artifacts, nil
	}
	if m.store != nil {
		if capable, ok := m.store.(repository.ModerationArtifactStore); ok {
			if repo := capable.ModerationArtifacts(); repo != nil {
				return repo, nil
			}
		}
	}
	return nil, fmt.Errorf("moderation: no connected moderation store configured")
}

func (m *Moderation) connectedNow() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func newConnectedID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// listSubscriptions is local policy, keyed by the full replaceable-event
// coordinate. Malformed settings fail open to no subscriptions.
func (m *Moderation) listSubscriptions(ctx context.Context) map[string]string {
	out := map[string]string{}
	if m.settings == nil {
		return out
	}
	raw, err := m.settings.Get(ctx, listSubscriptionsSetting)
	if err != nil || raw == "" {
		return out
	}
	if json.Unmarshal([]byte(raw), &out) != nil {
		return map[string]string{}
	}
	for coordinate, policy := range out {
		if !validListPolicy(policy) {
			delete(out, coordinate)
		}
	}
	return out
}

func (m *Moderation) listExceptions(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	if m.settings == nil {
		return out
	}
	raw, err := m.settings.Get(ctx, listExceptionsSetting)
	if err != nil || raw == "" {
		return out
	}
	var keys []string
	if json.Unmarshal([]byte(raw), &keys) != nil {
		return out
	}
	for _, key := range keys {
		if key != "" {
			out[key] = true
		}
	}
	return out
}

func saveListSubscriptions(ctx context.Context, m *Moderation, subscriptions map[string]string) error {
	if m.settings == nil {
		return fmt.Errorf("moderation: no settings store configured")
	}
	raw, err := json.Marshal(subscriptions)
	if err != nil {
		return err
	}
	return m.settings.Save(ctx, listSubscriptionsSetting, string(raw))
}

func saveListExceptions(ctx context.Context, m *Moderation, exceptions map[string]bool) error {
	if m.settings == nil {
		return fmt.Errorf("moderation: no settings store configured")
	}
	keys := make([]string, 0, len(exceptions))
	for key, except := range exceptions {
		if except {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	raw, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	return m.settings.Save(ctx, listExceptionsSetting, string(raw))
}

func artifactForEvent(evt nostr.Event) repository.ModerationArtifact {
	artifact := repository.ModerationArtifact{
		EventID: evt.ID, Kind: evt.Kind, Author: evt.PubKey,
		Body: evt.Content, CreatedAt: int64(evt.CreatedAt),
	}
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "d":
			artifact.Coordinate = tag[1]
		case "p":
			artifact.SubjectPubkey = tag[1]
		case "e":
			artifact.ReferenceID = tag[1]
		case "curator":
			artifact.TargetAuthor = tag[1]
		}
	}
	return artifact
}

func (m *Moderation) ingestConnectedArtifact(ctx module.Context, evt *nostr.Event) error {
	if evt == nil || evt.PubKey == "" || evt.ID == "" || len(evt.Content) > maxConnectedArtifactBytes {
		return nil
	}
	m.recordSenderFirstSeen(ctx, evt)
	repo, err := m.artifactRepo()
	if err != nil {
		return nil // engines without the optional store simply do not project these events
	}
	artifact := artifactForEvent(*evt)
	switch evt.Kind {
	case KindModerationList:
		var body curatedListBody
		if json.Unmarshal([]byte(evt.Content), &body) != nil || artifact.Coordinate == "" || body.Name == "" {
			return nil
		}
		entries, ok := currentListEntries(artifact.Author, artifact.Coordinate, body.Entries)
		if !ok {
			return nil
		}
		return repo.SaveListRevision(ctx, artifact, entries)
	case KindModerationLabelDefinition:
		var body LabelDefinition
		if json.Unmarshal([]byte(evt.Content), &body) != nil || artifact.Coordinate == "" || validateLabelDefinition(body) != nil {
			return nil
		}
		return repo.Save(ctx, artifact)
	case KindModerationProposal:
		if _, ok := proposalFromArtifact(artifact); !ok {
			return nil
		}
		return repo.Save(ctx, artifact)
	case KindModerationDecision:
		if _, ok := decisionFromArtifact(artifact); !ok {
			return nil
		}
		return repo.Save(ctx, artifact)
	default:
		return nil
	}
}
