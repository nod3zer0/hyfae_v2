package calendar_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
)

func TestCalendar_AgendaIncludesOwnAndJoinedEventsOnly(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	const start = int64(2000000000)
	own := createEvent(t, alice, "own", "My board night", "prague", start+200)
	joined := createEvent(t, bob, "joined", "Band I joined", "prague", start+100)
	declined := createEvent(t, bob, "declined", "Band I declined", "prague", start+50)
	createEvent(t, bob, "other", "Unrelated concert", "prague", start+25)

	alice.handle(t, "rsvp", calendar.RSVPRequest{EventID: joined.ID, Status: calendar.StatusAccepted}, &calendar.RSVPResponse{})
	alice.handle(t, "rsvp", calendar.RSVPRequest{EventID: declined.ID, Status: calendar.StatusDeclined}, &calendar.RSVPResponse{})

	var agenda calendar.FeedResponse
	alice.handle(t, "agenda", calendar.AgendaRequest{Since: start}, &agenda)
	if len(agenda.Events) != 2 {
		t.Fatalf("agenda = %+v, want own and accepted events only", agenda.Events)
	}
	if agenda.Events[0].ID != joined.ID || agenda.Events[1].ID != own.ID {
		t.Fatalf("agenda order = %+v, want joined then own by start time", agenda.Events)
	}
}

func TestCalendar_EditUsesLatestRevisionAndCoordinateLookup(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	const start = int64(2000000000)
	first := createEvent(t, alice, "editable", "Original title", "prague", start)
	second := createEvent(t, alice, "editable", "Updated title", "prague", start)
	if first.ID == second.ID {
		t.Fatal("event revision reused the same event id")
	}
	var got calendar.GetResponse
	alice.handle(t, "get", calendar.GetRequest{Coordinate: second.Coordinate}, &got)
	if got.Event.ID != second.ID || got.Event.Title != "Updated title" {
		t.Fatalf("coordinate lookup = %+v, want latest revision", got.Event)
	}
	if got.Event.PlaceTag != "prague" {
		t.Fatalf("place tag = %q, want prague", got.Event.PlaceTag)
	}
}
