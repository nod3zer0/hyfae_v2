package sharing

import (
	"context"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

type mirrorSpy struct{ cids []string }

func (m *mirrorSpy) EnqueueMirror(_ context.Context, cid string) error {
	m.cids = append(m.cids, cid)
	return nil
}

func TestMirrorOnceEnqueuesOnlyMatchingPublicMedia(t *testing.T) {
	fx := newStatusFixture(t)
	spy := &mirrorSpy{}
	ctx := module.NewContext(module.ContextParams{Parent: context.Background(), Resolve: func(string) (any, error) {
		return spy, nil
	}})
	fx.policy.Provision(ctx, fx.store)
	module := &Sharing{policy: fx.policy}
	config := fx.policy.Config()
	config.Rules = append([]Rule{{
		ID: "public-mirror", Enabled: true,
		Resource: ResourceSelector{Scope: "media", Value: fx.sha},
		Audience: AudienceSelector{Kind: "people", People: []string{strings.Repeat("11", 32)}},
		Mirror:   true,
	}}, config.Rules...)
	if _, err := fx.policy.SetConfig(context.Background(), config); err != nil {
		t.Fatal(err)
	}
	if err := module.mirrorOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := module.mirrorOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(spy.cids) != 2 || spy.cids[0] != "cid-one" || spy.cids[1] != "cid-one" {
		t.Fatalf("mirror enqueues = %v; outbox, not this call, owns dedupe", spy.cids)
	}
}
