package messaging_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
)

func TestSealer_SealThenOpenRoundTrips(t *testing.T) {
	sender, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	recipient, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	var published nostr.Event
	pub := messaging.PublisherFunc(func(_ context.Context, evt nostr.Event) error {
		published = evt
		return nil
	})

	senderSealer := messaging.NewSealer(sender.Signer, pub)
	recipientSealer := messaging.NewSealer(recipient.Signer, nil)

	rumor := nostr.Event{Kind: 9999, Content: "secret plans", CreatedAt: nostr.Now()}
	if err := senderSealer.Seal(context.Background(), recipient.Signer.Pubkey(), rumor); err != nil {
		t.Fatalf("Seal: %v", err)
	}

	if published.Kind != nostr.KindGiftWrap {
		t.Fatalf("published event kind = %d, want %d (NIP-59 gift wrap)", published.Kind, nostr.KindGiftWrap)
	}
	if published.Content == "secret plans" {
		t.Fatal("published event content is plaintext — it was not actually encrypted")
	}

	opened, err := recipientSealer.Open(published)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if opened.Kind != 9999 {
		t.Fatalf("opened.Kind = %d, want 9999", opened.Kind)
	}
	if opened.Content != "secret plans" {
		t.Fatalf("opened.Content = %q, want %q", opened.Content, "secret plans")
	}
}

func TestSealer_OpenFailsForTheWrongRecipient(t *testing.T) {
	sender, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	recipient, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	eavesdropper, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	var published nostr.Event
	pub := messaging.PublisherFunc(func(_ context.Context, evt nostr.Event) error {
		published = evt
		return nil
	})

	senderSealer := messaging.NewSealer(sender.Signer, pub)
	if err := senderSealer.Seal(context.Background(), recipient.Signer.Pubkey(), nostr.Event{Kind: 1, Content: "hi"}); err != nil {
		t.Fatalf("Seal: %v", err)
	}

	eavesdropperSealer := messaging.NewSealer(eavesdropper.Signer, nil)
	if _, err := eavesdropperSealer.Open(published); err == nil {
		t.Fatal("expected Open to fail for a party the message was not addressed to")
	}
}

func TestSealer_PropagatesAPublishError(t *testing.T) {
	sender, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	boom := context.Canceled
	pub := messaging.PublisherFunc(func(context.Context, nostr.Event) error {
		return boom
	})

	sealer := messaging.NewSealer(sender.Signer, pub)
	err = sealer.Seal(context.Background(), sender.Signer.Pubkey(), nostr.Event{Kind: 1})
	if err == nil {
		t.Fatal("expected Seal to propagate the publisher's error")
	}
}
