package calendar_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type calendarUser struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
}

type calendarBackfillHost struct {
	backfill *network.Backfill
}

func (h *calendarBackfillHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}

func (h *calendarBackfillHost) Backfill() *network.Backfill { return h.backfill }

func newCalendarUser(t *testing.T, net *enginetest.RecordingNet) *calendarUser {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	e, err := engine.New(map[string]module.ModuleInfo{
		"calendar": (&calendar.Calendar{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &calendarUser{id: id, store: store, engine: e}
}

func newCalendarUserWithBackfill(t *testing.T) (*calendarUser, <-chan network.Note) {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	noteStore := network.NewNoteStore(8)
	published := make(chan network.Note, 2)
	queue := network.NewDeliveryQueueFunc(func(note network.Note) error {
		published <- note
		return nil
	})
	backfill := network.NewBackfill(mgr, noteStore, noteStore, social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}, queue)
	t.Cleanup(func() { _ = backfill.Stop() })
	net := enginetest.NewRecordingNet()
	e, err := engine.New(map[string]module.ModuleInfo{
		"calendar":  (&calendar.Calendar{}).HyfaeModule(),
		"relayhost": (&calendarBackfillHost{backfill: backfill}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &calendarUser{id: id, store: store, engine: e}, published
}

func (u *calendarUser) pubkey() string { return u.id.Signer.Pubkey() }

func (u *calendarUser) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := u.engine.Handle(context.Background(), "calendar", op, payload)
	if err != nil {
		t.Fatalf("calendar.%s: %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("decode calendar.%s: %v", op, err)
		}
	}
}

func collectTags(tags nostr.Tags, name string) []nostr.Tag {
	out := []nostr.Tag{}
	for tag := range tags.FindAll(name) {
		out = append(out, tag)
	}
	return out
}

func createEvent(t *testing.T, u *calendarUser, d, title, place string, start int64) calendar.Event {
	t.Helper()
	var created calendar.CreateResponse
	u.handle(t, "create", calendar.CreateRequest{
		D: d, Title: title, Summary: title + " summary", Description: "Bring your friends",
		Location: "Community hall", PlaceTag: place, Tags: []string{"board games"},
		Start: start, End: start + 7200,
	}, &created)
	if !created.Published {
		t.Fatal("event was not published")
	}
	return created.Event
}

func TestCalendar_CreateUsesNIP52TimeBasedShape(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	const start = int64(2000000000)
	var created calendar.CreateResponse
	alice.handle(t, "create", calendar.CreateRequest{
		D: "weekend-festival", Title: "Local festival", Description: "Two days of music",
		Location: "Riverside", Geohash: "u2fkb", PlaceTag: "New York", Tags: []string{"Music", "festival"},
		Start: start, End: start + 90000,
	}, &created)
	wire := net.OfKind(calendar.KindEvent)
	if len(wire) != 1 {
		t.Fatalf("calendar events on wire = %d, want one", len(wire))
	}
	evt := wire[0]
	if evt.Tags.GetD() != "weekend-festival" || evt.Tags.Find("title")[1] != "Local festival" {
		t.Fatalf("event identity tags = %+v", evt.Tags)
	}
	if evt.Tags.Find("start")[1] != strconv.FormatInt(start, 10) || evt.Tags.Find("end")[1] != strconv.FormatInt(start+90000, 10) {
		t.Fatalf("event time tags = %+v", evt.Tags)
	}
	if evt.Tags.Find("g")[1] != "u2fkb" {
		t.Fatalf("event geohash tag = %+v, want u2fkb", evt.Tags.Find("g"))
	}
	dayTags := collectTags(evt.Tags, "D")
	if len(dayTags) != 2 || dayTags[0][1] != strconv.FormatInt(start/86400, 10) || dayTags[1][1] != strconv.FormatInt((start+90000-1)/86400, 10) {
		t.Fatalf("required D day tags = %+v, want both covered days", dayTags)
	}
	var places, topics []string
	for _, tag := range collectTags(evt.Tags, "t") {
		if tag[1] == "new-york" {
			places = append(places, tag[1])
		}
		if tag[1] == "music" || tag[1] == "festival" {
			topics = append(topics, tag[1])
		}
	}
	if len(places) != 1 || len(topics) != 2 {
		t.Fatalf("normalized place/topic tags = %+v", collectTags(evt.Tags, "t"))
	}
}

func TestCalendar_FeedAskNetworkEmitsKindAndPlaceWants(t *testing.T) {
	alice, published := newCalendarUserWithBackfill(t)
	alice.handle(t, "feed", calendar.FeedRequest{AskNetwork: true, Limit: 50}, &calendar.FeedResponse{})
	want, ok := network.ParseWantList(<-published)
	if !ok || len(want.Kinds) != 1 || want.Kinds[0] != calendar.KindEvent || len(want.Tags) != 0 {
		t.Fatalf("unfiltered calendar want = %+v, want kind %d without tags", want, calendar.KindEvent)
	}
	alice.handle(t, "feed", calendar.FeedRequest{AskNetwork: true, PlaceTag: "New York", Limit: 50}, &calendar.FeedResponse{})
	want, ok = network.ParseWantList(<-published)
	if !ok || len(want.Kinds) != 1 || want.Kinds[0] != calendar.KindEvent || len(want.Tags) != 1 || want.Tags[0] != "new-york" {
		t.Fatalf("place calendar want = %+v, want kind %d and normalized place", want, calendar.KindEvent)
	}
}

func TestCalendar_GetAskNetworkRequestsExactCoordinate(t *testing.T) {
	alice, published := newCalendarUserWithBackfill(t)
	created := createEvent(t, alice, "board-night", "Board night", "prague", 2000000000)
	alice.handle(t, "get", calendar.GetRequest{Coordinate: created.Coordinate, AskNetwork: true}, &calendar.GetResponse{})
	want, ok := network.ParseWantList(<-published)
	if !ok || want.DTag != "board-night" || len(want.Authors) != 1 || want.Authors[0] != alice.pubkey() || len(want.Kinds) != 1 || want.Kinds[0] != calendar.KindEvent {
		t.Fatalf("quoted event want = %+v, want exact calendar coordinate", want)
	}
}

func TestCalendar_FeedRanksPopularityAndLatestRSVPWithoutDoubleCounting(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	carol := newCalendarUser(t, net)
	const start = int64(2000000000)
	a := createEvent(t, alice, "a", "Board game night", "prague", start+100)
	b := createEvent(t, alice, "b", "Small band", "prague", start+200)
	createEvent(t, alice, "c", "Brno festival", "brno", start+50)

	bob.handle(t, "rsvp", calendar.RSVPRequest{EventID: a.ID, Status: calendar.StatusTentative}, &calendar.RSVPResponse{})
	bob.handle(t, "rsvp", calendar.RSVPRequest{EventID: a.ID, Status: calendar.StatusAccepted}, &calendar.RSVPResponse{})
	carol.handle(t, "rsvp", calendar.RSVPRequest{EventID: a.ID, Status: calendar.StatusAccepted}, &calendar.RSVPResponse{})
	bob.handle(t, "rsvp", calendar.RSVPRequest{EventID: b.ID, Status: calendar.StatusAccepted}, &calendar.RSVPResponse{})
	carol.handle(t, "rsvp", calendar.RSVPRequest{EventID: b.ID, Status: calendar.StatusTentative}, &calendar.RSVPResponse{})

	var feed calendar.FeedResponse
	alice.handle(t, "feed", calendar.FeedRequest{PlaceTag: "prague", Since: start, Limit: 10}, &feed)
	if len(feed.Events) != 2 {
		t.Fatalf("Prague events = %d, want two", len(feed.Events))
	}
	if feed.Events[0].ID != a.ID || feed.Events[0].Attending != 2 || feed.Events[0].Tentative != 0 {
		t.Fatalf("most popular event = %+v, want A with two accepted and no tentative after Bob's update", feed.Events[0])
	}
	if feed.Events[1].ID != b.ID || feed.Events[1].Attending != 1 || feed.Events[1].Tentative != 1 {
		t.Fatalf("second event = %+v, want B with one accepted and one tentative", feed.Events[1])
	}

	bob.handle(t, "feed", calendar.FeedRequest{PlaceTag: "prague", Since: start}, &feed)
	if feed.Events[0].OwnStatus != calendar.StatusAccepted {
		t.Fatalf("Bob's status = %q, want accepted", feed.Events[0].OwnStatus)
	}
	bob.handle(t, "rsvp", calendar.RSVPRequest{EventID: b.ID, Status: calendar.StatusDeclined}, &calendar.RSVPResponse{})
	var afterDecline calendar.FeedResponse
	alice.handle(t, "feed", calendar.FeedRequest{PlaceTag: "prague", Since: start}, &afterDecline)
	if afterDecline.Events[1].Attending != 0 || afterDecline.Events[1].Tentative != 1 {
		t.Fatalf("declined RSVP still counted: %+v", afterDecline.Events[1])
	}
	if afterDecline.Events[0].Attending != 2 {
		t.Fatalf("RSVP update double-counted A: %+v", afterDecline.Events[0])
	}
}

func TestCalendar_RSVPIngestNotifiesOrganizerOnce(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	event := createEvent(t, alice, "notify", "Neighborhood concert", "prague", 2000000000)
	evt := nostr.Event{
		PubKey: bob.pubkey(), Kind: calendar.KindRSVP, CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"a", event.Coordinate}, {"e", event.ID}, {"d", "bob-response"},
			{"status", calendar.StatusAccepted}, {"p", alice.pubkey()},
		},
	}
	if err := bob.id.Signer.Sign(&evt); err != nil {
		t.Fatal(err)
	}
	notifier := &module.MemoryNotifier{}
	ctx := module.Context{Context: context.Background(), Store: alice.store, Notify: notifier}
	var handle func(module.Context, *nostr.Event) error
	for _, subscription := range (&calendar.Calendar{}).Subscriptions() {
		if subscription.Name == "calendar-rsvps" {
			handle = subscription.Handle
		}
	}
	for range 2 {
		if err := handle(ctx, &evt); err != nil {
			t.Fatal(err)
		}
	}
	notifications := notifier.All()
	if len(notifications) != 1 || notifications[0].Type != "calendar.rsvp" || notifications[0].For != alice.pubkey() {
		t.Fatalf("notifications = %+v, want one calendar.rsvp for the organizer", notifications)
	}
}
