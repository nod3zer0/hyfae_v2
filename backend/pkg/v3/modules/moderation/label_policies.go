package moderation

import (
	"context"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

type resolvedLabelPolicy struct {
	Effect    string
	TagScopes []string
	Explicit  bool
}

type labelPolicyCatalog struct {
	m           *Moderation
	engine      *wot.WoTEngine
	prefs       map[string]string
	scopes      map[string][]string
	definitions []LabelDefinition
}

func (m *Moderation) loadLabelPolicyCatalog(ctx context.Context) *labelPolicyCatalog {
	catalog := &labelPolicyCatalog{
		m: m, prefs: m.effectPrefs(ctx), scopes: m.effectScopes(ctx), definitions: []LabelDefinition{},
	}
	catalog.engine, _ = m.wotCacheOrInit().Get(ctx, m.wotStore)
	catalog.definitions, _ = m.labelDefinitions(ctx)
	return catalog
}

func normalizedTagScopes(input []string) []string {
	set := map[string]bool{}
	for _, raw := range input {
		tag := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, "#")))
		if tag != "" {
			set[tag] = true
		}
	}
	out := make([]string, 0, len(set))
	for tag := range set {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

func builtInLabelPolicy(value, target string) resolvedLabelPolicy {
	switch target {
	case LabelTargetPerson:
		if PersonBlockValues[value] {
			return resolvedLabelPolicy{Effect: EffectHideAuthor}
		}
		return resolvedLabelPolicy{Effect: EffectBadge}
	case LabelTargetMedia, LabelTargetObject:
		// Built-in media spam is tag-feed-only; the connected batch applies
		// that legacy rule explicitly. A custom recommendation may choose a
		// different effect, while the uncustomized untagged default is badge.
		if strings.HasPrefix(value, offTopicPrefix) {
			return resolvedLabelPolicy{Effect: EffectDetach}
		}
		return resolvedLabelPolicy{Effect: EffectBadge}
	default:
		return resolvedLabelPolicy{Effect: effectFor(value)}
	}
}

func (c *labelPolicyCatalog) resolve(value, target string) resolvedLabelPolicy {
	base := builtInLabelPolicy(value, target)
	if pref, ok := c.prefs[value]; ok {
		effect := pref
		switch pref {
		case prefNone, EffectBadge:
			effect = EffectBadge
		case prefHide:
			if target == LabelTargetPerson {
				effect = EffectHideAuthor
			} else if strings.HasPrefix(value, offTopicPrefix) {
				effect = EffectDetach
			}
		case prefBlur:
			if strings.HasPrefix(value, offTopicPrefix) {
				effect = EffectBadge
			}
		}
		return resolvedLabelPolicy{Effect: effect, TagScopes: normalizedTagScopes(c.scopes[value]), Explicit: true}
	}
	// A value may have several signed definitions. Exactly one trusted
	// recommendation shape is unambiguous; competing shapes badge until the
	// viewer chooses an explicit local response.
	type recommendation struct {
		effect string
		tags   string
		policy resolvedLabelPolicy
	}
	unique := map[string]recommendation{}
	for _, def := range c.definitions {
		if def.Value != value {
			continue
		}
		validTarget := false
		for _, candidate := range def.Targets {
			validTarget = validTarget || candidate == target
		}
		if !validTarget || (def.Author != c.m.self && (c.engine == nil || !carriesBelief(c.engine, def.Author))) {
			continue
		}
		effect := def.Effect
		if effect == prefNone {
			effect = EffectBadge
		}
		tags := normalizedTagScopes(def.TagScopes)
		key := effect + "\x00" + strings.Join(tags, ",")
		unique[key] = recommendation{effect: effect, tags: key, policy: resolvedLabelPolicy{Effect: effect, TagScopes: tags}}
	}
	if len(unique) == 1 {
		for _, recommendation := range unique {
			return recommendation.policy
		}
	}
	if len(unique) > 1 {
		return resolvedLabelPolicy{Effect: EffectBadge}
	}
	return base
}

func policyMatchesTags(policy resolvedLabelPolicy, noteTags []string) bool {
	if len(policy.TagScopes) == 0 {
		return true
	}
	set := map[string]bool{}
	for _, tag := range noteTags {
		set[strings.ToLower(tag)] = true
	}
	for _, tag := range policy.TagScopes {
		if set[tag] {
			return true
		}
	}
	return false
}

func applyPresentationEffect(effect, value string, policy resolvedLabelPolicy, note network.Note, hidden, blurred, collapsed map[string]bool, detached map[string]map[string]bool) {
	if effect == EffectBadge || effect == prefNone || effect == "" {
		return
	}
	if effect == EffectHideAuthorTag && len(policy.TagScopes) == 0 {
		return
	}
	if !policyMatchesTags(policy, note.Tags) {
		return
	}
	switch effect {
	case EffectHide, EffectHideAuthor:
		hidden[note.ID] = true
	case EffectHideAuthorTag:
		if detached[note.ID] == nil {
			detached[note.ID] = map[string]bool{}
		}
		for _, tag := range policy.TagScopes {
			detached[note.ID][tag] = true
		}
	case EffectBlur:
		blurred[note.ID] = true
	case EffectCollapse:
		collapsed[note.ID] = true
	case EffectDetach:
		tags := policy.TagScopes
		if len(tags) == 0 {
			if tag, ok := OffTopicTag(value); ok {
				tags = []string{strings.ToLower(strings.TrimSpace(tag))}
			}
		}
		for _, tag := range tags {
			if detached[note.ID] == nil {
				detached[note.ID] = map[string]bool{}
			}
			detached[note.ID][tag] = true
		}
	}
}

func personValueActs(engine *wot.WoTEngine, graph map[string]int, labels []repository.PersonLabel, value, self string, policy flaggerPolicy, prefs map[string]string) bool {
	var evidence wot.Evidence
	for _, label := range labels {
		if label.Value == value {
			evidence = evidence.Add(personContribution(engine, graph, label, self))
		}
	}
	for _, label := range labels {
		if label.Value == value && personRowActs(engine, graph, labels, label, self, policy, prefs, evidence) {
			return true
		}
	}
	return false
}

// connectedPresentationBatch evaluates account, media, object, and subscribed
// list effects over the same notes as the ordinary post-label pass. Every
// label tally still uses the existing trust/standing rules. A list subscription
// is explicit local delegation; its effect never enters WoT or feed ranking.
func (m *Moderation) connectedPresentationBatch(
	ctx context.Context,
	notes []network.Note,
	engine *wot.WoTEngine,
	graph map[string]int,
	flagPolicy flaggerPolicy,
	catalog *labelPolicyCatalog,
	hidden, blurred, collapsed map[string]bool,
	detached map[string]map[string]bool,
	mediaTagMode bool,
) {
	if len(notes) == 0 {
		return
	}
	authors := make([]string, 0, len(notes))
	seenAuthors := map[string]bool{}
	byPost, hashes := mediaHashesByPost(notes)
	for _, note := range notes {
		author := note.Author.Node.Pubkey
		if author != "" && !seenAuthors[author] {
			seenAuthors[author] = true
			authors = append(authors, author)
		}
	}
	personRows, _ := m.notes.ListPersonLabelsFor(ctx, authors)
	personByAuthor := map[string][]repository.PersonLabel{}
	for _, label := range personRows {
		personByAuthor[label.SubjectPubkey] = append(personByAuthor[label.SubjectPubkey], label)
	}
	mediaRows, _ := m.notes.ListMediaLabelsForHashes(ctx, hashes)
	mediaByHash := mediaLabelsByHash(mediaRows)
	exceptions := m.listExceptions(ctx)
	subscriptions := m.listSubscriptions(ctx)
	var artifactRepo repository.ModerationArtifactRepository
	activeListPolicy := false
	for _, policy := range subscriptions {
		activeListPolicy = activeListPolicy || policy == ListPolicyCollapse || policy == ListPolicyHide
	}
	if activeListPolicy {
		artifactRepo, _ = m.artifactRepo()
	}

	for _, note := range notes {
		author := note.Author.Node.Pubkey
		personLabels := personByAuthor[author]
		values := map[string]bool{}
		for _, label := range personLabels {
			values[label.Value] = true
		}
		for value := range values {
			policy := catalog.resolve(value, LabelTargetPerson)
			if policy.Effect == EffectBadge || !policyMatchesTags(policy, note.Tags) {
				continue
			}
			if personValueActs(engine, graph, personLabels, value, m.self, flagPolicy, catalog.prefs) {
				applyPresentationEffect(policy.Effect, value, policy, note, hidden, blurred, collapsed, detached)
			}
		}

		for _, hash := range byPost[note.ID] {
			for key, row := range m.tallyMediaLabelsWith(flagPolicy.Excluded, engine, graph, mediaByHash[hash], note.Tags) {
				if appliesTally(row) {
					policy := catalog.resolve(key[1], LabelTargetMedia)
					if key[1] == "spam" && policy.Effect == EffectBadge {
						if mediaTagMode && !policy.Explicit {
							hidden[note.ID] = true
						}
						continue
					}
					applyPresentationEffect(policy.Effect, key[1], policy, note, hidden, blurred, collapsed, detached)
				}
			}
		}
		for _, url := range note.URLs {
			urlRows, err := m.notes.ListURLLabels(ctx, url)
			if err != nil {
				continue
			}
			asMedia := make([]repository.MediaLabel, 0, len(urlRows))
			for _, row := range urlRows {
				asMedia = append(asMedia, repository.MediaLabel{SHA256: row.URL, LabelerPubkey: row.LabelerPubkey, Namespace: row.Namespace, Value: row.Value, Reason: row.Reason, CreatedAt: row.CreatedAt, EventID: row.EventID})
			}
			for key, row := range m.tallyMediaLabelsWith(flagPolicy.Excluded, engine, graph, asMedia, note.Tags) {
				if appliesTally(row) {
					policy := catalog.resolve(key[1], LabelTargetObject)
					applyPresentationEffect(policy.Effect, key[1], policy, note, hidden, blurred, collapsed, detached)
				}
			}
		}

		if artifactRepo == nil || exceptions[author] {
			continue
		}
		entries, err := artifactRepo.EntriesForSubject(ctx, author)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			listPolicy := subscriptions[listCoordinate(entry.Author, entry.ListID)]
			if listPolicy != ListPolicyCollapse && listPolicy != ListPolicyHide {
				continue
			}
			if override := catalog.resolve(entry.Value, LabelTargetPerson); override.Explicit {
				applyPresentationEffect(override.Effect, entry.Value, override, note, hidden, blurred, collapsed, detached)
				continue
			}
			if listPolicy == ListPolicyHide {
				hidden[note.ID] = true
			} else {
				collapsed[note.ID] = true
			}
		}
	}
}
