package topic_test

import (
	"context"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	topic "nod3zer0/hyfae-v2/backend/pkg/v3/modules/topic"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
)

// Network-pooling ticket 03: interest-gated auto topic signals — the
// atlas's per-tag top relays published as kind:30002 editions, but only
// for tags this node has itself posted under, only when the top set
// changed, at most once per cadence, and never before the explicit
// opt-in.

func shrinkAutoCadence(t *testing.T) {
	t.Helper()
	topic.AutoSignalCadence = 20 * time.Millisecond
	t.Cleanup(func() { topic.AutoSignalCadence = 24 * time.Hour })
}

// ownPostEvent is one of this node's kind:1 posts carrying tags.
func ownPostEvent(author string, tags ...string) nostr.Event {
	evtTags := nostr.Tags{}
	for _, tag := range tags {
		evtTags = append(evtTags, nostr.Tag{"t", tag})
	}
	return nostr.Event{PubKey: author, Kind: 1, CreatedAt: nostr.Now(), Tags: evtTags}
}

func TestTopic_AutoSignalsPublishAtlasTopRelays(t *testing.T) {
	shrinkAutoCadence(t)
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	// The atlas has observed one tag-active relay.
	for range 5 {
		alice.view.RecordTagActivity("mycology", "wss://hub.example/")
	}

	// Opt in (off by default), then post under the tag — the interest
	// gate's whole evidence.
	var resp topic.AutoSignalsResponse
	alice.handle(t, "topic", "autoSignals", topic.AutoSignalsRequest{Enabled: true}, &resp)
	assert.True(t, resp.Enabled)
	require.NoError(t, net.Publish(context.Background(), ownPostEvent(alice.pubkey(), "mycology")))

	// The auto-edition follows: alice's own signed kind:30002 naming the
	// atlas's top relay for the tag she posted under.
	require.Eventually(t, func() bool {
		for _, evt := range net.ofKind(topic.KindSignal) {
			if evt.PubKey != alice.pubkey() {
				continue
			}
			d := evt.Tags.Find("d")
			if len(d) == 2 && d[1] == "mycology" {
				return true
			}
		}
		return false
	}, 2*time.Second, 20*time.Millisecond, "atlas top relay auto-signaled after own post")
}

func TestTopic_AutoSignalsStayQuietWithoutInterestOrOptIn(t *testing.T) {
	shrinkAutoCadence(t)
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	// Atlas activity alone: no own post, no interest — no signal.
	for range 5 {
		alice.view.RecordTagActivity("mycology", "wss://hub.example/")
	}
	time.Sleep(100 * time.Millisecond)
	assert.Empty(t, net.ofKind(topic.KindSignal), "atlas activity without own-post interest publishes nothing")

	// Interest without the opt-in: still silent — the default is quiet.
	require.NoError(t, net.Publish(context.Background(), ownPostEvent(alice.pubkey(), "mycology")))
	time.Sleep(100 * time.Millisecond)
	assert.Empty(t, net.ofKind(topic.KindSignal), "no opt-in, no auto-editions — off by default")
}

func TestTopic_AutoSignalsChangeGateHoldsSteady(t *testing.T) {
	shrinkAutoCadence(t)
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	for range 5 {
		alice.view.RecordTagActivity("mycology", "wss://hub.example/")
	}
	var resp topic.AutoSignalsResponse
	alice.handle(t, "topic", "autoSignals", topic.AutoSignalsRequest{Enabled: true}, &resp)
	require.NoError(t, net.Publish(context.Background(), ownPostEvent(alice.pubkey(), "mycology")))

	// Wait for the first edition.
	require.Eventually(t, func() bool {
		for _, evt := range net.ofKind(topic.KindSignal) {
			if evt.PubKey == alice.pubkey() {
				return true
			}
		}
		return false
	}, 2*time.Second, 20*time.Millisecond)

	// Many cadence ticks with an UNCHANGED atlas: the change gate must
	// hold — byte-identical republication is suppressed, so exactly one
	// edition exists for the tag.
	time.Sleep(200 * time.Millisecond)
	count := 0
	for _, evt := range net.ofKind(topic.KindSignal) {
		if evt.PubKey == alice.pubkey() {
			d := evt.Tags.Find("d")
			if len(d) == 2 && d[1] == "mycology" {
				count++
			}
		}
	}
	assert.Equal(t, 1, count, "an unchanged top-2 set republishes nothing")
}

func TestTopic_AutoSignalsCapAtTenTags(t *testing.T) {
	shrinkAutoCadence(t)
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	// The node posted under 12 tags; the atlas observed all of them. The
	// cardinality cap must keep auto-editions to maxAutoSignaledTags.
	var tags []string
	for i := range 12 {
		tag := string(rune('a' + i))
		tags = append(tags, tag)
		for range 5 {
			alice.view.RecordTagActivity(tag, "wss://hub-"+tag+".example/")
		}
	}
	// Most recent interest first, so the newest tags are the ones kept.
	for i := len(tags) - 1; i >= 0; i-- {
		evt := ownPostEvent(alice.pubkey(), tags[i])
		require.NoError(t, net.Publish(context.Background(), evt))
		time.Sleep(2 * time.Millisecond) // distinct interest stamps, newest last
	}
	var resp topic.AutoSignalsResponse
	alice.handle(t, "topic", "autoSignals", topic.AutoSignalsRequest{Enabled: true}, &resp)

	require.Eventually(t, func() bool {
		return len(net.ofKind(topic.KindSignal)) >= 10
	}, 2*time.Second, 20*time.Millisecond)
	time.Sleep(100 * time.Millisecond)

	d := map[string]int{}
	for _, evt := range net.ofKind(topic.KindSignal) {
		if evt.PubKey == alice.pubkey() {
			if dt := evt.Tags.Find("d"); len(dt) == 2 {
				d[dt[1]]++
			}
		}
	}
	assert.Len(t, d, 10, "auto-editions capped at maxAutoSignaledTags")
}
