package sharing

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	ReasonSharingDisabled = "sharing-disabled"
	ReasonProtected       = "sharing-protected-resource"
	ReasonNoMatchingRule  = "sharing-no-matching-rule"
	ReasonRuleDenied      = "sharing-rule-denied"
	audienceCacheTTL      = 5 * time.Second
)

type relationshipPolicy interface {
	Relationships(string) (bool, bool)
}

type topicTrustPolicy interface {
	TrustTopic(string, string) (float64, bool)
}

type localGroupResolver interface {
	ResolveLocalGroup(context.Context, string) ([]string, []string, float64, error)
}

type trustScoreReader interface {
	TrustScores(context.Context, string, []string) (map[string]float64, error)
}

type activeAuthorReader interface {
	ActiveAuthorKeys(context.Context, string) ([]string, error)
}

type circleMembershipReader interface {
	CurrentMember(context.Context, string, string) (bool, error)
}

type aliasGroupReader interface {
	ResolveAliasGroup(context.Context, string) ([]string, error)
}

type audienceCacheEntry struct {
	at      time.Time
	matches bool
}

// Policy is both ServePolicy and ContentMeter. Decide is side-effect free;
// spending happens only through Reserve with the DecisionRuleID stamped back
// into the request by the event/media response path.
type Policy struct {
	mu          sync.RWMutex
	config      PolicyConfig
	base        network.ServePolicy
	settings    repository.SettingsRepository
	meter       *allowanceMeter
	resolver    *resourceResolver
	ctx         module.Context
	provisioned bool
	self        string
	familyID    string
	now         func() time.Time
	onChange    func(PolicyConfig)

	directoryMu sync.RWMutex
	directory   *family.Directory
	audience    map[string]audienceCacheEntry
}

func NewPolicy(settings repository.SettingsRepository, self string, now func() time.Time) *Policy {
	if now == nil {
		now = time.Now
	}
	p := &Policy{
		config: DefaultPolicyConfig(), settings: settings, self: self, familyID: self,
		now: now, directory: family.NewDirectory(), audience: map[string]audienceCacheEntry{},
	}
	p.meter = newAllowanceMeter(settings, now)
	p.meter.familyForPeer = p.familyForPeer
	if settings != nil {
		if raw, err := settings.Get(context.Background(), policySettingsKey); err == nil && raw != "" {
			var stored PolicyConfig
			if json.Unmarshal([]byte(raw), &stored) == nil && stored.Validate() == nil {
				p.config = stored
			}
		}
	}
	return p
}

func (p *Policy) Provision(ctx module.Context, store repository.Store) {
	p.mu.Lock()
	p.ctx = ctx
	if ctx.Identity != nil && ctx.Identity.Pubkey() != "" && p.self == "" {
		p.self = ctx.Identity.Pubkey()
		p.familyID = p.self
	}
	p.resolver = newResourceResolver(store, p.now)
	p.provisioned = true
	p.mu.Unlock()
}

func (p *Policy) sibling(id string) (any, bool) {
	p.mu.RLock()
	provisioned := p.provisioned
	p.mu.RUnlock()
	if !provisioned {
		return nil, false
	}
	resolved, err := p.ctx.Module(id)
	return resolved, err == nil
}

func (p *Policy) SetBase(base network.ServePolicy) {
	p.mu.Lock()
	p.base = base
	p.mu.Unlock()
}

func (p *Policy) SetOnChange(fn func(PolicyConfig)) {
	p.mu.Lock()
	p.onChange = fn
	p.mu.Unlock()
}

func (p *Policy) SetAvailability(list *family.DeviceList) {
	if list == nil {
		return
	}
	p.mu.Lock()
	p.familyID = list.Family
	p.mu.Unlock()
	p.directoryMu.Lock()
	_, _ = p.directory.Apply(list.Event)
	p.directoryMu.Unlock()
}

func (p *Policy) ApplyDeviceList(event nostr.Event) error {
	p.directoryMu.Lock()
	defer p.directoryMu.Unlock()
	_, err := p.directory.Apply(event)
	return err
}

func (p *Policy) VerifyResource(event nostr.Event) (*family.DeviceList, error) {
	p.directoryMu.RLock()
	defer p.directoryMu.RUnlock()
	return p.directory.VerifyResource(event)
}

