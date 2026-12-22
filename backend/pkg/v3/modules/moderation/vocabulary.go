package moderation

import "strings"

// The shared negative-report vocabulary. These are claims about conduct or
// harmful content, not descriptions an author would ordinarily attach to their
// own post. The wire remains open-vocabulary; this set only gives the built-in
// composer and default effects one interoperable core.
var communityVerdictValues = map[string]bool{
	"spam": true, "harassment": true, "misinformation": true, "illegal": true,
	"hate": true, "threat": true, "doxxing": true, "scam": true,
	"malware": true, "impersonation": true, "bot": true, "manipulated-media": true,
	"nonconsensual-sexual-content": true, "csam": true,
}

var postHideValues = map[string]bool{
	"threat": true, "doxxing": true, "scam": true, "malware": true,
	"nonconsensual-sexual-content": true, "csam": true,
}

var postBlurValues = map[string]bool{
	"hate": true,
}

// reviewOnDemandValues name accusations whose media bytes must not be fetched
// or retained automatically once a trusted label is held. The accusation stays
// reviewable: an explicit reader request resolves the bytes ephemerally.
var reviewOnDemandValues = map[string]bool{
	"nonconsensual-sexual-content": true,
	"csam":                         true,
}

func isCommunityVerdictValue(value string) bool {
	return communityVerdictValues[value]
}

func requiresReviewOnDemand(value string) bool {
	return reviewOnDemandValues[value]
}

func builtInObjectEffect(value string) string {
	if strings.HasPrefix(value, offTopicPrefix) {
		return EffectDetach
	}
	if value == "nsfw" || postHideValues[value] {
		return EffectHide
	}
	if postBlurValues[value] {
		return EffectBlur
	}
	return EffectBadge
}
