package network

import (
	"strings"
	"time"
)

// ShelfContentWait bounds how long an explicit Shelf ask waits for newly
// matching held content. It is not a discovery deadline: the open want survives
// a no-result settlement, so a peer that comes online later can still answer.
const ShelfContentWait = 30 * time.Second

// ShelfHistoryStatus distinguishes a newly issued local ask from reuse of an
// already-pending range. Pending and Issued never claim that a peer received or
// answered anything. Empty means the local queue could not accept a request.
type ShelfHistoryStatus struct {
	QueryID string
	Issued  bool
	Pending bool
}

type shelfScope struct {
	author string
	tag    string
}

type shelfWait struct {
	queryID     string
	requestedAt time.Time
	until       time.Time
	baseline    int
}

// RequestShelfHistory explicitly asks peers and relays for kind-1 posts by one
// author, preserving the active tag filter and the inclusive second boundary.
// The returned handle is the want-list handle shared with caller-visible
// status. It is a local correlation key, never a proof of peer receipt.
func (b *Backfill) RequestShelfHistory(author, tag string, until time.Time) ShelfHistoryStatus {
	if b.queue == nil || author == "" {
		return ShelfHistoryStatus{}
	}
	scope := shelfScope{author: author, tag: strings.ToLower(strings.TrimSpace(tag))}
	if !until.IsZero() {
		until = time.Unix(until.Unix(), 0)
	}
	baseline := b.countShelf(scope, until)

	b.mu.Lock()
	for _, wait := range b.pendingShelves[scope] {
		if wait.until.IsZero() || (!until.IsZero() && !until.After(wait.until)) {
			b.mu.Unlock()
			return ShelfHistoryStatus{QueryID: wait.queryID, Pending: true}
		}
	}
	wait := shelfWait{
		queryID: b.newHandle(), requestedAt: b.now(), until: until, baseline: baseline,
	}
	b.pendingShelves[scope] = append(b.pendingShelves[scope], wait)
	b.mu.Unlock()

	b.wg.Add(2)
	go func() {
		defer b.wg.Done()
		kinds := []int{KindTextNote}
		tags := []string(nil)
		if scope.tag != "" {
			tags = []string{scope.tag}
		}
		b.emitWant(WantList{
			Handle: wait.queryID, Authors: []string{scope.author},
			Kinds: kinds, Tags: tags, Until: until,
		})
		b.paginate(Gap{
			Authors: []string{scope.author}, Kinds: kinds, Tags: tags,
			Until: until, IncludeCursorSecond: true,
		})
		b.checkShelfReady()
	}()
	go func() {
		defer b.wg.Done()
		defer b.clearShelfWait(wait.queryID)
		timer := time.NewTimer(ShelfContentWait)
		defer timer.Stop()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-timer.C:
				// Only the bounded wait ends. No retraction: background delivery
				// and local ingestion can continue after a retryable no-result.
				return
			case <-ticker.C:
				b.checkShelfReady()
				if !b.shelfWaitPending(wait.queryID) {
					return
				}
			case <-b.done:
				return
			}
		}
	}()
	return ShelfHistoryStatus{QueryID: wait.queryID, Issued: true, Pending: true}
}

// IsShelfPending reports whether the scope has an outstanding bounded content
// wait. It deliberately says nothing about relay or peer completion.
// ShelfStatus lets an ordinary read rejoin an outstanding scoped ask. It
// does not create a want or mark that ask as newly issued.
func (b *Backfill) ShelfStatus(author, tag string) ShelfHistoryStatus {
	if b == nil {
		return ShelfHistoryStatus{}
	}
	scope := shelfScope{author: author, tag: strings.ToLower(strings.TrimSpace(tag))}
	b.mu.Lock()
	defer b.mu.Unlock()
	var latest shelfWait
	for _, wait := range b.pendingShelves[scope] {
		if wait.requestedAt.After(latest.requestedAt) {
			latest = wait
		}
	}
	return ShelfHistoryStatus{QueryID: latest.queryID, Pending: latest.queryID != ""}
}

func (b *Backfill) IsShelfPending(author, tag string) bool {
	if b == nil {
		return false
	}
	scope := shelfScope{author: author, tag: strings.ToLower(strings.TrimSpace(tag))}
	b.mu.Lock()
	pending := len(b.pendingShelves[scope]) > 0
	b.mu.Unlock()
	return pending
}

func (b *Backfill) shelfWaitPending(queryID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, waits := range b.pendingShelves {
		for _, wait := range waits {
			if wait.queryID == queryID {
				return true
			}
		}
	}
	return false
}

func (b *Backfill) clearShelfWait(queryID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for scope, waits := range b.pendingShelves {
		kept := waits[:0]
		for _, wait := range waits {
			if wait.queryID != queryID {
				kept = append(kept, wait)
			}
		}
		if len(kept) == 0 {
			delete(b.pendingShelves, scope)
		} else {
			b.pendingShelves[scope] = kept
		}
	}
}

// checkShelfReady is the local observation of matching ingestion. Keeping the
// captured baseline immutable across coalesced asks is what prevents content
// held before the original ask, or just revealed in a local page, from being
// mistaken for a network arrival.
func (b *Backfill) checkShelfReady() {
	b.mu.Lock()
	snapshot := make(map[shelfScope][]shelfWait, len(b.pendingShelves))
	for scope, waits := range b.pendingShelves {
		snapshot[scope] = append([]shelfWait(nil), waits...)
	}
	notify := b.onShelfReady
	b.mu.Unlock()
	for scope, waits := range snapshot {
		for _, wait := range waits {
			if b.countShelf(scope, wait.until) <= wait.baseline {
				continue
			}
			b.clearShelfWait(wait.queryID)
			if notify != nil {
				notify(wait.queryID, scope.author, scope.tag, wait.requestedAt)
			}
		}
	}
}

func (b *Backfill) countShelf(scope shelfScope, until time.Time) int {
	acceptedMembers := map[string]bool{}
	if scope.tag != "" {
		for _, chunk := range b.expandAcceptedTagWants(WantList{Tags: []string{scope.tag}}) {
			for _, tag := range chunk.Tags {
				acceptedMembers[tag] = true
			}
		}
	}
	count := 0
	for _, note := range b.store.Snapshot() {
		if note.Kind != KindTextNote || note.Author.Node.Pubkey != scope.author {
			continue
		}
		if !until.IsZero() && note.Timestamp.After(until) {
			continue
		}
		if scope.tag != "" {
			matched := false
			for _, tag := range note.Tags {
				if acceptedMembers[tag] {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		count++
	}
	return count
}

// SetShelfReadyNotifier installs the same-query-ID signal used by the app's
// network status center. It fires only after newly matching held content rises
// above the original baseline, never merely because an outstanding wait ends.
func (b *Backfill) SetShelfReadyNotifier(fn func(queryID string, requestedAt time.Time)) {
	if fn == nil {
		b.SetShelfReadyNotifierWithScope(nil)
		return
	}
	b.SetShelfReadyNotifierWithScope(func(queryID, _, _ string, requestedAt time.Time) {
		fn(queryID, requestedAt)
	})
}

// SetShelfReadyNotifierWithScope also carries the original author and tag so
// readiness navigation can return to the exact author's public activity page.
func (b *Backfill) SetShelfReadyNotifierWithScope(fn func(queryID, author, tag string, requestedAt time.Time)) {
	b.mu.Lock()
	b.onShelfReady = fn
	b.mu.Unlock()
}
