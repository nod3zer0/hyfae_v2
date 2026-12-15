package hyfsim

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSimNoticeTrustReaderCoalescesStaleRefreshes(t *testing.T) {
	const readers = 32
	started := make(chan struct{}, readers)
	release := make(chan struct{})
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	defer closeRelease()

	var calls atomic.Int32
	reader := &simNoticeTrustReader{
		cache: map[string]simTrustEntry{
			"fwd": {score: 0.9, at: time.Now().Add(-2 * simTrustCacheTTL)},
		},
		computeScore: func(string) float64 {
			calls.Add(1)
			started <- struct{}{}
			<-release
			return 0.25
		},
	}

	var wg sync.WaitGroup
	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.Equal(t, 0.9, reader.NoticeTrust("fwd"),
				"a stale read stays non-blocking while its one refresh runs")
		}()
	}
	wg.Wait()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("the stale score never started a background refresh")
	}
	assert.Equal(t, int32(1), calls.Load(),
		"simultaneous stale reads must share one WoT rehydrate")

	closeRelease()
	require.Eventually(t, func() bool {
		return reader.NoticeTrust("fwd") == 0.25
	}, time.Second, 5*time.Millisecond, "the completed refresh publishes the new trust verdict")
	assert.Equal(t, int32(1), calls.Load(), "the fresh score does not trigger another refresh")
}