func (p *Policy) CurrentDeviceList(familyID string) *family.DeviceList {
	p.directoryMu.RLock()
	defer p.directoryMu.RUnlock()
	return p.directory.CurrentList(familyID)
}

func (p *Policy) familyForPeer(peer string) (string, bool) {
	p.directoryMu.RLock()
	defer p.directoryMu.RUnlock()
	return p.directory.ActiveFamilyForDevice(peer)
}

func (p *Policy) Config() PolicyConfig {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return cloneConfig(p.config)
}

func cloneConfig(in PolicyConfig) PolicyConfig {
	out := in
	out.Rules = append([]Rule(nil), in.Rules...)
	for i := range out.Rules {
		out.Rules[i].Audience.People = append([]string(nil), in.Rules[i].Audience.People...)
		out.Rules[i].Audience.Tags = append([]string(nil), in.Rules[i].Audience.Tags...)
	}
	return out
}

func (p *Policy) SetConfig(ctx context.Context, config PolicyConfig) (PolicyConfig, error) {
	if err := config.Validate(); err != nil {
		return PolicyConfig{}, err
	}
	config.Revision = p.now().UnixNano()
	if p.settings != nil {
		raw, err := json.Marshal(config)
		if err != nil {
			return PolicyConfig{}, err
		}
		if err := p.settings.Save(ctx, policySettingsKey, string(raw)); err != nil {
			return PolicyConfig{}, err
		}
	}
	p.mu.Lock()
	p.config = cloneConfig(config)
	onChange := p.onChange
	p.audience = map[string]audienceCacheEntry{}
	p.mu.Unlock()
	if onChange != nil {
		onChange(cloneConfig(config))
	}
	return config, nil
}

func (p *Policy) Decide(request network.ServeRequest) network.Decision {
	decision, _ := p.evaluate(request)
	decision.PolicyManaged = true
	return decision
}

func (p *Policy) Simulate(request network.ServeRequest) SimulateResponse {
	decision, rule := p.evaluate(request)
	decision.PolicyManaged = true
	return SimulateResponse{Decision: decision, Rule: rule}
}

func (p *Policy) evaluate(request network.ServeRequest) (network.Decision, *Rule) {
	p.mu.RLock()
	resolver, config, base := p.resolver, cloneConfig(p.config), p.base
	p.mu.RUnlock()
	if resolver != nil {
		request = resolver.resolve(request)
	}
	if request.Resource.Protected {
		return network.Decision{Verdict: network.VerdictDistrusted, Reason: ReasonProtected, Explanation: "protected resources use only their specialized delivery paths"}, nil
	}
	if !config.Enabled {
		return network.Decision{Verdict: network.VerdictDistrusted, Reason: ReasonSharingDisabled}, nil
	}
	if base == nil {
		base = legacyBase{}
	}
	baseDecision := base.Decide(request)
	for i := range config.Rules {
		rule := &config.Rules[i]
		if !rule.Enabled || !p.resourceMatches(rule.Resource, request) || !p.audienceMatches(rule.Audience, request.Requester, base, baseDecision) {
			continue
		}
		decision := network.Decision{
			Verdict: baseDecision.Verdict, Reason: baseDecision.Reason, RuleID: rule.ID,
			Explanation: fmt.Sprintf("resource %s matched %s; requester matched %s", resourceName(request), rule.Resource.Scope, rule.Audience.Kind),
		}
		if request.Class == network.AskLocation {
			decision.Locations = rule.Discover
			if !rule.Discover {
				decision.Reason = ReasonRuleDenied
			}
			return decision, rule
		}
		if !rule.Serve {
			decision.Verdict = network.VerdictDistrusted
			decision.Reason = ReasonRuleDenied
			return decision, rule
		}
		if decision.Verdict == network.VerdictDistrusted {
			// An explicit later allow may override the broader distrust rule.
			decision.Verdict = network.VerdictUnknown
		}
		decision.Content = p.meter.remaining(*rule, request.Requester)
		if decision.Content.IsZero() {
			decision.Reason = network.ReasonExhausted
		}
		return decision, rule
	}
	return network.Decision{Verdict: network.VerdictDistrusted, Reason: ReasonNoMatchingRule}, nil
}

type legacyBase struct{}

func (legacyBase) Decide(request network.ServeRequest) network.Decision {
	return legacyServingForSharing(request)
}

