package retention_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// subscriptionUser is the subscription tests' harness: same shape as
// newUser, but the retention module instance is pre-made and returned so
// the test can register OnSubscriptionsChanged on it — the composition
// root's own pattern (the pre-made module instance whose New override makes
// the engine use exactly that instance).
type subscriptionUser struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
	mod    *retention.Retention
}

func newSubscriptionUser(t *testing.T) *subscriptionUser {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(":memory:", sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mod := &retention.Retention{}
	info := mod.HyfaeModule()
	info.New = func() module.Module { return mod }
	e, err := engine.New(map[string]module.ModuleInfo{"retention": info},
		engine.WithSigner(id.Signer), engine.WithPublisher(&enginetest.FakeNetwork{}), engine.WithStore(store))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return &subscriptionUser{id: id, store: store, engine: e, mod: mod}
}

func (u *subscriptionUser) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	u.handleErr(t, op, req, resp, "")
}

func (u *subscriptionUser) handleErr(t *testing.T, op string, req, resp any, wantErr string) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := u.engine.Handle(context.Background(), "retention", op, payload)
	if wantErr == "" {
		if err != nil {
			t.Fatalf("retention.%s: %v", op, err)
		}
	} else {
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("retention.%s error = %v, want containing %q", op, err, wantErr)
		}
		return
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("retention.%s response: %v\n%s", op, err, out)
		}
	}
}

// The subscription ops cover ticket 03's backend half: subscribe/unsubscribe
// persist notice-scope interests, fire the change
// hook once per change (the want projection's publish trigger), and never
// disturb the exact-tag registry the existing consumers read.

func TestRetention_SubscriptionSetPersistsAndFiresHookOnce(t *testing.T) {
	u := newSubscriptionUser(t)

	var fired int
	var firedMu sync.Mutex
	u.mod.OnSubscriptionsChanged(func() {
		firedMu.Lock()
		defer firedMu.Unlock()
		fired++
	})

	var set retention.SubscriptionSetResponse
	u.handle(t, "subscription.set", retention.SubscriptionSetRequest{Subject: "person", Value: "alice"}, &set)
	assert.Equal(t, "person-notice:alice", set.Scope)
	assert.Equal(t, "person-notice", set.Kind)
	assert.Equal(t, "person-notice", set.Kind)

	// The hook fires off the op path (the 23:38 live run's fix: the
	// reconcile's signing and enqueueing must not serialize the
	// caller) — settle for the async fire before asserting.
	assert.Eventually(t, func() bool {
		firedMu.Lock()
		defer firedMu.Unlock()
		return fired == 1
	}, 2*time.Second, 10*time.Millisecond, "one change, one hook fire")
	firedMu.Lock()
	assert.Equal(t, 1, fired, "one change, one hook fire")
	firedMu.Unlock()

	var list retention.SubscriptionListResponse
	u.handle(t, "subscription.list", struct{}{}, &list)
	require.Len(t, list.Rows, 1)
	assert.Equal(t, "person-notice", list.Rows[0].Kind)
	assert.Equal(t, "alice", list.Rows[0].Value)
	assert.Equal(t, "person-notice", list.Rows[0].Kind)

	// The row is visible through the same active-interest read every
	// existing consumer uses, with its scope key distinct from the content
	// kind's.
	rows, err := u.store.Retention().ListActiveInterests(context.Background())
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "person-notice:alice", rows[0].Scope)
	assert.Equal(t, "person-notice", rows[0].Kind)
}

