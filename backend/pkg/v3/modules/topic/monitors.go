package topic

import (
	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// NIP-66 monitor ingestion (network-pooling ticket 02): third parties
// publish relay knowledge as kind-30166 discovery events — including `t`
// topic tags, an externally-maintained tag→relay map. Those pairs feed the
// signal index under the monitor's own pubkey, which is the whole design:
// a monitor's report is treated EXACTLY like a peer's kind-30002 signal —
// same replaceable-edition guard, same per-tag adoption cap
// (maxAdoptedRelays), same WoT weighting where an unknown monitor weighs
// zero and changes nothing. The relay-fact half of the report (kinds,
// requirements) lands in the view's monitor store for consensus (see
// network.RecordMonitorFact); this file owns only the topical half.

// ingestMonitorSignal handles one kind-30166 event: record the fact for
// consensus, then fold each topic tag into the signal index as the
// monitor's endorsement of the relay for that tag. One event can carry
// several topics; each becomes its own signal edition, replaced wholesale
// by the monitor's next report for that topic (the same parameterized
// semantics a 30002 edition carries).
func (t *Topic) ingestMonitorSignal(ctx module.Context, evt *nostr.Event) error {
	note := network.NoteFromEvent(*evt)
	fact, ok := network.ParseMonitorFact(note)
	if !ok {
		ctx.Log.Debug("malformed relay-discovery event: no relay coordinate", "pubkey", evt.PubKey)
		return nil
	}

	// The fact half: consensus material for RelayAcceptsKind / walled-relay
	// planning. Verbatim per (relay, monitor); agreement is decided at read
	// time, never here.
	if st := t.snapshot(); st.view != nil {
		st.view.RecordMonitorFact(fact)
	}

	// The topical half: each t-tag endorses the relay for that topic,
	// under the monitor's key, guarded by created_at exactly as ingestSignal
	// guards a 30002 edition.
	updatedAt := int64(fact.CreatedAt.Unix())
	for _, raw := range fact.Topics {
		topic := normalizeTag(raw)
		if topic == "" {
			continue
		}
		t.mu.Lock()
		if set, exists := t.sig[fact.Monitor][topic]; exists && updatedAt < set.updatedAt {
			t.mu.Unlock()
			continue // stale report, not this monitor's latest word
		}
		t.sig = ensureSignalMap(t.sig, fact.Monitor)
		t.sig[fact.Monitor][topic] = signalSet{relays: []string{fact.RelayURL}, updatedAt: updatedAt}
		t.mu.Unlock()

		if st := t.snapshot(); st.view != nil {
			t.adoptFor(st, topic)
		}
	}
	return nil
}
