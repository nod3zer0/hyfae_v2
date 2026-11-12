package network

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func signalFixture(t *testing.T) (testSigner, social.Contact, string) {
	t.Helper()
	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	return testSigner{priv}, social.Contact{Node: social.NewNode(pub, "")}, pub
}

// TestMediaSignalWireShape pins what a relay — and a thesis reader —
// may see of a signaling event: the {p, x, h, expiration} tags, the
// verified signature over structured fields, and nothing else. SDP
// living only in Content is what makes the p-tag scoping a privacy
// statement rather than a decoration.
func TestMediaSignalWireShape(t *testing.T) {
	signer, author, pub := signalFixture(t)
	at := time.Now()
	cid := strings.Repeat("cd", 32)

	note, err := (MediaSignal{
		Op: "who-has", Handle: "h7", SHA256: strings.Repeat("ab", 32), CID: cid, Size: 512,
		Recipients: []string{"peer1", "peer2"},
	}).SignedNote(signer, author, at)
	if err != nil {
		t.Fatalf("SignedNote: %v", err)
	}
	var evt nostr.Event
	if err := json.Unmarshal(note.Raw, &evt); err != nil {
		t.Fatalf("unmarshal raw: %v", err)
	}
	if ok, err := evt.CheckSignature(); err != nil || !ok {
		t.Fatalf("raw does not verify: ok=%v err=%v", ok, err)
	}
	if !evt.CheckID() || evt.ID != note.ID {
		t.Fatalf("id drift: raw %v note %s", evt.CheckID(), note.ID)
	}
	if evt.Kind != KindMediaSignal {
		t.Fatalf("kind %d", evt.Kind)
	}
	var ps, xs, hs, exps int
	for _, tag := range evt.Tags {
		switch tag[0] {
		case "p":
			ps++
		case "x":
			xs++
			if tag[1] != strings.Repeat("ab", 32) {
				t.Fatalf("x tag: %v", tag)
			}
		case "h":
			hs++
			if tag[1] != "h7" {
				t.Fatalf("h tag: %v", tag)
			}
		case "expiration":
			exps++
			ts, err := strconv.ParseInt(tag[1], 10, 64)
			if err != nil {
				t.Fatalf("expiration tag %q: %v", tag[1], err)
			}
			want := at.Add(SignalExpirationTTL).Unix()
			if ts < want-1 || ts > want+1 {
				t.Fatalf("expiration %d, want ~%d", ts, want)
			}
		default:
			t.Fatalf("unexpected public tag %q — the relay-visible surface is p/x/h/expiration only", tag[0])
		}
	}
	if ps != 2 || xs != 1 || hs != 1 || exps != 1 {
		t.Fatalf("tag census p=%d x=%d h=%d exp=%d", ps, xs, hs, exps)
	}
	// Content's from is the author (stamped pre-sign), never empty.
	var payload MediaSignal
	if err := json.Unmarshal([]byte(note.Content), &payload); err != nil {
		t.Fatalf("content: %v", err)
	}
	if payload.From != pub {
		t.Fatalf("payload From %q, want author %q", payload.From, pub)
	}
	if note.Mentions == nil || !slices.Contains(note.Mentions, "peer1") {
		t.Fatalf("Mentions not carried on the Note: %v", note.Mentions)
	}
}

