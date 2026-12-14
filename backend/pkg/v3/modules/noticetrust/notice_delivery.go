package noticetrust

import (
	"context"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// noticeWait is one subscribed delivery, not one network request. Several
// forwarders can point at the same post: resolution is shared, audit and
// notification remain per edition.
type noticeWait struct {
	coord string
	key   string
	data  network.PostNotice
	at    time.Time
	ctx   module.Context
}

type noticeDeliveryState struct {
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	stopped   bool
	waiting   map[string][]noticeWait
	inflight  map[string]bool
	completed map[string]struct{}
	wg        sync.WaitGroup
}

func newNoticeDeliveryState(ctx context.Context) *noticeDeliveryState {
	ctx, cancel := context.WithCancel(ctx)
	return &noticeDeliveryState{
		ctx: ctx, cancel: cancel,
		waiting: make(map[string][]noticeWait), inflight: make(map[string]bool),
		completed: make(map[string]struct{}),
	}
}

// initNoticeDelivery resets module-scoped state on re-Provision. The old
// query is cancelled before its sibling modules/storage can be torn down.
func (n *NoticeTrust) initNoticeDelivery(ctx module.Context) {
	n.mu.Lock()
	old := n.delivery
	n.delivery = newNoticeDeliveryState(ctx)
	n.mu.Unlock()
	if old != nil {
		old.cancel()
		old.wg.Wait()
	}
}

// stopNoticeDelivery reaches every resolution, including one without a
// later audit tick. It is safe on a fixture that never started Run.
func (n *NoticeTrust) stopNoticeDelivery() {
	n.mu.Lock()
	d := n.delivery
	n.mu.Unlock()
	if d == nil {
		return
	}
	d.mu.Lock()
	if d.stopped {
		d.mu.Unlock()
		return
	}
	d.stopped = true
	d.cancel()
	d.mu.Unlock()
	d.wg.Wait()
}

// deliveryState is only a zero-value fallback for isolated unit fixtures;
// production initializes delivery during Provision.
func (n *NoticeTrust) deliveryState(ctx module.Context) *noticeDeliveryState {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.delivery == nil {
		n.delivery = newNoticeDeliveryState(ctx)
	}
	return n.delivery
}

func noticeCoordinate(n network.PostNotice) string {
	return n.From + "\x00" + n.Author
}

func noticeCompletionKey(n network.PostNotice) string {
	return noticeCoordinate(n) + "\x00" + n.PostID
}

// queueNoticeDelivery subscribes to resolution of an already matched
// notice. It never does network I/O on the engine-ingest goroutine.
func (n *NoticeTrust) queueNoticeDelivery(ctx module.Context, notice network.PostNotice, at time.Time) {
	d := n.deliveryState(ctx)
	key := noticeCompletionKey(notice)
	w := noticeWait{coord: noticeCoordinate(notice), key: key, data: notice, at: at, ctx: ctx}
	start := false
	d.mu.Lock()
	if d.stopped {
		d.mu.Unlock()
		return
	}
	if _, done := d.completed[key]; !done {
		duplicate := false
		for _, existing := range d.waiting[notice.PostID] {
			duplicate = duplicate || existing.key == key
		}
		if !duplicate {
			d.waiting[notice.PostID] = append(d.waiting[notice.PostID], w)
		}
		if len(d.waiting[notice.PostID]) > 0 && !d.inflight[notice.PostID] {
			d.inflight[notice.PostID] = true
			d.wg.Add(1)
			start = true
		}
	}
	d.mu.Unlock()
	if start {
		go n.resolveNoticePost(d.ctx, notice.PostID)
	}
}

// retryNoticeDelivery joins an existing request after its referenced
// event reaches the ordinary pump or after a previously failed direct ask.
func (n *NoticeTrust) retryNoticeDelivery(ctx context.Context, postID string) {
	n.mu.Lock()
	d := n.delivery
	n.mu.Unlock()
	if d == nil {
		return
	}
	d.mu.Lock()
	start := !d.stopped && len(d.waiting[postID]) > 0 && !d.inflight[postID]
	if start {
		d.inflight[postID] = true
		d.wg.Add(1)
	}
	d.mu.Unlock()
	if start {
		go n.resolveNoticePost(ctx, postID)
	}
}

func (n *NoticeTrust) resolveNoticePost(ctx context.Context, postID string) {
	n.mu.Lock()
	d := n.delivery
	resolve := n.resolve
	n.mu.Unlock()
	resolved := false
	found := false
	defer func() {
		d.mu.Lock()
		delete(d.inflight, postID)
		d.mu.Unlock()
		d.wg.Done()
		if resolved && found {
			// A newer forwarder may have joined after the result snapshot.
			// Only a found result can finish that remainder immediately;
			// empty results stay pending for the post-arrival/audit retry.
			n.retryNoticeDelivery(ctx, postID)
		}
	}()
	if d == nil || resolve == nil {
		return
	}
	// The waiter snapshot may name different authors in hostile input;
	// ResolvePost's first waiter's author is only the routing hint. The
	// signed author's equality check below is authoritative for each.
	d.mu.Lock()
	waiting := append([]noticeWait(nil), d.waiting[postID]...)
	d.mu.Unlock()
	if len(waiting) == 0 {
		return
	}
	note, found, err := resolve.ResolvePost(ctx, waiting[0].data.Author, postID)
	if err != nil {
		return // still pending: pump arrival or the audit sweep retries it
	}
	resolved = true
	n.offerNoticeResolution(ctx, postID, note, found)
}

// offerNoticeResolution delivers an already resolved local post to every
// waiting edition. Trust audit and user display deliberately share that
// result; a wrong signer can never produce an ordinary subscription notice.
func (n *NoticeTrust) offerNoticeResolution(ctx context.Context, postID string, note network.Note, found bool) {
	n.mu.Lock()
	d := n.delivery
	n.mu.Unlock()
	if d == nil {
		return
	}
	d.mu.Lock()
	waiting := append([]noticeWait(nil), d.waiting[postID]...)
	d.mu.Unlock()
	processed := make([]noticeWait, 0, len(waiting))
	for _, w := range waiting {
		signer := ""
		if found {
			signer = note.Author.Node.Pubkey
		}
		verdict, _, _ := n.applyAudit(w.ctx, w.data, found, signer, w.at)
		if !found && verdict == verdictPending {
			// An answered-empty lookup is inconclusive until NoticeAuditTTL,
			// not completion. Keep the waiter so noticeArrived can retry when
			// the referenced post reaches the ordinary pump.
			continue
		}
		processed = append(processed, w)
		if !found || signer != w.data.Author {
			continue
		}
		// Replaceable-latest: a newer edition arriving during fetch wins.
		n.mu.Lock()
		current := n.held[w.coord]
		latest := current != nil && current.notice.PostID == w.data.PostID
		n.mu.Unlock()
		if !latest || !n.matchesNotice(w.ctx, w.data) {
			continue
		}
		n.mu.Lock()
		record := n.deliveries
		n.mu.Unlock()
		if record != nil {
			record(w.data.From)
		}
		if w.ctx.Notify != nil {
			_ = w.ctx.Notify.Notify(w.ctx, module.Notification{
				Type: "notice.post", For: n.self,
				Payload: map[string]any{
					"author": w.data.Author, "postId": w.data.PostID, "forwarder": w.data.From,
				},
			})
		}
	}
	d.finishResolvedPost(postID, processed)
}

// finishResolvedPost removes exactly the snapshotted waiters after an
// actual answer (nil error). Arrivals that joined during resolution stay
// pending for the next pass. Errors remove none of them.
func (d *noticeDeliveryState) finishResolvedPost(postID string, processed []noticeWait) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(processed) == 0 {
		return
	}
	done := make(map[string]struct{}, len(processed))
	for _, w := range processed {
		done[w.key] = struct{}{}
		d.completed[w.key] = struct{}{}
	}
	remaining := d.waiting[postID][:0]
	for _, w := range d.waiting[postID] {
		if _, handled := done[w.key]; !handled {
			remaining = append(remaining, w)
		}
	}
	if len(remaining) == 0 {
		delete(d.waiting, postID)
		return
	}
	d.waiting[postID] = remaining
}
