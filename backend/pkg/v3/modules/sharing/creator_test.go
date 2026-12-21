package sharing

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

func resourceEvent(t *testing.T, device identity.Signer, list *family.DeviceList, note network.Note) nostr.Event {
	t.Helper()
	note.Timestamp = time.Unix(1000, 0)
	bound, err := family.SignResourceNote(device, list, note, time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}
	var event nostr.Event
	if err := json.Unmarshal(bound.Raw, &event); err != nil {
		t.Fatal(err)
	}
	return event
}

func TestCreatorAvailabilityRosterLaterPresenceCapabilitiesAndRevocation(t *testing.T) {
	master, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1100, 0)
	list, err := family.Enroll(master.Signer, device.Signer, "home-server", nil, time.Unix(900, 0))
	if err != nil {
		t.Fatal(err)
	}
	policy := NewPolicy(nil, "reader", func() time.Time { return now })
	status := newStatus(nil, policy, "reader", func() time.Time { return now })
	author := social.Contact{Node: social.NewNode(device.Signer.Pubkey(), "")}
	presence := resourceEvent(t, device.Signer, list, network.Presence{Relays: []string{"wss://relay.example"}}.ToNote(author))
	capabilities := resourceEvent(t, device.Signer, list, network.NodeCapabilities{V: 1, Protocols: map[string]bool{
		network.CapWantlist: true, network.CapWebRTCMedia: true,
	}}.ToNote(author))
	// Relay order is not enrollment order. Retain evidence before the roster.
	status.recordResourceEvent(presence)
	status.recordResourceEvent(capabilities)
	if got, err := status.CreatorAvailability(master.Signer.Pubkey()); err != nil || got.State != "availability-unknown" {
		t.Fatalf("before roster = %+v, %v", got, err)
	}
	if err := policy.ApplyDeviceList(list.Event); err != nil {
		t.Fatal(err)
	}
	status.Record(network.ServeObservation{
		At: now.Add(-time.Minute), Direction: "in", Requester: device.Signer.Pubkey(),
		Class: network.AskBlob, Resource: network.Resource{MediaSHA256: "media-sha", Author: master.Signer.Pubkey()},
		Bytes: 128, RuleID: "allow-family",
	})
	got, err := status.CreatorAvailability(master.Signer.Pubkey())
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "recently-present" || !got.EventsSupported || !got.MediaSupported || got.LastSuccessAt != now.Add(-time.Minute).Unix() {
		t.Fatalf("creator evidence = %+v", got)
	}
	if len(got.Devices) != 1 || got.Devices[0].LastSuccessAt == 0 {
		t.Fatalf("device evidence = %+v", got.Devices)
	}

	revoked, err := family.Revoke(master.Signer, list, device.Signer.Pubkey(), time.Unix(1200, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := policy.ApplyDeviceList(revoked.Event); err != nil {
		t.Fatal(err)
	}
	got, err = status.CreatorAvailability(master.Signer.Pubkey())
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "availability-unknown" || got.EventsSupported || got.MediaSupported {
		t.Fatalf("revoked device still contributes availability: %+v", got)
	}
}

func TestCreatorPresenceExpiresInsteadOfStayingOnline(t *testing.T) {
	master, _ := identity.Generate()
	device, _ := identity.Generate()
	now := time.Unix(1000+int64(network.PresenceFreshnessWindow/time.Second)+1, 0)
	list, err := family.Enroll(master.Signer, device.Signer, "server", nil, time.Unix(900, 0))
	if err != nil {
		t.Fatal(err)
	}
	policy := NewPolicy(nil, "reader", func() time.Time { return now })
	if err := policy.ApplyDeviceList(list.Event); err != nil {
		t.Fatal(err)
	}
	status := newStatus(nil, policy, "reader", func() time.Time { return now })
	author := social.Contact{Node: social.NewNode(device.Signer.Pubkey(), "")}
	status.recordResourceEvent(resourceEvent(t, device.Signer, list, network.Presence{Relays: []string{"wss://relay.example"}}.ToNote(author)))
	got, err := status.CreatorAvailability(master.Signer.Pubkey())
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "availability-unknown" {
		t.Fatalf("stale presence state = %q", got.State)
	}
}
