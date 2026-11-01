package relayleg

// peerserve.go is the serve side of the peer plane: the one closure that turns a
// peer's ask into either bytes or a refusal whose KIND survives the trip.
//
// It lives here rather than in the composition root for a reason with a cost
// attached: without it, a host wiring Deps.Peers hands rtc a hook that returns
// network errors, the frame encoder reads no *rtc.Refusal, and every refusal ships
// with an empty code. The fetcher's own rule then degrades in two places at once —
// errors.As(&notHeld) never fires, so a "she does not have it, try him" loses the
// suggestion, and a spent welcome window looks exactly like a peer who never heard
// of the event, so the fetcher retries the un-retryable ask. Both are invisible on
// the wire: the reason string still reads perfectly. A mapping that easy to omit
// belongs in one function somebody can test, not in prose asking every host to
// remember it.

import (
	"context"
	"errors"
	"io"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// PeerServe is this node's answer to "may I have this event", as the peer plane
// needs it shaped: the same decision the relay plane's Fulfiller makes, over the
// same values, with the two refusals it can reach translated into the two codes the
// asker branches on.
//
// The four arguments are the four fields of network.DirectServer, whose own doc
// states what each nil means; the two that a host is most likely to pass nil by
// accident are worth restating here because they point in opposite directions:
//
//   - policy nil is the pre-gate posture (network.legacyServing): serve, cap
//     nothing. It is what this plane would have done before ticket 05 existed, so
//     passing nil keeps shipped behaviour rather than acquiring a silent refusal.
//   - meter nil means there is no window to spend, which only means something
//     beside a policy that grants capped content — and there it is ReasonNoMeter,
//     a decline, not a bypass.
//
// A host that runs a Fulfiller must hand this the SAME policy and meter it handed
// the Fulfiller (see PeerDeps.Serve). Two meters are not two windows: they are one
// limit that a stranger can spend twice for the identical bytes.
func PeerServe(src network.ContentSource, policy network.ServePolicy, meter network.ContentMeter, peers *network.PeerManager) rtc.PeerAsk {
	srv := &network.DirectServer{Source: src, Policy: policy, Meter: meter, Peers: peers}
	return func(_ context.Context, requester, id string) (io.ReadCloser, int64, error) {
		rc, size, err := srv.ServeFetch(network.PeerID(requester), id)
		if err == nil {
			return rc, size, nil
		}
		return nil, 0, refusalOf(err)
	}
}

// refusalOf is the mapping PeerServe exists to perform: one network refusal in, one
// rtc refusal out, with no case that invents a kind the serving side never stated.
//
// The not-held case must produce *network.NotHeldError's rtc twin with the SUGGESTION
// attached, because the suggestion is the only reason to distinguish this code from a
// plain miss. Note what the suggestion is not: declineFetch picks the first connected
// peer that is not the asker, in map order, consulting no holdings index, so it says
// "I can reach this one" and not "this one has it" (ADR 0017's wording is might, and
// that wording is load-bearing — ticket 03 measures usefulness from delivery
// outcomes, not from a peer's guess).
//
// The two reason strings are chosen against the same rule the frame layer states for
// Refusal.Error: nothing crosses twice.
//
//   - not_held states no pubkey. network.NotHeldError.Error() ends with "suggests
//     <hex>", which would put the same key on the wire as the field that exists to
//     carry it AND as prose a screen would have to parse to recover — and the only
//     consumer reads the field and drops the prose (fetchError rebuilds a
//     NotHeldError from Suggest alone), so the duplicate is not even read.
//   - declined states the verdict, because the code cannot. `declined` covers both a
//     trust verdict that will never change and a window that will refill, and those
//     call for opposite moves by the asker; the frame has no verdict field, so the
//     word travels as this string's first word. That is a deliberate departure from
//     DirectServer's verbatim rule (directserve.go keeps Reason exactly as the policy
//     wrote it for ticket 08) and it has a cost: the asker gets the verdict as prose
//     it cannot switch on, filed under our own VerdictUnknown. If anything ever has to
//     branch on the peer's verdict, the fix is a field on the frame, not more prose.
//
// Anything else arrives with no code on purpose. ServeFetch's vocabulary is these
// two refusals plus nothing, so a third shape is a bug or a future change; either way
// the peer still gets an honest sentence and no kind this build did not earn.
func refusalOf(err error) error {
	var notHeld *network.NotHeldError
	if errors.As(err, &notHeld) {
		return &rtc.Refusal{
			Code: rtc.RefusalNotHeld,
			// Not notHeld.Error(), which appends the suggested pubkey — see the rule above.
			Reason: "this node does not hold this event",
			// The suggestion is a pubkey hex on this side and a string on that one;
			// rtc's frame layer shape-checks it again on the way IN, which is where a
			// stranger's bytes need checking. Outbound it is ours, so it is copied
			// as-is rather than filtered by a guess about its length.
			Suggest: string(notHeld.Suggest),
		}
	}
	var declined *network.ServeDeclined
	if errors.As(err, &declined) {
		// The code says only that this was a will-not, and the two things it can be —
		// a trust verdict that will not change, and a window that will refill — call
		// for opposite moves by the asker. So the verdict travels inside the reason,
		// beside the policy's own cause, because this string is the peer's only copy
		// of the difference.
		return &rtc.Refusal{
			Code:   rtc.RefusalDeclined,
			Reason: declined.Verdict.String() + ": " + declined.Reason,
		}
	}
	return &rtc.Refusal{Reason: err.Error()}
}
