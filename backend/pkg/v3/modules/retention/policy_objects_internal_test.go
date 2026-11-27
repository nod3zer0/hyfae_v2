package retention

import (
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// Object subscriptions (the objects feature, grilling Q6): a note
// carrying a subscribed link or media hash is active content exactly
// like a subscribed tag's, and its object scopes ride the activity
// window math.
func TestObjectTier_SubscribedObjectIsActive(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	object := repository.LogicalObject{
		ObjectID:   "note:kind-1:abc",
		Kind:       "note:kind-1",
		Author:     "stranger",
		Objects:    []string{"url:https://example.com/a", "sha256:beef"},
		AuthoredAt: now.Add(-time.Hour).Unix(),
	}
	// No subscriptions: outside every active-interest tier.
	tier, active := objectTier(object, nil, nil, nil, nil, now)
	if active || tier != tierLRUOutsideActive {
		t.Fatalf("unsubscribed object tier = %s active=%v, want LRU inactive", tier, active)
	}
	// Subscribed link: newest-active tier, inside the window.
	subscribed := map[string]bool{"url:https://example.com/a": true}
	activity := map[string]int64{"url:https://example.com/a": now.Add(-time.Hour).Unix()}
	tier, active = objectTier(object, nil, nil, subscribed, activity, now)
	if !active || tier != tierNewestActive {
		t.Fatalf("subscribed-object tier = %s active=%v, want newest active", tier, active)
	}
	// Subscribed media hash, same rule.
	hashSubscribed := map[string]bool{"sha256:beef": true}
	tier, active = objectTier(object, nil, nil, hashSubscribed, nil, now)
	if !active {
		t.Fatalf("subscribed hash tier = %s active=%v, want active", tier, active)
	}
}
