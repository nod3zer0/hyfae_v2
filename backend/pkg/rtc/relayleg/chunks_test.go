package relayleg_test

import (
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/rtc/relayleg"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

type chunkPolicy struct{ verdict network.Verdict }

func (p chunkPolicy) Decide(network.ServeRequest) network.Decision {
	decision := network.Decision{Verdict: p.verdict}
	switch p.verdict {
	case network.VerdictTrusted:
		decision.Content = network.NoLimit
	case network.VerdictUnknown:
		decision.Content = network.Allowance{Items: network.BudgetWelcomeItems, Bytes: network.BudgetWelcomeBytes}
	}
	return decision
}

type unlimitedMeter struct{}

func (unlimitedMeter) Reserve(_ network.ServeRequest, items int, bytes int64) network.Allowance {
	return network.Allowance{Items: items, Bytes: bytes}
}
func (unlimitedMeter) Release(network.ServeRequest, int, int64) {}

func TestChunkGate_SharesWelcomeAllowanceWithContent(t *testing.T) {
	requester := strings.Repeat("11", 32)
	meter := network.NewWelcomeAllowance(nil)
	gate := relayleg.ChunkGate(chunkPolicy{network.VerdictUnknown}, meter)

	// Relay content has spent most of this requester's window; the next large
	// piece cannot receive a fresh WebRTC allowance.
	meter.Reserve(network.BareServeRequest(requester), 1, network.BudgetWelcomeBytes-1000)
	if gate(network.MediaServeRequest(requester, "aa", "", 1001)) {
		t.Fatal("oversized piece passed a nearly-exhausted shared allowance")
	}
	if !gate(network.MediaServeRequest(requester, "aa", "", 999)) {
		t.Fatal("piece within the remaining allowance was refused")
	}
	if gate(network.MediaServeRequest(requester, "aa", "", 2)) || !gate(network.MediaServeRequest(requester, "aa", "", 1)) || gate(network.MediaServeRequest(requester, "aa", "", 1)) {
		t.Fatal("the final byte must fit exactly, then exhaust the shared allowance")
	}

	other := strings.Repeat("22", 32)
	if !gate(network.MediaServeRequest(other, "aa", "", 99)) {
		t.Fatal("requester budgets must be independent")
	}
	if gate(network.MediaServeRequest("short", "aa", "", 1)) || gate(network.MediaServeRequest(requester, "aa", "", 0)) {
		t.Fatal("invalid requester or size earned a grant")
	}
	if relayleg.ChunkGate(chunkPolicy{network.VerdictUnknown}, nil)(network.MediaServeRequest(requester, "aa", "", 1)) {
		t.Fatal("an active gate without its meter must fail closed")
	}
	if relayleg.ChunkGate(nil, meter) != nil {
		t.Fatal("nil policy should select the host's compatibility posture")
	}
}

func TestChunkGate_RequestFloodHasCountBound(t *testing.T) {
	peer := strings.Repeat("cc", 32)
	gate := relayleg.ChunkGate(chunkPolicy{network.VerdictUnknown}, unlimitedMeter{})
	for i := 0; i < 64; i++ {
		if !gate(network.MediaServeRequest(peer, "aa", "", 1)) {
			t.Fatalf("request %d exhausted its small-byte budget early", i)
		}
	}
	if gate(network.MediaServeRequest(peer, "aa", "", 1)) {
		t.Fatal("an unknown peer repeated tiny requests past the named emission cap")
	}
}

func TestChunkGate_TrustAndDistrust(t *testing.T) {
	peer := strings.Repeat("ab", 32)
	if !relayleg.ChunkGate(chunkPolicy{network.VerdictTrusted}, nil)(network.MediaServeRequest(peer, "aa", "", 256<<10)) {
		t.Fatal("trusted requester should not consume the unknown allowance")
	}
	meter := network.NewWelcomeAllowance(nil)
	for i := 0; i < 3; i++ {
		if relayleg.ChunkGate(chunkPolicy{network.VerdictDistrusted}, meter)(network.MediaServeRequest(peer, "aa", "", 1)) {
			t.Fatal("distrusted requester got a block")
		}
	}
	// Repeating a refused request grants no usable first block when the request
	// later arrives through an unknown policy with the same ledger.
	if !relayleg.ChunkGate(chunkPolicy{network.VerdictUnknown}, meter)(network.MediaServeRequest(peer, "aa", "", 1)) {
		t.Fatal("distrusted requests polluted the unknown byte ledger")
	}
}
