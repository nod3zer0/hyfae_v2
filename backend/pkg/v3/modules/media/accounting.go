package media

import (
	"context"
	"fmt"
	"sort"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func mediaEventTags(evt *nostr.Event) []string {
	tags := make([]string, 0)
	if evt == nil {
		return tags
	}
	seenTags := map[string]struct{}{}
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "t" && tag[1] != "" {
			if _, seen := seenTags[tag[1]]; seen {
				continue
			}
			seenTags[tag[1]] = struct{}{}
			tags = append(tags, tag[1])
		}
	}
	sort.Strings(tags)
	return tags
}

func (m *Media) recordAttachmentEvidence(ctx context.Context, evt *nostr.Event, attachments []network.MediaAttachment) error {
	attribution, ok := m.store.(repository.MediaAttributionRepository)
	if !ok || evt == nil || len(attachments) == 0 {
		return nil
	}
	tags := mediaEventTags(evt)
	evidence := make([]repository.MediaAttachmentEvidence, 0, len(attachments))
	for _, attachment := range attachments {
		if attachment.SHA256 == "" && attachment.CID == "" {
			continue
		}
		evidence = append(evidence, repository.MediaAttachmentEvidence{
			ReferenceID: evt.ID, CID: attachment.CID, SHA256: attachment.SHA256,
			Author: evt.PubKey, Tags: tags, CreatedAt: int64(evt.CreatedAt),
		})
	}
	if len(evidence) == 0 {
		return nil
	}
	if err := attribution.RecordMediaAttachments(ctx, evidence); err != nil {
		return fmt.Errorf("media: record attachment attribution: %w", err)
	}
	return nil
}

func (m *Media) accountingSnapshot(ctx context.Context) (repository.StorageSnapshot, bool, error) {
	accountingStore, ok := any(m.storeOwner()).(repository.StorageAccountingStore)
	if !ok || accountingStore.StorageAccounting() == nil {
		return repository.StorageSnapshot{}, false, nil
	}
	snapshot, err := accountingStore.StorageAccounting().Snapshot(ctx, repository.AccountingScope{
		SelfPubkey: m.selfPubkey, DataDir: m.dataDir,
	})
	return snapshot, true, err
}

// storeOwner is provisioned together with MediaRepository; repository itself
// intentionally does not expose its parent store.
func (m *Media) storeOwner() any { return m.ownerStore }