// Kept behind one tiny adapter so the no-trust-gate posture still answers as
// trusted without exporting network's legacy implementation detail.
func legacyServingForSharing(request network.ServeRequest) network.Decision {
	d := network.Decision{Verdict: network.VerdictTrusted, Reason: network.ReasonTrustGate, Locations: true}
	if request.Class == network.AskContent || request.Class == network.AskBlob {
		d.Content = network.NoLimit
	}
	return d
}

func resourceName(request network.ServeRequest) string {
	if id := request.Resource.ID(); id != "" {
		return id
	}
	if request.Resource.MediaSHA256 != "" {
		return request.Resource.MediaSHA256
	}
	return request.Resource.Author
}

// Shareable reports whether at least one enabled matching audience may receive
// the resource. It intentionally says nothing about current requester traffic;
// Seeding combines this with the live plane state in the availability snapshot.
func (p *Policy) Shareable(request network.ServeRequest) bool {
	p.mu.RLock()
	resolver, config := p.resolver, cloneConfig(p.config)
	p.mu.RUnlock()
	if resolver != nil {
		request = resolver.resolve(request)
	}
	if !config.Enabled || request.Resource.Protected {
		return false
	}
	for _, rule := range config.Rules {
		if !rule.Enabled || !p.resourceMatches(rule.Resource, request) {
			continue
		}
		if rule.Audience.Kind == "everyone" {
			return rule.Serve
		}
		if rule.Serve {
			return true
		}
	}
	return false
}

func (p *Policy) Reserve(request network.ServeRequest, items int, bytes int64) network.Allowance {
	rule := p.ruleForMeter(request)
	if rule == nil {
		return network.Allowance{}
	}
	return p.meter.reserve(*rule, request.Requester, items, bytes)
}

func (p *Policy) Release(request network.ServeRequest, items int, bytes int64) {
	rule := p.ruleForMeter(request)
	if rule == nil {
		return
	}
	p.meter.release(*rule, request.Requester, items, bytes)
}

func (p *Policy) ruleForMeter(request network.ServeRequest) *Rule {
	config := p.Config()
	for i := range config.Rules {
		if config.Rules[i].ID == request.DecisionRuleID && config.Rules[i].Serve {
			rule := config.Rules[i]
			return &rule
		}
	}
	return nil
}

func (p *Policy) resourceMatches(selector ResourceSelector, request network.ServeRequest) bool {
	if selector.Plane == "events" && request.Class == network.AskBlob || selector.Plane == "media" && request.Class != network.AskBlob {
		return false
	}
	r := request.Resource
	if selector.MaxObjectBytes > 0 && (r.Bytes <= 0 || r.Bytes > selector.MaxObjectBytes) {
		return false
	}
	attributions := r.Attributions
	if len(attributions) == 0 {
		attributions = []network.ResourceAttribution{{Author: r.Author, ThreadID: r.ThreadID, Tags: r.Tags, Kind: r.Kind, AuthoredAt: r.AuthoredAt, Protected: r.Protected}}
	}
	for _, item := range attributions {
		if selector.MaxAgeSeconds > 0 && (item.AuthoredAt <= 0 || p.now().Unix()-item.AuthoredAt > selector.MaxAgeSeconds) {
			continue
		}
		matched := false
		switch selector.Scope {
		case "all":
			matched = true
		case "own":
			p.mu.RLock()
			self, familyID := p.self, p.familyID
			p.mu.RUnlock()
			matched = strings.EqualFold(item.Author, self) || strings.EqualFold(item.Author, familyID)
		case "author":
			matched = strings.EqualFold(item.Author, selector.Value)
		case "tag":
			matched = p.tagMatches(selector.Value, item.Tags)
		case "thread":
			matched = item.ThreadID == selector.Value || r.EventID == selector.Value
		case "event":
			matched = request.Class != network.AskBlob && r.EventID == selector.Value
		case "media":
			matched = request.Class == network.AskBlob && (r.MediaSHA256 == strings.ToLower(selector.Value) || r.MediaCID == selector.Value)
		}
		if matched {
			return true
		}
	}
	return false
}

