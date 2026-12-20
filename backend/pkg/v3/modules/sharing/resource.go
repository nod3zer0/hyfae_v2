package sharing

import (
	"context"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const resourceCacheTTL = time.Minute

type resolvedMedia struct {
	at       time.Time
	resource network.Resource
}

// resourceResolver enriches media requests from durable evidence, never from
// requester-supplied authorship hints. A missing parent note is protected for
// policy purposes: a pruned circle post must not turn its ciphertext public.
type resourceResolver struct {
	store repository.Store
	now   func() time.Time
	mu    sync.Mutex
	media map[string]resolvedMedia
}

func newResourceResolver(store repository.Store, now func() time.Time) *resourceResolver {
	if now == nil {
		now = time.Now
	}
	return &resourceResolver{store: store, now: now, media: map[string]resolvedMedia{}}
}

func (r *resourceResolver) resolve(request network.ServeRequest) network.ServeRequest {
	if request.Resource.MediaSHA256 == "" || r == nil || r.store == nil {
		return request
	}
	sha := request.Resource.MediaSHA256
	r.mu.Lock()
	cached, ok := r.media[sha]
	r.mu.Unlock()
	if ok && r.now().Sub(cached.at) < resourceCacheTTL {
		request.Resource = cached.resource
		return request
	}
	resource := request.Resource
	// Unknown full size stays unknown; a max-object-size selector then cannot
	// match. RequestedBytes remains the actual allocation being metered.
	resource.Bytes = 0
	if blob, err := r.store.Media().GetBySHA256(context.Background(), sha); err == nil {
		resource.Bytes = blob.Size
		resource.MediaCID = blob.CID
	}
	if attributed, ok := r.store.Media().(interface {
		MediaAttributions(context.Context, string) ([]repository.MediaAttachmentEvidence, error)
	}); ok {
		if evidence, err := attributed.MediaAttributions(context.Background(), sha); err == nil {
			allProtected := len(evidence) > 0
			for _, item := range evidence {
				attribution := network.ResourceAttribution{
					Author: item.Author, Tags: append([]string(nil), item.Tags...),
					AuthoredAt: item.CreatedAt, Protected: true,
				}
				if note, err := r.store.Notes().Get(context.Background(), item.ReferenceID); err == nil {
					attribution.Kind = note.Kind
					attribution.Protected = network.ProtectedResourceKind(note.Kind)
					attribution.AuthoredAt = note.Timestamp.Unix()
					if note.ReplyTo != nil {
						attribution.ThreadID = note.ReplyTo.ID
					}
				}
				allProtected = allProtected && attribution.Protected
				resource.Attributions = append(resource.Attributions, attribution)
			}
			resource.Protected = allProtected
			if len(resource.Attributions) > 0 {
				first := resource.Attributions[0]
				resource.Author, resource.ThreadID = first.Author, first.ThreadID
				resource.Tags = append([]string(nil), first.Tags...)
				resource.Kind, resource.AuthoredAt = first.Kind, first.AuthoredAt
			}
		}
	}
	r.mu.Lock()
	r.media[sha] = resolvedMedia{at: r.now(), resource: resource}
	// Bound attacker-chosen hash growth; expired entries are replaced lazily.
	if len(r.media) > 1024 {
		for key, item := range r.media {
			if r.now().Sub(item.at) >= resourceCacheTTL {
				delete(r.media, key)
			}
		}
		if len(r.media) > 1024 {
			for key := range r.media {
				delete(r.media, key)
				break
			}
		}
	}
	r.mu.Unlock()
	request.Resource = resource
	return request
}