// TestMediaSignalRecipientRules: who-has may address a candidate set;
// every other op names exactly one peer. The broadcast hole this closes
// is the whole point of p-tagging the family ("there is no broadcast
// op", NIP).
func TestMediaSignalRecipientRules(t *testing.T) {
	signer, author, _ := signalFixture(t)
	sha := strings.Repeat("ef", 32)
	at := time.Now()

	broadcast := MediaSignal{Op: "offer", Handle: "h", SHA256: sha, SDP: "v=0…", Recipients: []string{"a", "b"}}
	if _, err := broadcast.SignedNote(signer, author, at); err == nil {
		t.Fatal("two-recipient offer must be refused")
	}
	none := MediaSignal{Op: "who-has", Handle: "h", SHA256: sha}
	if _, err := none.SignedNote(signer, author, at); err == nil {
		t.Fatal("recipient-less who-has must be refused (it would be a broadcast)")
	}
	multi := MediaSignal{Op: "who-has", Handle: "h", SHA256: sha, Recipients: []string{"a", "b", "c"}}
	if _, err := multi.SignedNote(signer, author, at); err != nil {
		t.Fatalf("three-recipient who-has: %v", err)
	}
	junk := MediaSignal{Op: "doxx", Handle: "h", SHA256: sha, Recipients: []string{"a"}}
	if _, err := junk.SignedNote(signer, author, at); err == nil {
		t.Fatal("unknown op must be refused at build time")
	}
	shortSha := MediaSignal{Op: "have", Handle: "h", SHA256: "deadbeef", Recipients: []string{"a"}}
	if _, err := shortSha.SignedNote(signer, author, at); err == nil {
		t.Fatal("non-sha256 x must be refused")
	}
}

// TestParseMediaSignalFromFromAuthor: a payload claiming a different
// sender is display noise; identity is the event author, always.
func TestParseMediaSignalFromFromAuthor(t *testing.T) {
	_, author, pub := signalFixture(t)
	sha := strings.Repeat("0a", 32)
	body, _ := json.Marshal(MediaSignal{
		Op: "have", From: "0000000000000000000000000000000000000000000000000000000000000000",
		Handle: "h", SHA256: sha, Size: 7,
	})
	note := Note{
		Kind: KindMediaSignal, Content: string(body), Author: author,
		Mentions: []string{pub}, Timestamp: time.Now(),
	}
	got, ok := ParseMediaSignal(note)
	if !ok {
		t.Fatal("valid have rejected")
	}
	if got.From != pub {
		t.Fatalf("From %q, want author %q — the payload lie was believed", got.From, pub)
	}
	if !slices.Equal(got.Recipients, []string{pub}) {
		t.Fatalf("recipients: %v", got.Recipients)
	}

	// Off-vocabulary ops and missing fields do not parse, whatever
	// their signature would have been.
	bad, _ := json.Marshal(MediaSignal{Op: "ping", Handle: "h", SHA256: sha})
	if _, ok := ParseMediaSignal(Note{Kind: KindMediaSignal, Content: string(bad), Author: author}); ok {
		t.Fatal("unknown op parsed")
	}
	if _, ok := ParseMediaSignal(Note{Kind: KindWantList, Content: string(body), Author: author}); ok {
		t.Fatal("wrong kind parsed as a media signal")
	}
}

func TestTransportWebRCTCToken(t *testing.T) {
	if got := TransportWebRTC.String(); got != "webrtc" {
		t.Fatalf("String() = %q", got)
	}
	// The ADR rule: the token exists for the 21004/21005 vocabulary,
	// but the event-path Fulfiller must never advertise it servable —
	// a 21004 naming webrtc degrades instead of hanging on a transport
	// the blob plane alone speaks.
	for _, tr := range allTransports {
		if tr == TransportWebRTC {
			t.Fatal("TransportWebRTC in allTransports — FetchReject would offer event delivery over it")
		}
	}
}

// encryptingSigner is a test signer with ticket 14's 1-1 seam: real
// NIP-44 via go-nostr (the same primitive identity.LocalSigner wraps),
// built here because the network package imports no identity.
type encryptingSigner struct {
	priv string
}

func (s encryptingSigner) Sign(evt *nostr.Event) error { return evt.Sign(s.priv) }

func (s encryptingSigner) Encrypt(otherPub, plaintext string) (string, error) {
	key, err := nip44.GenerateConversationKey(otherPub, s.priv)
	if err != nil {
		return "", err
	}
	return nip44.Encrypt(plaintext, key)
}

func (s encryptingSigner) Decrypt(otherPub, ciphertext string) (string, error) {
	key, err := nip44.GenerateConversationKey(otherPub, s.priv)
	if err != nil {
		return "", err
	}
	return nip44.Decrypt(ciphertext, key)
}

