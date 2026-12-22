package moderation_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	moderation "nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

func newReviewUser(t *testing.T, net *enginetest.FakeNetwork) (*user, *moderation.Moderation) {
	t.Helper()
	mod := &moderation.Moderation{}
	info := mod.HyfaeModule()
	info.New = func() module.Module { return mod }
	u := newUserModules(t, net, map[string]module.ModuleInfo{
		"moderation": info,
		"rating":     (&rating.Rating{}).HyfaeModule(),
	})
	return u, mod
}

func TestMediaReviewRequiredUsesTrustAndSevereValues(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, aliceMod := newReviewUser(t, net)
	bob, _ := newReviewUser(t, net)
	const hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	bob.handle(t, "moderation", "flagMedia", moderation.FlagMediaRequest{
		SHA256: hash, Namespace: "ugc", Value: "csam", Reason: "review this claim",
	}, nil)

	if aliceMod.MediaReviewRequired(context.Background(), hash) {
		t.Fatal("an untrusted accusation paused automatic retrieval")
	}
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	if !aliceMod.MediaReviewRequired(context.Background(), hash) {
		t.Fatal("a trusted severe accusation did not pause automatic retrieval")
	}

	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{
		Prefs: map[string]string{"csam": "none"},
	}, nil)
	if aliceMod.MediaReviewRequired(context.Background(), hash) {
		t.Fatal("the viewer's explicit badge/none preference did not disable the gate")
	}
}
