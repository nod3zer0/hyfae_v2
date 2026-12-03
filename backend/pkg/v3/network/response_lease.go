package network

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

const (
	responseRole = RoleMaintenance
	// WantResponseQuietPeriod bounds an idle listening lease, never the
	// durable request. An accepted answer/retry extends the listener,
	// while an open watched request stays eligible for later revalidation.
	WantResponseQuietPeriod = 30 * time.Second
)

type responseRequest struct {
	handle    string
	kind      int
	note      Note
	ids       map[string]struct{}
	accepted  map[string]bool
	expiresAt time.Time
}

type responseSession struct {
	sub      *Subscription
	contents []*Subscription
	requests map[string]*responseRequest
	timer    *time.Timer
}

func (s *responseSession) close() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.sub.Cancel()
	for _, sub := range s.contents {
		sub.Cancel()
	}
}

// responseBroker aggregates outstanding handles over one response listener
// per relay. It does not own durable fulfillment: expiring or cancelling its
// listener never cancels a Backfill pending/observers-open work item.
// ResponseJournalRow is the durable consequence of an actual relay accepting
// one coordination request. It is not evidence of fulfillment. Content is the
// signed protocol JSON, parsed again by the restored requester to validate the
// same handle and ID scope it originally sent.
type ResponseJournalRow struct {
	Handle     string
	RelayID    string
	Kind       int
	Content    string
	AcceptedAt int64
}

// ResponseJournal stores accepted request publications, not transient listener
// health. It survives disconnect/restart so response coverage can be reattached
// without minting a new handle or silently closing the underlying request.
type ResponseJournal interface {
	RecordResponse(context.Context, ResponseJournalRow) error
	ListResponses(context.Context) ([]ResponseJournalRow, error)
	ClearResponse(context.Context, string) error
}

type responseBroker struct {
	conn     *ConnectionManager
	mu       sync.Mutex
	sessions map[string]*responseSession
	handle   func(Note)
	journal  ResponseJournal
	idle     time.Duration
	closed   bool
}

func newResponseBroker(conn *ConnectionManager) *responseBroker {
	return &responseBroker{conn: conn, sessions: make(map[string]*responseSession), idle: WantResponseQuietPeriod}
}

// SetResponseHandler registers the ordinary Backfill delivery boundary for
// correlated Have/fetch/content responses. Uncorrelated traffic cannot reach it.
func (c *ConnectionManager) responseBook() *responseBroker {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.responses == nil {
		c.responses = newResponseBroker(c)
	}
	return c.responses
}

// SetResponseJournal installs durable accepted-publication replay. A restore
// reattaches listeners only: payloads are contributor-signed, not local content,
// and a missed answer remains pending rather than becoming a false completion.
func (c *ConnectionManager) SetResponseJournal(journal ResponseJournal) {
	b := c.responseBook()
	b.mu.Lock()
	b.journal = journal
	b.mu.Unlock()
	if journal == nil {
		return
	}
	rows, err := journal.ListResponses(context.Background())
	if err != nil {
		log.Printf("network: restore responses: %v", err)
		return
	}
	for _, row := range rows {
		note := Note{Kind: row.Kind, Content: row.Content}
		if got := responseHandleForPublish(note); got != row.Handle {
			log.Printf("network: response journal %s/%s: handle mismatch", row.Handle, row.RelayID)
			continue
		}
		// Age is not a removal reason here: a standing want's recorded
		// acceptance is legitimately old, and its ledger row keeps the
		// scope outstanding so nothing republishes — dropping the row
		// would leave a durable want deaf. The restored listener expires
		// on its own through the quiet period when nothing answers.
		req := &responseRequest{handle: row.Handle, kind: note.Kind, note: note,
			accepted: map[string]bool{row.RelayID: true}, ids: responseIDs(note, note.Kind)}
		if err := c.restoreResponse(row, req); err != nil {
			log.Printf("network: restore response %s at %s: %v", row.Handle, row.RelayID, err)
		}
	}
}

