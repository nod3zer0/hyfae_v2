package sharing

import (
	"context"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func TestDeviceProofEnrollmentAndRevocationUseIndependentSigners(t *testing.T) {
	master, _ := identity.Generate()
	device, _ := identity.Generate()
	now := time.Unix(1000, 0)
	s := &Sharing{policy: NewPolicy(nil, master.Signer.Pubkey(), func() time.Time { return now })}
	var published []nostr.Event
	s.policy.ctx = module.NewContext(module.ContextParams{
		Parent: context.Background(), Identity: master.Signer, Now: func() time.Time { return now },
		Publish: messaging.PublisherFunc(func(_ context.Context, event nostr.Event) error {
			published = append(published, event)
			return nil
		}),
	})
	proof, err := family.NewDeviceProofForFamily(master.Signer.Pubkey(), device.Signer, "home-server", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	enrolled, err := s.handleDeviceEnroll(context.Background(), DeviceEnrollRequest{Proof: proof})
	if err != nil {
		t.Fatalf("enroll: %v", err)
	}
	if enrolled.Roster.PubKey != master.Signer.Pubkey() || enrolled.Roster.Kind != family.KindDeviceList {
		t.Fatalf("roster signed by wrong identity: %+v", enrolled.Roster)
	}
	if len(published) != 1 || published[0].ID != enrolled.Roster.ID {
		t.Fatal("signed roster was not published")
	}
	current := s.policy.CurrentDeviceList(master.Signer.Pubkey())
	if current == nil {
		t.Fatal("enrolled roster was not installed")
	}
	member := current.Members[device.Signer.Pubkey()]
	if !member.Proof.CheckID() {
		t.Fatal("enrolled proof ID is invalid")
	}
	revoked, err := s.handleDeviceRevoke(context.Background(), DeviceRevokeRequest{Pubkey: device.Signer.Pubkey()})
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if revoked.Roster.Content == enrolled.Roster.Content {
		t.Fatal("revocation did not advance roster content")
	}
	current = s.policy.CurrentDeviceList(master.Signer.Pubkey())
	if current.Version != 2 || !current.Members[device.Signer.Pubkey()].Revoked {
		t.Fatalf("revocation state = %+v", current)
	}
}

func TestDeviceProofUsesOnlyRunningDeviceKey(t *testing.T) {
	master, _ := identity.Generate()
	device, _ := identity.Generate()
	s := &Sharing{policy: NewPolicy(nil, device.Signer.Pubkey(), nil)}
	s.policy.ctx = module.NewContext(module.ContextParams{Parent: context.Background(), Identity: device.Signer})
	response, err := s.DeviceProof(DeviceProofRequest{Family: master.Signer.Pubkey(), DeviceID: "server", Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	if response.Proof.PubKey != device.Signer.Pubkey() || response.Proof.Kind != family.KindDeviceProof {
		t.Fatalf("proof signed by wrong key: %+v", response.Proof)
	}
	if _, err := family.EnrollWithProof(master.Signer, response.Proof, nil, time.Now()); err != nil {
		t.Fatalf("social key could not enroll daemon proof: %v", err)
	}
}
