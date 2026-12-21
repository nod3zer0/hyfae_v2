package calendar_test

import (
	"context"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
)

func TestCalendar_SocialReasonsAndProximityFeed(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	const start = int64(2000000000)
	var near calendar.CreateResponse
	alice.handle(t, "create", calendar.CreateRequest{
		D: "near", Title: "Prague meetup", Description: "Near", PlaceTag: "prague",
		Geohash: "u2fkb", Start: start, End: start + 3600,
	}, &near)
	var far calendar.CreateResponse
	bob.handle(t, "create", calendar.CreateRequest{
		D: "far", Title: "New York meetup", Description: "Far", PlaceTag: "new-york",
		Geohash: "dr5ru", Start: start + 100, End: start + 3700,
	}, &far)
	bob.handle(t, "rsvp", calendar.RSVPRequest{EventID: near.Event.ID, Status: calendar.StatusAccepted}, &calendar.RSVPResponse{})

	var social calendar.FeedResponse
	alice.handle(t, "feed", calendar.FeedRequest{Authors: []string{alice.pubkey()}, Since: start}, &social)
	if len(social.Events) != 1 || !social.Events[0].FromNetwork || social.Events[0].ID != near.Event.ID {
		t.Fatalf("organizer feed = %+v", social.Events)
	}
	alice.handle(t, "feed", calendar.FeedRequest{AttendingBy: []string{bob.pubkey()}, Since: start}, &social)
	if len(social.Events) != 1 || !social.Events[0].FriendAttending {
		t.Fatalf("attendee feed = %+v", social.Events)
	}

	var proximity calendar.FeedResponse
	alice.handle(t, "feed", calendar.FeedRequest{
		NearGeohash: "u2fkb", RadiusMeters: 50000, Since: start, Sort: "soon",
	}, &proximity)
	if len(proximity.Events) != 1 || proximity.Events[0].ID != near.Event.ID || proximity.Events[0].DistanceMeters > 50000 {
		t.Fatalf("proximity feed = %+v", proximity.Events)
	}
}

func TestCalendar_ProximityAlertNotifiesOnceAndPersists(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	const start = int64(2000000000)
	var saved calendar.SetProximityAlertResponse
	alice.handle(t, "setProximityAlert", calendar.SetProximityAlertRequest{
		Name: "Prague", Geohash: "u2fkb", RadiusMeters: 50000,
	}, &saved)
	if saved.Alert.ID == "" {
		t.Fatal("proximity alert has no id")
	}
	var listed calendar.ProximityAlertsResponse
	alice.handle(t, "proximityAlerts", calendar.ProximityAlertsRequest{}, &listed)
	if len(listed.Alerts) != 1 || listed.Alerts[0].Name != "Prague" {
		t.Fatalf("stored alerts = %+v", listed.Alerts)
	}

	create := func(d, title, geohash string) {
		t.Helper()
		bob.handle(t, "create", calendar.CreateRequest{
			D: d, Title: title, Description: title, PlaceTag: "test", Geohash: geohash,
			Start: start, End: start + 3600,
		}, &calendar.CreateResponse{})
	}
	net.ArmBootBuffer()
	create("near-alert", "Nearby concert", "u2fkb")
	create("far-alert", "Far concert", "dr5ru")

	cal := &calendar.Calendar{}
	if err := cal.Provision(module.Context{
		Context: context.Background(), Identity: alice.id.Signer, Publish: net,
		Store: alice.store, Now: time.Now,
	}); err != nil {
		t.Fatal(err)
	}
	var ingest func(module.Context, *nostr.Event) error
	for _, subscription := range cal.Subscriptions() {
		if subscription.Name == "calendar-events" {
			ingest = subscription.Handle
		}
	}
	if ingest == nil {
		t.Fatal("calendar event ingest not registered")
	}
	notifier := &module.MemoryNotifier{}
	ctx := module.Context{Context: context.Background(), Store: alice.store, Notify: notifier}
	for _, evt := range net.OfKind(calendar.KindEvent) {
		for range 2 {
			if err := ingest(ctx, &evt); err != nil {
				t.Fatal(err)
			}
		}
	}
	notifications := notifier.All()
	proximityCount, ingestCount := 0, 0
	for _, notification := range notifications {
		switch notification.Type {
		case "calendar.proximity":
			proximityCount++
			if notification.For != alice.pubkey() {
				t.Fatalf("proximity notification recipient = %q", notification.For)
			}
		case "event.ingested":
			ingestCount++
		}
	}
	if proximityCount != 1 || ingestCount != 2 {
		t.Fatalf("notifications = %+v, want one proximity alert and two ingest refreshes", notifications)
	}

	var deleted calendar.DeleteProximityAlertResponse
	alice.handle(t, "deleteProximityAlert", calendar.DeleteProximityAlertRequest{ID: saved.Alert.ID}, &deleted)
	if !deleted.Deleted {
		t.Fatal("saved alert was not deleted")
	}
	alice.handle(t, "proximityAlerts", calendar.ProximityAlertsRequest{}, &listed)
	if len(listed.Alerts) != 0 {
		t.Fatalf("alerts after deletion = %+v", listed.Alerts)
	}
}
