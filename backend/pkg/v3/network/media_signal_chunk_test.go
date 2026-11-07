package network

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestMediaSignal_ChunkManifestIsBoundedAndHaveOnly(t *testing.T) {
	pieces := make([]chunking.Piece, chunking.MaxPieces)
	leaf := cid.NewCidV1(cid.Raw, multihash.Multihash{0x12, 0x20}).String()
	for i := range pieces {
		pieces[i] = chunking.Piece{CID: leaf, Index: i, Offset: int64(i + 1), Size: 1024}
	}
	signer, author, _ := signalFixture(t)
	msg := MediaSignal{Op: "have", Handle: "h", SHA256: strings.Repeat("ab", 32), Chunks: pieces, Recipients: []string{"peer"}}
	note, err := msg.SignedNote(signer, author, time.Now())
	if err != nil {
		t.Fatalf("canonical-size manifest: %v", err)
	}
	parsed, ok := ParseMediaSignal(note)
	if !ok || len(parsed.Chunks) != len(pieces) {
		t.Fatalf("bounded manifest did not round-trip: %v", ok)
	}

	msg.Op = "who-has"
	msg.Chunks = pieces[:1]
	if _, err := msg.SignedNote(signer, author, time.Now()); err == nil {
		t.Fatal("who-has must not advertise an unverified possession plan")
	}
	msg.Op = "have"
	msg.Chunks = append(pieces, pieces[0])
	if _, err := msg.SignedNote(signer, author, time.Now()); err == nil {
		t.Fatal("piece count above the negotiation bound was signed")
	}
	msg.Chunks = []chunking.Piece{{CID: strings.Repeat("x", chunking.MaxManifestBytes), Size: 1}}
	if _, err := msg.SignedNote(signer, author, time.Now()); err == nil {
		t.Fatal("an oversized manifest escaped the encoded-size gate")
	}
	body, _ := json.Marshal(msg)
	if parsed, ok := ParseMediaSignal(Note{Kind: KindMediaSignal, Content: string(body), Author: social.Contact{}}); ok {
		t.Fatalf("oversized manifest parsed: %+v", parsed)
	}
}
