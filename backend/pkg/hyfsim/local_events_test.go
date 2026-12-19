package hyfsim_test

import (
	"context"
	"reflect"
	"strconv"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
)

func TestHyfsim_LocalEventsRankPopularityByPlaceAndLatestRSVP(t *testing.T) {
	const start = int64(2000000000)
	organizerScript := func(d, title, place string, offset int64) []hyfsim.ScriptedAction {
		return []hyfsim.ScriptedAction{{
			Module: "calendar", Op: "create",
			Request: raw(`{"d":"` + d + `","title":"` + title + `","description":"local gathering","location":"Community hall","placeTag":"` + place + `","tags":["music"],"start":` + jsonInt(start+offset) + `,"end":` + jsonInt(start+offset+7200) + `}`),
		}}
	}
	cfg := &hyfsim.Config{
		Clock: hyfsim.ClockVirtual, Seed: 42, MaxTurns: 40, TurnInterval: time.Millisecond,
		Personas: []hyfsim.PersonaConfig{
			{Name: "organizer", Card: "event organizer", Script: append(append(
				organizerScript("board", "Board game night", "prague", 100),
				organizerScript("band", "Small band", "prague", 200)...),
				organizerScript("brno", "Brno festival", "brno", 50)...),
			},
			{Name: "alice", Card: "attendee"}, {Name: "bob", Card: "attendee"},
			{Name: "carol", Card: "attendee"}, {Name: "viewer", Card: "event reader"},
		},
	}
	world, _, _ := runUntilDone(t, cfg, tempRunDir(t))
	viewer := world.Persona("viewer")
	var initial calendar.FeedResponse
	if err := viewer.ActJSON(context.Background(), "calendar", "feed", calendar.FeedRequest{Since: start - 1, Limit: 20}, &initial); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, event := range initial.Events {
		ids[event.Title] = event.ID
	}
	if len(ids) != 3 {
		t.Fatalf("held events = %d, want three", len(ids))
	}
	rsvp := func(persona, title, status string) {
		t.Helper()
		if err := world.Persona(persona).ActJSON(context.Background(), "calendar", "rsvp", calendar.RSVPRequest{
			EventID: ids[title], Status: status,
		}, &calendar.RSVPResponse{}); err != nil {
			t.Fatalf("%s RSVP %s: %v", persona, title, err)
		}
	}
	rsvp("alice", "Board game night", calendar.StatusAccepted)
	rsvp("bob", "Board game night", calendar.StatusAccepted)
	rsvp("carol", "Board game night", calendar.StatusTentative)
	rsvp("carol", "Board game night", calendar.StatusAccepted)
	rsvp("alice", "Small band", calendar.StatusAccepted)
	rsvp("bob", "Brno festival", calendar.StatusAccepted)
	rsvp("carol", "Brno festival", calendar.StatusAccepted)

	read := func(place string) calendar.FeedResponse {
		var feed calendar.FeedResponse
		if err := viewer.ActJSON(context.Background(), "calendar", "feed", calendar.FeedRequest{
			PlaceTag: place, Since: start - 1, Limit: 20,
		}, &feed); err != nil {
			t.Fatal(err)
		}
		return feed
	}
	prague := read("prague")
	if len(prague.Events) != 2 || prague.Events[0].Title != "Board game night" {
		t.Fatalf("Prague popularity order = %+v, want board night first of two", prague.Events)
	}
	if prague.Events[0].Attending != 3 || prague.Events[0].Tentative != 0 {
		t.Fatalf("board-night tally = %d accepted/%d tentative, want 3/0 after Carol's replacement",
			prague.Events[0].Attending, prague.Events[0].Tentative)
	}
	if prague.Events[1].Attending != 1 {
		t.Fatalf("small-band attendance = %d, want one", prague.Events[1].Attending)
	}
	brno := read("brno")
	if len(brno.Events) != 1 || brno.Events[0].Attending != 2 {
		t.Fatalf("Brno feed = %+v, want only the festival with two attendees", brno.Events)
	}
	repeat := read("prague")
	if !reflect.DeepEqual(prague, repeat) {
		t.Fatalf("identical held evidence changed the event feed:\nfirst %+v\nsecond %+v", prague, repeat)
	}
	var carolView calendar.FeedResponse
	if err := world.Persona("carol").ActJSON(context.Background(), "calendar", "feed", calendar.FeedRequest{
		PlaceTag: "prague", Since: start - 1,
	}, &carolView); err != nil {
		t.Fatal(err)
	}
	if carolView.Events[0].OwnStatus != calendar.StatusAccepted {
		t.Fatalf("Carol's own status = %q, want accepted", carolView.Events[0].OwnStatus)
	}
	var organizerAgenda calendar.FeedResponse
	if err := world.Persona("organizer").ActJSON(context.Background(), "calendar", "agenda", calendar.AgendaRequest{Since: start - 1}, &organizerAgenda); err != nil {
		t.Fatal(err)
	}
	if len(organizerAgenda.Events) != 3 {
		t.Fatalf("organizer agenda = %d events, want all three own events", len(organizerAgenda.Events))
	}
	var aliceAgenda calendar.FeedResponse
	if err := world.Persona("alice").ActJSON(context.Background(), "calendar", "agenda", calendar.AgendaRequest{Since: start - 1}, &aliceAgenda); err != nil {
		t.Fatal(err)
	}
	if len(aliceAgenda.Events) != 2 {
		t.Fatalf("alice agenda = %d events, want board night and small band", len(aliceAgenda.Events))
	}
	t.Logf("local events: praguePopular=%s attending=%d second=%s attending=%d brnoAttending=%d deterministic=true",
		prague.Events[0].Title, prague.Events[0].Attending,
		prague.Events[1].Title, prague.Events[1].Attending, brno.Events[0].Attending)
}

func jsonInt(value int64) string {
	return strconv.FormatInt(value, 10)
}
