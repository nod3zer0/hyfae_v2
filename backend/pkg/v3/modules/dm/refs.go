package dm

import (
	"fmt"
	"strings"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"
)

// maxDMRefs bounds an optional preview payload. Refs are identifiers, not a
// request to fan out retrieval, and the receiver resolves each one explicitly.
const maxDMRefs = 8

func normalizeRefs(refs []string) ([]string, error) {
	if len(refs) > maxDMRefs {
		return nil, fmt.Errorf("dm: at most %d references are allowed", maxDMRefs)
	}
	out := make([]string, 0, len(refs))
	seen := make(map[string]struct{}, len(refs))
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		pointer, err := nip19.ToPointer(ref)
		if err != nil {
			return nil, fmt.Errorf("dm: reference is not a valid NIP-19 pointer")
		}
		if _, ok := pointer.(nostr.EventPointer); !ok {
			return nil, fmt.Errorf("dm: reference must identify an event")
		}
		if _, duplicate := seen[ref]; duplicate {
			continue
		}
		seen[ref] = struct{}{}
		out = append(out, ref)
	}
	return out, nil
}

func refsFromTags(tags nostr.Tags) []string {
	var refs []string
	for _, tag := range tags {
		if len(tag) >= 2 && tag[0] == "hyfae-ref" {
			refs = append(refs, tag[1])
		}
	}
	return refs
}
