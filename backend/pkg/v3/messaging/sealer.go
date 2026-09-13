// Package messaging provides the Sealer: the one code path for "send an
// encrypted event to a pubkey," so feature modules build on it instead of
// each re-implementing gift-wrap-and-publish inline.
package messaging

import (
	"context"
	"errors"
	"fmt"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
	"github.com/nbd-wtf/go-nostr/nip59"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// ErrNoPublisher is returned by Seal when the Sealer was built with a nil
// Publisher — a Sealer built that way is documented as Open-only.
var ErrNoPublisher = errors.New("messaging: sealer has no publisher configured")

// Publisher hands a finished event off to the network. It's the seam
// between "sealed and ready" and "actually on the wire" — a real
// relay-backed implementation is a later ticket's job; this package only
// depends on the interface.
type Publisher interface {
	Publish(ctx context.Context, evt nostr.Event) error
}

// PublisherFunc adapts a plain function to a Publisher, the way
// http.HandlerFunc adapts a function to http.Handler.
type PublisherFunc func(ctx context.Context, evt nostr.Event) error

func (f PublisherFunc) Publish(ctx context.Context, evt nostr.Event) error { return f(ctx, evt) }

// Sealer gift-wraps and publishes a message to a recipient (NIP-59 over a
// NIP-44 conversation key), and reverses the process to read one back.
type Sealer interface {
	Seal(ctx context.Context, recipientPub string, rumor nostr.Event) error
	Open(gw nostr.Event) (nostr.Event, error)
}

type sealer struct {
	signer    identity.Signer
	publisher Publisher
}

// NewSealer builds a Sealer using signer's keys for encryption and
// signing, publishing sealed events through publisher. publisher may be
// nil for a Sealer that will only ever call Open, never Seal.
func NewSealer(signer identity.Signer, publisher Publisher) Sealer {
	return &sealer{signer: signer, publisher: publisher}
}

func (s *sealer) Seal(ctx context.Context, recipientPub string, rumor nostr.Event) error {
	if s.publisher == nil {
		return ErrNoPublisher
	}

	conversationKey, err := s.signer.ConversationKey(recipientPub)
	if err != nil {
		return fmt.Errorf("messaging: conversation key: %w", err)
	}

	encrypt := func(plaintext string) (string, error) {
		return nip44.Encrypt(plaintext, conversationKey)
	}
	gw, err := nip59.GiftWrap(rumor, recipientPub, encrypt, s.signer.Sign, nil)
	if err != nil {
		return fmt.Errorf("messaging: gift wrap: %w", err)
	}

	if err := s.publisher.Publish(ctx, gw); err != nil {
		return fmt.Errorf("messaging: publish: %w", err)
	}
	return nil
}

// Open decrypts and returns the rumor inside a gift-wrapped event.
//
// A decrypt failure here does not by itself mean the event is corrupt or
// tampered with — authenticated encryption makes "wrong key" and
// "tampered ciphertext" indistinguishable by design, so Open cannot and
// does not try to tell them apart. A caller that expects to see gift
// wraps addressed to other people (e.g. because it subscribes broadly)
// should filter on the gift wrap's own plaintext "p" tag — which NIP-59
// always sets to the recipient — before calling Open, rather than trying
// to interpret Open's error to find out whether a message was "for me."
// Called only on events already known to be addressed to this recipient,
// any error from Open is a genuine problem worth surfacing, not routine.
func (s *sealer) Open(gw nostr.Event) (nostr.Event, error) {
	decrypt := func(otherPubkey, ciphertext string) (string, error) {
		conversationKey, err := s.signer.ConversationKey(otherPubkey)
		if err != nil {
			return "", fmt.Errorf("messaging: conversation key: %w", err)
		}
		return nip44.Decrypt(ciphertext, conversationKey)
	}

	rumor, err := nip59.GiftUnwrap(gw, decrypt)
	if err != nil {
		return nostr.Event{}, fmt.Errorf("messaging: gift unwrap: %w", err)
	}
	return rumor, nil
}