func TestRetention_SubscriptionRemoveFiresHookAndDropsRow(t *testing.T) {
	u := newSubscriptionUser(t)

	var fired int
	var firedMu sync.Mutex
	u.mod.OnSubscriptionsChanged(func() {
		firedMu.Lock()
		defer firedMu.Unlock()
		fired++
	})

	var set retention.SubscriptionSetResponse
	u.handle(t, "subscription.set", retention.SubscriptionSetRequest{Subject: "tag", Value: "#music"}, &set)
	assert.Equal(t, "exact-tag-notice:music", set.Scope, "tag values lose their # like the exact-tag registry")
	u.handle(t, "subscription.set", retention.SubscriptionSetRequest{Subject: "thread", Value: "root-1"}, &set)

	var removed retention.SubscriptionRemoveResponse
	u.handle(t, "subscription.remove", retention.SubscriptionRemoveRequest{Subject: "tag", Value: "music"}, &removed)
	assert.Equal(t, "exact-tag-notice:music", removed.Scope)

	// The hooks fire off the op path now (see the first test): settle
	// for all three async fires before asserting the count.
	assert.Eventually(t, func() bool {
		firedMu.Lock()
		defer firedMu.Unlock()
		return fired >= 3
	}, 2*time.Second, 10*time.Millisecond, "one fire per change: two sets and one remove")
	firedMu.Lock()
	assert.Equal(t, 3, fired, "one fire per change: two sets and one remove")
	firedMu.Unlock()

	var list retention.SubscriptionListResponse
	u.handle(t, "subscription.list", struct{}{}, &list)
	require.Len(t, list.Rows, 1)
	assert.Equal(t, "thread", list.Rows[0].Kind)

	// Removing an absent subscription is a no-op that still fires the hook —
	// the projection's reconcile is idempotent by construction. The fire
	// is async now (off the op path): settle before counting.
	u.handle(t, "subscription.remove", retention.SubscriptionRemoveRequest{Subject: "tag", Value: "music"}, &removed)
	assert.Eventually(t, func() bool {
		firedMu.Lock()
		defer firedMu.Unlock()
		return fired >= 4
	}, 2*time.Second, 10*time.Millisecond, "the absent-remove's no-op fire still lands")
	firedMu.Lock()
	assert.Equal(t, 4, fired)
	firedMu.Unlock()
}

func TestRetention_SubscriptionRejectsUnknownSubjectAndEmptyValue(t *testing.T) {
	u := newSubscriptionUser(t)

	u.handleErr(t, "subscription.set", retention.SubscriptionSetRequest{Subject: "group", Value: "x"}, nil, "person, tag, thread or thread-content")
	u.handleErr(t, "subscription.set", retention.SubscriptionSetRequest{Subject: "person", Value: "   "}, nil, "value required")
	u.handleErr(t, "subscription.remove", retention.SubscriptionRemoveRequest{Subject: "tag", Value: "#"}, nil, "value required")

	var list retention.SubscriptionListResponse
	u.handle(t, "subscription.list", struct{}{}, &list)
	assert.Empty(t, list.Rows, "rejected requests persist nothing")
}

// TestRetention_InterestSetLeavesNoticeScopesAlone pins the single-mechanism
// coexistence: the tags registry's wholesale replace deactivates exact-tag
// rows only — notice subscriptions ride the same table but are never its
// input, and the tags REQ's consumer (SubscribedTags) never sees them.
func TestRetention_InterestSetLeavesNoticeScopesAlone(t *testing.T) {
	u := newSubscriptionUser(t)

	var set retention.SubscriptionSetResponse
	u.handle(t, "subscription.set", retention.SubscriptionSetRequest{Subject: "tag", Value: "music"}, &set)
	u.handle(t, "interest.set", retention.InterestSetRequest{Tags: []string{"gigs"}}, &retention.InterestSetResponse{})

	var got retention.InterestGetResponse
	u.handle(t, "interest.get", struct{}{}, &got)
	byScope := map[string]bool{}
	for _, row := range got.Rows {
		byScope[row.Scope] = row.Subscribed
	}
	assert.True(t, byScope["exact-tag:gigs"], "interest.set still manages the exact-tag registry")
	assert.True(t, byScope["exact-tag-notice:music"], "the notice subscription is untouched")

	// The clear is explicit under the merged interest.set semantics: a
	// nil field leaves that registry untouched, so clearing the tags
	// means an empty non-nil slice — the notice scopes stay untouched
	// either way (they are a different registry).
	u.handle(t, "interest.set", retention.InterestSetRequest{Tags: []string{}}, &retention.InterestSetResponse{})
	u.handle(t, "interest.get", struct{}{}, &got)
	byScope = map[string]bool{}
	for _, row := range got.Rows {
		byScope[row.Scope] = row.Subscribed
	}
	assert.False(t, byScope["exact-tag:gigs"], "removing every tag soft-offs its registry row")
	assert.True(t, byScope["exact-tag-notice:music"], "the notice subscription survives the tags replace")

	assert.NotContains(t, u.mod.SubscribedTags(), "music",
		"the tags REQ set stays content-only")
}
