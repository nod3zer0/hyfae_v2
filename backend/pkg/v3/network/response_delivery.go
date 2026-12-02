package network

// deliverResponse is the response broker's only consumer seam. Coordination
// messages stay on the existing requester path; fetched content follows the
// existing sink, preserving Raw signature/module/storage admission. Completion
// is a local-storage fact, never inferred from relay acceptance.
func (b *Backfill) deliverResponse(note Note) {
	switch note.Kind {
	case KindHave:
		b.RecordHave(note)
	case KindFetchReject:
		b.RecordReject(note)
	case KindFulfillmentMarker:
		b.RecordMarker(note)
	case KindReconciliation:
		b.RecordReconciliationFrame(note)
	case KindSubscriptionAck:
		if ack, ok := ParseSubscriptionAck(note); ok {
			b.RecordSubscriptionAck(note, ack)
		}
	default:
		if b.held(note.ID) {
			return
		}
		b.sink.Put(WithThreadRefs(note))
		b.recordRelayServing(note)
		if b.held(note.ID) {
			b.finishResponseForID(note.ID)
		}
	}
}

func (b *Backfill) finishResponseForID(id string) {
	b.mu.Lock()
	handles := make([]string, 0, 1)
	for handle, state := range b.fetches {
		for _, wanted := range state.ids {
			if wanted == id {
				handles = append(handles, handle)
				break
			}
		}
	}
	for _, handle := range handles {
		delete(b.fetches, handle)
	}
	b.mu.Unlock()
	if b.conn != nil {
		for _, handle := range handles {
			b.conn.CompleteResponse(handle)
		}
	}
}
