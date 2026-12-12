package post

import (
	"context"
	"time"
)

// ResetWotCacheForTest clears the module's shared trust cache between
// fixtures that mutate the same store.
func (p *Post) ResetWotCacheForTest() {
	p.wotShared.Invalidate()
}

// WidenForTest drives one widen synchronously while a contract test
// inspects its relay plan and storage effects. Production uses the queue.
func (p *Post) WidenForTest(tag string) ([]string, error) {
	return p.widenThinLiteralTagFeed(context.Background(), tag, true, nil)
}

// TestFlushQueuedWiden waits until every queued widen has completed.
func (p *Post) TestFlushQueuedWiden() {
	if p.QueuedWiden == nil {
		return
	}
	for {
		p.QueuedWiden.mu.Lock()
		pending := len(p.QueuedWiden.Pending)
		worker := p.QueuedWiden.worker
		p.QueuedWiden.mu.Unlock()
		if pending == 0 && !worker {
			return
		}
		p.drainQueuedWiden()
		time.Sleep(10 * time.Millisecond)
	}
}
