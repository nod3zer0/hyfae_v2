package network

import (
	"sort"
	"strings"

	"github.com/nbd-wtf/go-nostr"
)

const ContentWarningNamespace = "content-warning"

func NormalizeContentWarning(category string) string {
	category = strings.ToLower(strings.TrimSpace(category))
	category = strings.Join(strings.Fields(category), "-")
	return strings.TrimPrefix(category, "cw-")
}

func NormalizeContentWarnings(categories []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(categories))
	for _, raw := range categories {
		category := NormalizeContentWarning(raw)
		if category == "" || seen[category] {
			continue
		}
		seen[category] = true
		out = append(out, category)
	}
	sort.Strings(out)
	return out
}

// ContentWarningTags emits NIP-36's approval marker and its NIP-32 category
// qualifications. The reason is the canonical machine category list; clients
// remain free to render their own localized names.
func ContentWarningTags(categories []string) nostr.Tags {
	normalized := NormalizeContentWarnings(categories)
	if len(normalized) == 0 {
		return nil
	}
	tags := nostr.Tags{{"L", ContentWarningNamespace}}
	for _, category := range normalized {
		tags = append(tags, nostr.Tag{"l", category, ContentWarningNamespace})
	}
	tags = append(tags, nostr.Tag{ContentWarningNamespace, strings.Join(normalized, ", ")})
	return tags
}

// ContentWarningsFromEvent reads qualified NIP-36 categories. A bare
// content-warning marker still carries an honest generic warning.
func ContentWarningsFromEvent(evt *nostr.Event) []string {
	categories := make([]string, 0)
	generic := false
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case ContentWarningNamespace:
			generic = true
		case "l":
			if len(tag) >= 3 && tag[2] == ContentWarningNamespace {
				categories = append(categories, tag[1])
			}
		}
	}
	categories = NormalizeContentWarnings(categories)
	if len(categories) == 0 && generic {
		return []string{"unspecified"}
	}
	return categories
}
