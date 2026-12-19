package mailbox_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/mailbox"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func TestMailboxRetainsFamilyCiphertextWithoutSocialKeyOrDecryption(t *testing.T) {
	master, _ := identity.Generate()
	device, _ := identity.Generate()
	net := enginetest.NewRecordingNet()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	newEngine := func() *engine.Engine {
		e, err := engine.New(map[string]module.ModuleInfo{
			"mailbox": (&mailbox.Mailbox{}).HyfaeModule(),
		}, engine.WithSigner(device.Signer), engine.WithPublisher(net), engine.WithStore(store))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := newEngine()
	defer e.Shutdown(context.Background())
	net.Register(e)
	payload, _ := json.Marshal(mailbox.ConfigureRequest{Family: master.Signer.Pubkey()})
	if _, err := e.Handle(context.Background(), "mailbox", "configure", payload); err != nil {
		t.Fatal(err)
	}
	if err := e.Restart(context.Background(), "mailbox"); err != nil {
		t.Fatal(err)
	}

	seal := messaging.NewSealer(master.Signer, net)
	if err := seal.Seal(context.Background(), master.Signer.Pubkey(), nostr.Event{
		Kind: 21012, PubKey: master.Signer.Pubkey(), Content: `{"private":"sync"}`,
	}); err != nil {
		t.Fatal(err)
	}
	wire := net.OfKind(nostr.KindGiftWrap)
	if len(wire) != 1 {
		t.Fatalf("gift wraps = %d", len(wire))
	}
	stored, err := store.Notes().Get(context.Background(), wire[0].ID)
	if err != nil || string(stored.Raw) == "" {
		t.Fatalf("mailbox did not retain exact raw ciphertext: %+v, %v", stored, err)
	}
	pinned, err := store.Pins().IsPinned(context.Background(), wire[0].ID)
	if err != nil || !pinned {
		t.Fatalf("mailbox envelope is not protected from retention: %v, %v", pinned, err)
	}
	other, _ := identity.Generate()
	if err := seal.Seal(context.Background(), other.Signer.Pubkey(), nostr.Event{Kind: 21012, Content: `{}`}); err != nil {
		t.Fatal(err)
	}
	otherWire := net.OfKind(nostr.KindGiftWrap)[1]
	if _, err := store.Notes().Get(context.Background(), otherWire.ID); err == nil {
		t.Fatal("mailbox subscribed to another family's envelope")
	}
}
