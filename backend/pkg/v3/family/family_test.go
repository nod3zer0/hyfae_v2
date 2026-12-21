package family_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func key(t *testing.T) identity.Signer {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return id.Signer
}

func enrolled(t *testing.T) (identity.Signer, identity.Signer, *family.DeviceList) {
	t.Helper()
	master, device := key(t), key(t)
	list, err := family.Enroll(master, device, "pc-node", nil, time.Unix(100, 0))
	if err != nil {
		t.Fatalf("Enroll: %v", err)
	}
	return master, device, list
}

func TestEnrolledDeviceServesWithIndependentKeys(t *testing.T) {
	master, device, list := enrolled(t)
	if master.Pubkey() == device.Pubkey() {
		t.Fatal("device and social key are shared")
	}
	directory := family.NewDirectory()
	if _, err := directory.Apply(list.Event); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	service := nostr.Event{Kind: 21006, Content: "media-signal"}
	if err := family.SignResource(device, list, &service, time.Unix(101, 0)); err != nil {
		t.Fatalf("SignResource: %v", err)
	}
	if service.PubKey != device.Pubkey() || service.PubKey == master.Pubkey() {
		t.Fatalf("resource signed by wrong key: %s", service.PubKey)
	}
	if _, err := directory.VerifyResource(service); err != nil {
		t.Fatalf("VerifyResource: %v", err)
	}
}

func TestFamilyPresenceAndCapabilityNotesVerify(t *testing.T) {
	_, device, list := enrolled(t)
	directory := family.NewDirectory()
	if _, err := directory.Apply(list.Event); err != nil {
		t.Fatal(err)
	}
	author := social.Contact{Node: social.NewNode(device.Pubkey(), "")}
	presence, err := family.SignResourceNote(device, list,
		network.Presence{Relays: []string{"wss://relay.example"}}.ToNote(author), time.Unix(101, 0))
	if err != nil {
		t.Fatalf("sign presence: %v", err)
	}
	capabilities, err := family.SignResourceNote(device, list,
		network.NodeCapabilities{V: 1, Protocols: map[string]bool{network.CapWantlist: true, network.CapWebRTCMedia: true}}.ToNote(author),
		time.Unix(102, 0))
	if err != nil {
		t.Fatalf("sign capabilities: %v", err)
	}
	for _, note := range []network.Note{presence, capabilities} {
		var event nostr.Event
		if err := json.Unmarshal(note.Raw, &event); err != nil {
			t.Fatal(err)
		}
		if _, err := directory.VerifyResource(event); err != nil {
			t.Fatalf("verify kind %d: %v", event.Kind, err)
		}
		if _, ok := network.ParsePresence(note); event.Kind == network.KindPresence && !ok {
			t.Fatal("signed presence did not parse")
		}
		if doc, ok := network.ParseNodeCapabilities(note); event.Kind == network.KindCapabilities && (!ok || !doc.Protocols[network.CapWebRTCMedia]) {
			t.Fatal("signed media capability did not survive")
		}
	}
}

func TestArbitraryFamilyClaimAndSocialAuthorshipAreRejected(t *testing.T) {
	_, device, list := enrolled(t)
	directory := family.NewDirectory()
	if _, err := directory.Apply(list.Event); err != nil {
		t.Fatal(err)
	}
	stranger := key(t)
	forged := nostr.Event{Kind: 21006, PubKey: stranger.Pubkey(), Content: "claim", Tags: list.Event.Tags}
	if err := stranger.Sign(&forged); err != nil {
		t.Fatal(err)
	}
	if _, err := directory.VerifyResource(forged); err == nil {
		t.Fatal("a stranger's family tag was accepted as enrollment")
	}
	post := nostr.Event{Kind: 1, Content: "not a resource event"}
	if err := family.SignResource(device, list, &post, time.Unix(102, 0)); err == nil {
		t.Fatal("device signed a social post as family service")
	}
}

func TestRevocationBlocksFutureServiceButReplayCannotRestoreMembership(t *testing.T) {
	master, device, list := enrolled(t)
	revoked, err := family.Revoke(master, list, device.Pubkey(), time.Unix(110, 0))
	if err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	directory := family.NewDirectory()
	if _, err := directory.Apply(list.Event); err != nil {
		t.Fatal(err)
	}
	if _, err := directory.Apply(revoked.Event); err != nil {
		t.Fatalf("apply revocation: %v", err)
	}
	service := nostr.Event{Kind: 21006, Content: "signal"}
	if err := family.SignResource(device, list, &service, time.Unix(111, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := directory.VerifyResource(service); err == nil {
		t.Fatal("revoked device received new family service")
	}
	if _, err := directory.Apply(list.Event); err == nil {
		t.Fatal("replayed roster restored revoked membership")
	}
	if !revoked.Members[device.Pubkey()].Revoked {
		t.Fatal("revocation erased rather than retained membership history")
	}
}

func TestSecondEnrollmentDoesNotMultiplyFamilyMembership(t *testing.T) {
	master, device, list := enrolled(t)
	if _, err := family.Enroll(master, device, "duplicate", list, time.Unix(120, 0)); err == nil {
		t.Fatal("active device enrolled twice")
	}
	other := key(t)
	withOther, err := family.Enroll(master, other, "phone", list, time.Unix(121, 0))
	if err != nil {
		t.Fatalf("second device enrollment: %v", err)
	}
	if got := len(withOther.ActiveDeviceIDs()); got != 2 {
		t.Fatalf("active devices = %d, want two distinct devices", got)
	}
}

func TestDeviceCannotBeActiveInTwoFamilies(t *testing.T) {
	_, device, first := enrolled(t)
	otherMaster := key(t)
	second, err := family.Enroll(otherMaster, device, "pc-node", nil, time.Unix(130, 0))
	if err != nil {
		t.Fatal(err)
	}
	directory := family.NewDirectory()
	if _, err := directory.Apply(first.Event); err != nil {
		t.Fatal(err)
	}
	if _, err := directory.Apply(second.Event); err == nil {
		t.Fatal("one device was active in two families at the same roster time")
	}
}
