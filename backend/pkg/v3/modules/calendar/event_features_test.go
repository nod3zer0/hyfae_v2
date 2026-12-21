package calendar_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
)

func TestCalendar_AttendeesAndFriendAttendanceFeed(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	carol := newCalendarUser(t, net)
	const start = int64(2000000000)
	a := createEvent(t, alice, "a", "Board night", "prague", start)
	createEvent(t, alice, "b", "Unpopular concert", "prague", start+100)
	bob.handle(t, "rsvp", calendar.RSVPRequest{EventID: a.ID, Status: calendar.StatusAccepted}, &calendar.RSVPResponse{})
	carol.handle(t, "rsvp", calendar.RSVPRequest{EventID: a.ID, Status: calendar.StatusTentative}, &calendar.RSVPResponse{})

	var attendees calendar.AttendeesResponse
	alice.handle(t, "attendees", calendar.AttendeesRequest{EventID: a.ID}, &attendees)
	if len(attendees.Attendees) != 2 || attendees.Attendees[0].Status != calendar.StatusAccepted || attendees.Attendees[1].Status != calendar.StatusTentative {
		t.Fatalf("attendees = %+v, want accepted then tentative", attendees.Attendees)
	}
	var feed calendar.FeedResponse
	alice.handle(t, "feed", calendar.FeedRequest{AttendingBy: []string{bob.pubkey()}, Since: start}, &feed)
	if len(feed.Events) != 1 || feed.Events[0].ID != a.ID {
		t.Fatalf("Bob-attended feed = %+v, want only board night", feed.Events)
	}
	alice.handle(t, "feed", calendar.FeedRequest{AttendingBy: []string{carol.pubkey()}, Since: start}, &feed)
	if len(feed.Events) != 1 || feed.Events[0].ID != a.ID {
		t.Fatalf("Carol-tentative feed = %+v, want only board night", feed.Events)
	}
}

func TestCalendar_FeedUnionsSubscribedTagsWithSocialScopes(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	carol := newCalendarUser(t, net)
	const start = int64(2000000000)
	own := createEvent(t, alice, "own", "Own Prague event", "prague", start)
	tagged := createEvent(t, bob, "tagged", "Tagged Brno event", "brno", start+100)
	createEvent(t, carol, "other", "Other event", "olomouc", start+200)

	var feed calendar.FeedResponse
	alice.handle(t, "feed", calendar.FeedRequest{
		Authors: []string{alice.pubkey()}, Tags: []string{" Brno "}, Since: start,
	}, &feed)
	if len(feed.Events) != 2 {
		t.Fatalf("author/tag union = %+v, want own and tagged events", feed.Events)
	}
	ids := map[string]bool{}
	for _, event := range feed.Events {
		ids[event.ID] = true
	}
	if !ids[own.ID] || !ids[tagged.ID] {
		t.Fatalf("author/tag union ids = %v, want %s and %s", ids, own.ID, tagged.ID)
	}
	alice.handle(t, "feed", calendar.FeedRequest{Tags: []string{"brno"}, Since: start}, &feed)
	if len(feed.Events) != 1 || feed.Events[0].ID != tagged.ID {
		t.Fatalf("tag-only feed = %+v, want only the Brno event", feed.Events)
	}
}

func TestCalendar_DeleteOwnEventRemovesAllRevisionsAndPublishesNIP09(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	const start = int64(2000000000)
	createEvent(t, alice, "delete-me", "First title", "prague", start)
	second := createEvent(t, alice, "delete-me", "Updated title", "prague", start)
	foreign := createEvent(t, bob, "foreign", "Bob's event", "prague", start)

	var deleted calendar.DeleteResponse
	alice.handle(t, "delete", calendar.DeleteRequest{EventID: second.ID}, &deleted)
	if !deleted.Deleted || deleted.NotesGone != 2 || !deleted.Published {
		t.Fatalf("delete response = %+v, want two revisions deleted and published", deleted)
	}
	wire := net.OfKind(nostr.KindDeletion)
	if len(wire) != 1 || wire[0].Tags.Find("a")[1] != second.Coordinate || wire[0].Tags.Find("e")[1] != second.ID {
		t.Fatalf("deletion tags = %+v, want coordinate and latest revision", wire)
	}
	var feed calendar.FeedResponse
	alice.handle(t, "feed", calendar.FeedRequest{Since: start}, &feed)
	if len(feed.Events) != 1 || feed.Events[0].ID != foreign.ID {
		t.Fatalf("feed after deletion = %+v, want only Bob's event", feed.Events)
	}
	bob.handle(t, "feed", calendar.FeedRequest{Since: start}, &feed)
	if len(feed.Events) != 1 || feed.Events[0].ID != foreign.ID {
		t.Fatalf("ingest feed after deletion = %+v, want only Bob's event", feed.Events)
	}
	payload, _ := json.Marshal(calendar.DeleteRequest{EventID: foreign.ID})
	if _, err := alice.engine.Handle(context.Background(), "calendar", "delete", payload); err == nil {
		t.Fatal("Alice deleted Bob's event: owner authorization failed")
	}
}