func (c *ConnectionManager) SetResponseHandler(fn func(Note)) {
	b := c.responseBook()
	b.mu.Lock()
	b.handle = fn
	b.mu.Unlock()
}

func (c *ConnectionManager) restoreResponse(row ResponseJournalRow, req *responseRequest) error {
	relay, ok := c.view.RelayByID(row.RelayID)
	if !ok {
		return fmt.Errorf("network: no known address for accepted relay %s", row.RelayID)
	}
	ep, ok := c.rendezvous.bestEndpoint(relay)
	if !ok {
		return fmt.Errorf("network: no usable endpoint for accepted relay %s", row.RelayID)
	}
	return c.attachResponse(ep, req)
}

// prepare starts listening before publication, on the same endpoint set the
// publish path is about to try. accepted subsequently keeps only successes.
func (c *ConnectionManager) prepareResponse(note Note, handle string, endpoints []Endpoint) error {
	c.responseBook()
	kind := note.Kind
	if kind != KindWantList && kind != KindFetchRequest && kind != KindReconciliation {
		return nil // not a request with a coordination response
	}
	if handle == "" {
		return fmt.Errorf("network: request without response handle")
	}
	var lastErr error
	for _, ep := range endpoints {
		req := &responseRequest{handle: handle, kind: kind, note: note, accepted: make(map[string]bool)}
		if ids := responseIDs(note, kind); len(ids) > 0 {
			req.ids = ids
		}
		if err := c.attachResponse(ep, req); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

func responseIDs(note Note, kind int) map[string]struct{} {
	if kind == KindFetchRequest {
		req, ok := ParseFetchRequest(note)
		if !ok {
			return nil
		}
		ids := make(map[string]struct{}, len(req.IDs))
		for _, id := range req.IDs {
			if id != "" {
				ids[id] = struct{}{}
			}
		}
		return ids
	}
	if kind == KindWantList {
		want, ok := ParseWantList(note)
		if !ok || len(want.IDs) == 0 {
			return nil
		}
		ids := make(map[string]struct{}, len(want.IDs))
		for _, id := range want.IDs {
			if id != "" {
				ids[id] = struct{}{}
			}
		}
		return ids
	}
	return nil
}

func (c *ConnectionManager) attachResponse(ep Endpoint, req *responseRequest) error {
	b := c.responses
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return fmt.Errorf("network: response broker closed")
	}
	if existing := b.sessions[ep.Relay.ID]; existing != nil {
		if current := existing.requests[req.handle]; current != nil {
			req.accepted = current.accepted
			req.expiresAt = current.expiresAt
		}
		existing.requests[req.handle] = req
		b.armResponseExpiryLocked(ep.Relay.ID, existing)
		return nil
	}

	filter := responseFilter
	if req.kind == KindReconciliation {
		filter = Filter{Kinds: []int{KindReconciliation}}
	}
	sub, err := c.subscribeEndpoint(responseRole, ep, filter)
	if err != nil {
		return err
	}
	var content *Subscription
	if len(req.ids) > 0 {
		ids := make([]string, 0, len(req.ids))
		for id := range req.ids {
			ids = append(ids, id)
		}
		content, err = c.subscribeEndpoint(responseRole, ep, Filter{IDs: ids})
		if err != nil {
			sub.Cancel()
			return err
		}
	}
	req.expiresAt = time.Now().Add(b.idle)
	session := &responseSession{sub: sub, requests: map[string]*responseRequest{req.handle: req}}
	if content != nil {
		session.contents = append(session.contents, content)
	}
	b.sessions[ep.Relay.ID] = session
	b.armResponseExpiryLocked(ep.Relay.ID, session)
	go b.consume(session)
	if content != nil {
		go b.consumeIDs(session, content, req.ids)
	}
	return nil
}

var responseFilter = Filter{Kinds: []int{KindHave, KindFetchReject, KindFulfillmentMarker, KindSubscriptionAck, KindReconciliation}}

func (b *responseBroker) armResponseExpiryLocked(relayID string, session *responseSession) {
	if session.timer != nil {
		session.timer.Stop()
	}
	deadline := time.Now().Add(b.idle)
	for _, req := range session.requests {
		if req.expiresAt.After(deadline) {
			deadline = req.expiresAt
		}
	}
	delay := max(time.Until(deadline), 0)
	session.timer = time.AfterFunc(delay, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.sessions[relayID] != session {
			return
		}
		latest := time.Time{}
		for _, req := range session.requests {
			if req.expiresAt.After(latest) {
				latest = req.expiresAt
			}
		}
		if latest.After(time.Now()) {
			b.armResponseExpiryLocked(relayID, session)
			return
		}
		delete(b.sessions, relayID)
		session.close()
	})
}

