package sharing

import (
	"context"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

type memorySettings map[string]string

func (m memorySettings) Get(_ context.Context, key string) (string, error) { return m[key], nil }
func (m memorySettings) Save(_ context.Context, key, value string) error   { m[key] = value; return nil }

type baseStub struct {
	verdict           network.Verdict
	reason            string
	followsMe, follow bool
	topicScore        float64
	topicKnown        bool
}

func (b baseStub) Decide(network.ServeRequest) network.Decision {
	return network.Decision{Verdict: b.verdict, Reason: b.reason}
}
func (b baseStub) Relationships(string) (bool, bool)         { return b.followsMe, b.follow }
func (b baseStub) TrustTopic(string, string) (float64, bool) { return b.topicScore, b.topicKnown }

func eventRequest(author string) network.ServeRequest {
	return network.ServeRequest{Requester: strings.Repeat("11", 32), Class: network.AskContent, Resource: network.Resource{
		EventID: strings.Repeat("ab", 32), Author: author, Kind: 1, Tags: []string{"music"}, Bytes: 512, AuthoredAt: time.Now().Unix(),
	}}
}

func TestDefaultPolicyPreservesDiscoveryAndWelcomeAllowance(t *testing.T) {
	now := time.Unix(1000, 0)
	p := NewPolicy(nil, strings.Repeat("aa", 32), func() time.Time { return now })
	p.SetBase(baseStub{verdict: network.VerdictUnknown, reason: network.ReasonUnknown})
	request := eventRequest("author")
	decision := p.Decide(request)
	if decision.RuleID != "default-welcome" || decision.Content.Items != network.BudgetWelcomeItems || decision.Content.Bytes != network.BudgetWelcomeBytes {
		t.Fatalf("unknown decision = %+v", decision)
	}
	request.Class = network.AskLocation
	if !p.Decide(request).Locations {
		t.Fatal("default discovery closed for an unknown requester")
	}
	p.SetBase(baseStub{verdict: network.VerdictDistrusted, reason: network.ReasonWoTDistrusted})
	if !p.Decide(request).Locations {
		t.Fatal("default discovery closed for a distrusted requester")
	}
	request.Class = network.AskContent
	if got := p.Decide(request); got.Verdict != network.VerdictDistrusted || !got.Content.IsZero() {
		t.Fatalf("distrusted content decision = %+v", got)
	}
}

func TestFirstMatchResourceRuleAndProtectedBoundary(t *testing.T) {
	p := NewPolicy(nil, "self", nil)
	p.SetBase(baseStub{verdict: network.VerdictUnknown})
	alice, bob := strings.Repeat("aa", 32), strings.Repeat("bb", 32)
	config := PolicyConfig{Enabled: true, Rules: []Rule{
		{ID: "allow-alice", Enabled: true, Resource: ResourceSelector{Scope: "author", Value: alice}, Audience: AudienceSelector{Kind: "everyone"}, Discover: true, Serve: true},
		{ID: "deny-public", Enabled: true, Resource: ResourceSelector{Scope: "all"}, Audience: AudienceSelector{Kind: "everyone"}},
	}}
	if _, err := p.SetConfig(context.Background(), config); err != nil {
		t.Fatal(err)
	}
	if got := p.Decide(eventRequest(alice)); got.RuleID != "allow-alice" || got.Content.Uncapped() == false {
		t.Fatalf("specific allow = %+v", got)
	}
	denied := p.Decide(eventRequest(bob))
	if denied.RuleID != "deny-public" || denied.Verdict != network.VerdictDistrusted {
		t.Fatalf("broad deny = %+v", denied)
	}
	protected := eventRequest(alice)
	protected.Resource.Protected = true
	if got := p.Decide(protected); got.Reason != ReasonProtected {
		t.Fatalf("protected decision = %+v", got)
	}
}

func TestMediaSizeUsesWholeObjectNotChunk(t *testing.T) {
	p := NewPolicy(nil, "self", nil)
	p.SetBase(baseStub{verdict: network.VerdictUnknown})
	config := PolicyConfig{Enabled: true, Rules: []Rule{{
		ID: "small-media", Enabled: true, Resource: ResourceSelector{Scope: "media", Value: strings.Repeat("cc", 32), MaxObjectBytes: 1024},
		Audience: AudienceSelector{Kind: "everyone"}, Serve: true,
	}}}
	if _, err := p.SetConfig(context.Background(), config); err != nil {
		t.Fatal(err)
	}
	request := network.MediaServeRequest(strings.Repeat("11", 32), strings.Repeat("cc", 32), "cid", 16)
	request.Resource.Bytes = 2048
	if got := p.Decide(request); got.Reason != ReasonNoMatchingRule {
		t.Fatalf("large object matched small-chunk rule: %+v", got)
	}
}

func TestAllowancePoolAndVerifiedFamilyAggregation(t *testing.T) {
	now := time.Unix(1000, 0)
	newLimitedPolicy := func() *Policy {
		p := NewPolicy(nil, "self", func() time.Time { return now })
		p.SetBase(baseStub{verdict: network.VerdictUnknown})
		config := PolicyConfig{Enabled: true, Rules: []Rule{{
			ID: "limited", Enabled: true, Resource: ResourceSelector{Scope: "all"}, Audience: AudienceSelector{Kind: "everyone"}, Serve: true,
			Limit: RuleLimit{Items: 10, Bytes: 100, WindowSeconds: 3600, PerRequester: true, PoolItems: 20, PoolBytes: 150, PoolWindowSeconds: 3600},
		}}}
		if _, err := p.SetConfig(context.Background(), config); err != nil {
			t.Fatal(err)
		}
		return p
	}
	reserve := func(p *Policy, peer string, bytes int64) network.Allowance {
		request := eventRequest("author")
		request.Requester = peer
		decision := p.Decide(request)
		request.DecisionRuleID = decision.RuleID
		return p.Reserve(request, 1, bytes)
	}
	t.Run("outer pool bounds key rotation", func(t *testing.T) {
		p := newLimitedPolicy()
		if got := reserve(p, strings.Repeat("11", 32), 100); got.Bytes != 100 {
			t.Fatalf("first reservation = %+v", got)
		}
		if got := reserve(p, strings.Repeat("22", 32), 100); got.Bytes != 50 {
			t.Fatalf("second reservation should be pool-truncated, got %+v", got)
		}
		if got := reserve(p, strings.Repeat("33", 32), 1); !got.IsZero() {
			t.Fatalf("third identity bypassed the shared pool: %+v", got)
		}
	})
	t.Run("devices share one family allowance", func(t *testing.T) {
		p := newLimitedPolicy()
		master, err := identity.Generate()
		if err != nil {
			t.Fatal(err)
		}
		first, err := identity.Generate()
		if err != nil {
			t.Fatal(err)
		}
		second, err := identity.Generate()
		if err != nil {
			t.Fatal(err)
		}
		roster, err := family.Enroll(master.Signer, first.Signer, "first", nil, now)
		if err != nil {
			t.Fatal(err)
		}
		roster, err = family.Enroll(master.Signer, second.Signer, "second", roster, now)
		if err != nil {
			t.Fatal(err)
		}
		p.SetAvailability(roster)
		if got := reserve(p, first.Signer.Pubkey(), 100); got.Bytes != 100 {
			t.Fatalf("first family device reservation = %+v", got)
		}
		if got := reserve(p, second.Signer.Pubkey(), 1); !got.IsZero() {
			t.Fatalf("second family device received a fresh allowance: %+v", got)
		}
	})
}

func TestAudienceMatchingAndSimulatorExplanation(t *testing.T) {
	p := NewPolicy(nil, "self", nil)
	base := baseStub{verdict: network.VerdictUnknown, followsMe: true, follow: true, topicScore: 0.8, topicKnown: true}
	p.SetBase(base)
	peer := strings.Repeat("11", 32)
	for _, audience := range []AudienceSelector{
		{Kind: "people", People: []string{peer}},
		{Kind: "mutual"},
		{Kind: "trusted", Tags: []string{"music"}, MinimumTrust: 0.7},
	} {
		if !p.audienceMatches(audience, peer, base, base.Decide(network.ServeRequest{})) {
			t.Fatalf("audience did not match: %+v", audience)
		}
	}
	config := PolicyConfig{Enabled: true, Rules: []Rule{{
		ID: "explain-me", Enabled: true, Resource: ResourceSelector{Scope: "tag", Value: "music"},
		Audience: AudienceSelector{Kind: "trusted", Tags: []string{"music"}, MinimumTrust: 0.7}, Serve: true,
	}}}
	if _, err := p.SetConfig(context.Background(), config); err != nil {
		t.Fatal(err)
	}
	result := p.Simulate(eventRequest("author"))
	if result.Rule == nil || result.Rule.ID != "explain-me" || result.Decision.RuleID != "explain-me" || result.Decision.Explanation == "" {
		t.Fatalf("simulation = %+v", result)
	}
}

type localGroupsFake struct{}

func (localGroupsFake) ResolveLocalGroup(context.Context, string) ([]string, []string, float64, error) {
	return []string{"explicit"}, []string{"music"}, 0.7, nil
}

type trustFake struct{}

func (trustFake) TrustScores(_ context.Context, person string, tags []string) (map[string]float64, error) {
	scores := map[string]float64{}
	for _, tag := range tags {
		scores[tag] = 0.8
	}
	return scores, nil
}
func (trustFake) ResolveAliasGroup(context.Context, string) ([]string, error) {
	return []string{"music", "folk"}, nil
}

type activeFake struct{}

func (activeFake) ActiveAuthorKeys(context.Context, string) ([]string, error) {
	return []string{"dynamic"}, nil
}

type circleFake struct{}

func (circleFake) CurrentMember(_ context.Context, _, person string) (bool, error) {
	return person == "member", nil
}

func TestDynamicGroupCircleAndAcceptedTagAudiences(t *testing.T) {
	ctx := module.NewContext(module.ContextParams{Parent: context.Background(), Resolve: func(id string) (any, error) {
		switch id {
		case "sync":
			return localGroupsFake{}, nil
		case "rating":
			return trustFake{}, nil
		case "rendezvous":
			return activeFake{}, nil
		case "circle":
			return circleFake{}, nil
		default:
			return nil, nil
		}
	}})
	p := NewPolicy(nil, "self", nil)
	p.Provision(ctx, nil)
	p.SetBase(baseStub{verdict: network.VerdictUnknown})
	for _, test := range []struct {
		audience AudienceSelector
		peer     string
		want     bool
	}{
		{AudienceSelector{Kind: "local-group", Value: "friends"}, "explicit", true},
		{AudienceSelector{Kind: "local-group", Value: "friends"}, "dynamic", true},
		{AudienceSelector{Kind: "local-group", Value: "friends"}, "inactive", false},
		{AudienceSelector{Kind: "circle", Value: "circle"}, "member", true},
		{AudienceSelector{Kind: "circle", Value: "circle"}, "former", false},
	} {
		if got := p.audienceMatches(test.audience, test.peer, baseStub{}, network.Decision{}); got != test.want {
			t.Errorf("audience %+v peer %s = %v, want %v", test.audience, test.peer, got, test.want)
		}
	}
	if !p.tagMatches("group:music", []string{"folk"}) {
		t.Fatal("accepted alias group did not match its member tag")
	}
}

func TestPolicyResetRestoresDefaults(t *testing.T) {
	settings := memorySettings{}
	s := &Sharing{policy: NewPolicy(settings, "self", nil)}
	custom := DefaultPolicyConfig()
	custom.UploadBytesPerSecond = 4096
	custom.Rules = nil
	if _, err := s.handlePolicySet(context.Background(), PolicySetRequest{Policy: custom}); err != nil {
		t.Fatal(err)
	}
	response, err := s.handlePolicyReset(context.Background(), struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if response.Policy.UploadBytesPerSecond != 0 || len(response.Policy.Rules) != len(DefaultPolicyConfig().Rules) {
		t.Fatalf("reset policy = %+v", response.Policy)
	}
	if settings[policySettingsKey] == "" {
		t.Fatal("reset was not persisted")
	}
}
