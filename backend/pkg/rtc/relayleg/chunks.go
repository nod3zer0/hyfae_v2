package relayleg

import (
	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// budgetChunkRequests bounds requests within one peer's shared content
// allowance. It is a separate count so a request flood also has an item cost;
// the same welcome meter still accounts for every byte actually granted.
const budgetChunkRequests = 64

// ChunkGate applies the ordinary coordinated-content policy before a local
// block is read. Distrusted requesters get neither blocks nor a second
// allowance. Unknown requesters consume welcome bytes they cannot use again
// for relay content; trusted and first-class-peers retain their normal policy.
// Returning nil with a nil policy leaves the pre-policy transport behavior
// available to host harnesses. An active gate never reads content on denial.
func ChunkGate(policy network.ServePolicy, meter network.ContentMeter) rtc.ServeChunks {
	if policy == nil {
		return nil
	}
	limiter := network.NewEmissionLimiter(nil)
	return func(request network.ServeRequest) bool {
		requester, bytes := request.Requester, request.RequestedBytes
		if len(requester) != 64 || bytes <= 0 {
			return false
		}
		decision := policy.Decide(request)
		if request.DecisionTrace != nil {
			*request.DecisionTrace = decision
		}
		if decision.Verdict == network.VerdictDistrusted {
			return false
		}
		if !limiter.Allow(requester, network.KindMediaSignal, decision.Verdict, budgetChunkRequests) {
			return false
		}
		if decision.Content.Uncapped() {
			return true
		}
		if meter == nil || decision.Content.IsZero() {
			return false
		}
		request.DecisionRuleID = decision.RuleID
		granted := meter.Reserve(request, 1, bytes)
		if granted.Items < 1 || granted.Bytes < bytes {
			meter.Release(request, granted.Items, granted.Bytes)
			return false
		}
		return true
	}
}

// ServeChunks installs the chunk side of the shared policy on an already
// standing leg. A nil gate deliberately denies every native block request;
// ordinary whole-file compatibility opening remains available in rtc.Manager.
func (l *Leg) ServeChunks(policy network.ServePolicy, meter network.ContentMeter) {
	gate := ChunkGate(policy, meter)
	if gate == nil {
		gate = func(network.ServeRequest) bool { return true }
	}
	l.mgr.SetServeChunks(gate)
}

// SetServeRecorder installs the blob-plane contribution recorder on the
// standing Manager (media-webrtc ticket 09). Composition-time, one
// writer, same posture as ServeChunks above.
func (l *Leg) SetServeRecorder(record func(requester, sha256 string, bytes int64)) {
	l.mgr.SetServeRecorder(record)
}

// SetChunkRecorders installs the chunk dialect's split recording (the
// participation ledger's invariant: bytes are what actually moved):
// once-per-session contribution, per-chunk participation with the
// actual moved size.
func (l *Leg) SetChunkRecorders(
	contribution func(requester, sha256 string),
	participation func(requester string, bytes int64),
) {
	l.mgr.SetContributionRecorder(contribution)
	l.mgr.SetChunkParticipationRecorder(participation)
}

// ActiveBlobServes is the manager's total in-flight blob load — live
// sessions plus accepted claims — the fair queue's plane cap input
// (relays-as-trackers ticket 06).
func (l *Leg) ActiveBlobServes() int {
	return l.mgr.ActiveBlobServes()
}

// ActiveBlobResources exposes per-hash in-flight claims and sessions.
func (l *Leg) ActiveBlobResources() map[string]int {
	return l.mgr.ActiveBlobResources()
}

// SetServeObservationRecorder installs the local per-resource activity sink.
func (l *Leg) SetServeObservationRecorder(record func(network.ServeObservation)) {
	l.mgr.SetServeObservationRecorder(record)
}