func (b *responseBroker) consume(session *responseSession) {
	for note := range session.sub.Notes {
		handle := responseHandle(note)
		b.mu.Lock()
		req := session.requests[handle]
		if ack, ok := ParseSubscriptionAck(note); ok && ack.Subscriber == b.conn.rendezvous.self {
			req = requestForAck(session, ack)
		}
		if handle == "" && req == nil {
			b.mu.Unlock()
			continue
		}
		if req != nil {
			req.expiresAt = time.Now().Add(b.idle)
			b.armResponseExpiryLocked(sessionRelayID(b.sessions, session), session)
		}
		deliver := b.handle
		b.mu.Unlock()
		if req != nil && deliver != nil {
			deliver(note)
		}
	}
}

func (b *responseBroker) consumeIDs(session *responseSession, sub *Subscription, ids map[string]struct{}) {
	for note := range sub.Notes {
		if _, wanted := ids[note.ID]; !wanted {
			continue
		}
		b.mu.Lock()
		deliver := b.handle
		b.armResponseExpiryLocked(sessionRelayID(b.sessions, session), session)
		b.mu.Unlock()
		if deliver != nil {
			deliver(note)
		}
	}
}

func sessionRelayID(sessions map[string]*responseSession, wanted *responseSession) string {
	for id, session := range sessions {
		if session == wanted {
			return id
		}
	}
	return ""
}

func responseHandle(note Note) string {
	switch note.Kind {
	case KindHave:
		got, ok := ParseHave(note)
		if ok {
			return got.Request
		}
	case KindFetchReject:
		got, ok := ParseFetchReject(note)
		if ok {
			return got.Request
		}
	case KindFulfillmentMarker:
		got, ok := ParseMarker(note)
		if ok {
			return got.Request
		}
	case KindReconciliation:
		got, ok := ParseReconciliationFrame(note)
		if ok {
			return got.Handle
		}
	}
	return ""
}

// requestForAck maps an ack back to its SubjectType/SubjectID rather than a
// handle (the ack intentionally carries no request handle). Different actual
// content kinds cannot borrow each other's coverage evidence.
func requestForAck(session *responseSession, ack SubscriptionAck) *responseRequest {
	for _, req := range session.requests {
		want, ok := ParseWantList(req.note)
		if !ok || len(want.Kinds) != 1 || want.Kinds[0] != KindPostNotice {
			continue
		}
		switch ack.SubjectType {
		case ClaimSubjectAuthor:
			if len(want.Authors) == 1 && want.Authors[0] == ack.SubjectID {
				return req
			}
		case ClaimSubjectTag:
			if len(want.Tags) == 1 && want.Tags[0] == ack.SubjectID {
				return req
			}
		case ClaimSubjectThread:
			if len(want.RefEvents) == 1 && want.RefEvents[0] == ack.SubjectID {
				return req
			}
		}
	}
	return nil
}