func (p *Policy) tagMatches(wanted string, tags []string) bool {
	wanted = strings.TrimPrefix(strings.ToLower(wanted), "exact-tag:")
	if strings.HasPrefix(wanted, "group:") {
		group := strings.TrimPrefix(wanted, "group:")
		members := []string{group}
		if sibling, ok := p.sibling("rating"); ok {
			if resolver, ok := sibling.(aliasGroupReader); ok {
				if resolved, err := resolver.ResolveAliasGroup(context.Background(), group); err == nil && len(resolved) > 0 {
					members = resolved
				}
			}
		}
		for _, member := range members {
			for _, tag := range tags {
				if strings.EqualFold(member, tag) {
					return true
				}
			}
		}
		return false
	}
	for _, tag := range tags {
		if strings.EqualFold(wanted, tag) {
			return true
		}
	}
	return false
}

func (p *Policy) audienceMatches(selector AudienceSelector, requester string, base network.ServePolicy, baseDecision network.Decision) bool {
	switch selector.Kind {
	case "everyone":
		return true
	case "known":
		return baseDecision.Verdict == network.VerdictTrusted
	case "unknown":
		return baseDecision.Verdict == network.VerdictUnknown
	case "distrusted":
		return baseDecision.Verdict == network.VerdictDistrusted
	case "followers":
		return baseDecision.Reason == network.ReasonFollowsMe
	case "following":
		return baseDecision.Reason == network.ReasonIFollow
	case "contributors":
		return baseDecision.Reason == network.ReasonServedUs
	case "mutual":
		if relationships, ok := base.(relationshipPolicy); ok {
			followsMe, iFollow := relationships.Relationships(requester)
			return followsMe && iFollow
		}
		return false
	case "people":
		for _, person := range selector.People {
			if strings.EqualFold(person, requester) {
				return true
			}
		}
		return false
	case "trusted":
		if trust, ok := base.(topicTrustPolicy); ok {
			score, known := trust.TrustTopic(selector.Tags[0], requester)
			return known && score >= selector.MinimumTrust
		}
		return false
	case "family":
		familyID, ok := p.familyForPeer(requester)
		if !ok {
			return false
		}
		p.mu.RLock()
		ownFamily := p.familyID
		p.mu.RUnlock()
		if selector.Value != "" {
			return strings.EqualFold(familyID, selector.Value)
		}
		return strings.EqualFold(familyID, ownFamily)
	}
	key := selector.Kind + ":" + selector.Value + ":" + requester
	p.mu.RLock()
	cached, ok := p.audience[key]
	p.mu.RUnlock()
	if ok && p.now().Sub(cached.at) < audienceCacheTTL {
		return cached.matches
	}
	matches := false
	switch selector.Kind {
	case "local-group":
		matches = p.localGroupMatches(selector.Value, requester)
	case "circle":
		if sibling, ok := p.sibling("circle"); ok {
			if circle, ok := sibling.(circleMembershipReader); ok {
				matches, _ = circle.CurrentMember(context.Background(), selector.Value, requester)
			}
		}
	}
	p.mu.Lock()
	p.audience[key] = audienceCacheEntry{at: p.now(), matches: matches}
	p.mu.Unlock()
	return matches
}

func (p *Policy) localGroupMatches(groupID, requester string) bool {
	sibling, ok := p.sibling("sync")
	if !ok {
		return false
	}
	groups, ok := sibling.(localGroupResolver)
	if !ok {
		return false
	}
	members, tags, minimum, err := groups.ResolveLocalGroup(context.Background(), groupID)
	if err != nil {
		return false
	}
	for _, member := range members {
		if strings.EqualFold(member, requester) {
			return true
		}
	}
	if len(tags) == 0 {
		return false
	}
	ratingSibling, ok := p.sibling("rating")
	if !ok {
		return false
	}
	trust, ok := ratingSibling.(trustScoreReader)
	if !ok {
		return false
	}
	scores, err := trust.TrustScores(context.Background(), requester, tags)
	if err != nil {
		return false
	}
	best := 0.0
	for _, tag := range tags {
		if scores[tag] > best {
			best = scores[tag]
		}
	}
	if best < minimum {
		return false
	}
	rendezvousSibling, ok := p.sibling("rendezvous")
	if !ok {
		return false
	}
	active, ok := rendezvousSibling.(activeAuthorReader)
	if !ok {
		return false
	}
	for _, tag := range tags {
		authors, err := active.ActiveAuthorKeys(context.Background(), tag)
		if err == nil && slices.Contains(authors, requester) {
			return true
		}
	}
	return false
}

func (p *Policy) Close() {
	p.meter.close()
}

var _ network.ServePolicy = (*Policy)(nil)
var _ network.ContentMeter = (*Policy)(nil)