// TestMediaSignalOneToOneOpsEncrypt pins media-webrtc ticket 14: with a
// signer that carries the encryption capability, every 1-1 op's content
// is NIP-44 ciphertext for the named recipient and carries the enc tag;
// who-has stays plaintext (fan-out, already-public sha256); a signer
// without the capability emits plaintext with no enc tag; and the
// round-trip decrypt → parse reconstructs the signal.
func TestMediaSignalOneToOneOpsEncrypt(t *testing.T) {
	senderPriv := nostr.GeneratePrivateKey()
	senderPub, err := nostr.GetPublicKey(senderPriv)
	if err != nil {
		t.Fatalf("sender pubkey: %v", err)
	}
	receiverPriv := nostr.GeneratePrivateKey()
	receiverPub, err := nostr.GetPublicKey(receiverPriv)
	if err != nil {
		t.Fatalf("receiver pubkey: %v", err)
	}
	sender := social.Contact{Node: social.NewNode(senderPub, "")}

	offer := MediaSignal{Op: "offer", Handle: "h1", SHA256: strings.Repeat("a", 64),
		SDP: "v=0 sensitive-offer-body", Recipients: []string{receiverPub}}
	note, err := offer.SignedNote(encryptingSigner{senderPriv}, sender, time.Now())
	if err != nil {
		t.Fatalf("SignedNote: %v", err)
	}
	if strings.HasPrefix(note.Content, "{") {
		t.Fatal("offer content is plaintext JSON — the 1-1 op was not encrypted")
	}
	hasEnc := false
	for _, tag := range note.ExtraTags {
		if len(tag) == 2 && tag[0] == "enc" && tag[1] == "nip44" {
			hasEnc = true
		}
	}
	if !hasEnc {
		t.Fatal("encrypted signal carries no enc tag — receivers cannot tell ciphertext from plaintext")
	}

	// Round trip: the receiver decrypts with the sender's author pubkey
	// and parses.
	plain, ok := DecryptMediaSignal(encryptingSigner{receiverPriv}, note)
	if !ok {
		t.Fatal("receiver could not decrypt the offer")
	}
	ms, valid := ParseMediaSignal(plain)
	if !valid || ms.Op != "offer" || ms.SDP != "v=0 sensitive-offer-body" || ms.Handle != "h1" {
		t.Fatalf("decrypted offer drifted: %+v valid=%v", ms, valid)
	}

	// A third party cannot decrypt: the ignore-never-error posture.
	if _, ok := DecryptMediaSignal(encryptingSigner{nostr.GeneratePrivateKey()}, note); ok {
		t.Fatal("an unrelated key decrypted the 1-1 content")
	}

	// who-has stays plaintext even with the capability present.
	who := MediaSignal{Op: "who-has", Handle: "h2", SHA256: strings.Repeat("b", 64),
		Recipients: []string{receiverPub}}
	whoNote, err := who.SignedNote(encryptingSigner{senderPriv}, sender, time.Now())
	if err != nil {
		t.Fatalf("SignedNote who-has: %v", err)
	}
	if !strings.HasPrefix(whoNote.Content, "{") {
		t.Fatal("who-has content encrypted — the fan-out op must stay plaintext")
	}
	if _, ok := DecryptMediaSignal(encryptingSigner{receiverPriv}, whoNote); !ok {
		t.Fatal("plaintext note failed the decrypt pass-through")
	}

	// A signer without the capability (the test signer, a bare key)
	// emits plaintext 1-1 ops with no enc tag — the mixed population.
	bare, err := offer.SignedNote(testSigner{senderPriv}, sender, time.Now())
	if err != nil {
		t.Fatalf("SignedNote bare: %v", err)
	}
	if !strings.HasPrefix(bare.Content, "{") {
		t.Fatal("bare signer produced ciphertext it cannot decrypt")
	}
	if _, ok := ParseMediaSignal(bare); !ok {
		t.Fatal("plaintext 1-1 op no longer parses")
	}
}