// markResponseAccepted confirms exactly the relays that physically accepted
// the publication, not merely every endpoint the planner suggested.
func (c *ConnectionManager) markResponseAccepted(note Note, relayID string) {
	if note.Kind != KindWantList && note.Kind != KindFetchRequest && note.Kind != KindReconciliation {
		return
	}
	b := c.responseBook()
	handle := responseHandleForPublish(note)
	b.mu.Lock()
	journal := b.journal
	for relay, session := range b.sessions {
		req := session.requests[handle]
		if req == nil {
			continue
		}
		if relay == relayID {
			req.accepted[relay] = true
			req.expiresAt = time.Now().Add(b.idle)
			b.armResponseExpiryLocked(relay, session)
			continue
		}
		if !req.accepted[relay] {
			delete(session.requests, handle)
		}
	}
	b.armIdleCloseLocked()
	b.mu.Unlock()
	if journal != nil {
		if err := journal.RecordResponse(context.Background(), ResponseJournalRow{
			Handle: handle, RelayID: relayID, Kind: note.Kind, Content: note.Content, AcceptedAt: time.Now().Unix(),
		}); err != nil {
			log.Printf("network: record accepted response %s at %s: %v", handle, relayID, err)
		}
	}
}

func responseHandleForPublish(note Note) string {
	switch note.Kind {
	case KindWantList:
		want, ok := ParseWantList(note)
		if ok {
			return want.Handle
		}
	case KindFetchRequest:
		req, ok := ParseFetchRequest(note)
		if ok && req.Handle != "" {
			return req.Handle
		}
	case KindReconciliation:
		frame, ok := ParseReconciliationFrame(note)
		if ok {
			return frame.Handle
		}
	}
	return note.ID
}

func (b *responseBroker) armIdleCloseLocked() {
	for relay, session := range b.sessions {
		if len(session.requests) == 0 {
			delete(b.sessions, relay)
			session.close()
		}
	}
}

// finishResponse releases one completed handle while leaving every other
// request/listener on the same physical relay alive.
func (c *ConnectionManager) CompleteResponse(handle string) {
	b := c.responseBook()
	b.mu.Lock()
	for _, session := range b.sessions {
		delete(session.requests, handle)
	}
	journal := b.journal
	b.armIdleCloseLocked()
	b.mu.Unlock()
	if journal != nil {
		if err := journal.ClearResponse(context.Background(), handle); err != nil {
			log.Printf("network: clear completed response %s: %v", handle, err)
		}
	}
}

// PrepareWantResponse is the Backfill emission path's listener half
// (subscription-liveness ticket 08): one of this node's own want editions
// left through the delivery queue, so the broker must be listening for
// its handle on every relay the queue is still trying — including the
// Home anchors, which coordinate the response even when they did not
// accept this edition. Marking acceptance stays publishTo's job.
func (c *ConnectionManager) PrepareWantResponse(handle string) {
	c.responseBook()
	_ = c.prepareWantHandle(handle, KindWantList)
}

// prepareWantHandle attaches the coordination response listener for one
// outgoing want handle to the current plan's endpoints plus Home, without
// re-signing or re-publishing anything. Reattaching for a known handle
// keeps its accepted set.
func (c *ConnectionManager) prepareWantHandle(handle string, kind int) error {
	if handle == "" {
		return fmt.Errorf("network: request without response handle")
	}
	c.responseBook()
	plan := c.readPlan(Filter{Kinds: []int{kind}})
	endpoints := append([]Endpoint{}, plan...)
	seen := make(map[string]struct{}, len(endpoints)+2)
	for _, ep := range endpoints {
		seen[ep.Relay.ID] = struct{}{}
	}
	for _, relay := range c.homeRelays() {
		if ep, ok := c.endpointOn(relay, []Transport{TransportWSS}); ok {
			if _, dup := seen[ep.Relay.ID]; dup {
				continue
			}
			endpoints = append(endpoints, ep)
			seen[ep.Relay.ID] = struct{}{}
		}
	}
	req := &responseRequest{handle: handle, kind: kind, accepted: make(map[string]bool)}
	var lastErr error
	for _, ep := range endpoints {
		if err := c.attachResponse(ep, req); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

func (b *responseBroker) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for id, session := range b.sessions {
		delete(b.sessions, id)
		session.close()
	}
}
