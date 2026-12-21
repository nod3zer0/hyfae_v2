// Package calendar implements local discovery of NIP-52 time-based calendar
// events and RSVPs. Place tags provide the same explicit, unverified area
// convention as posts; popularity counts distinct latest held RSVPs, never a
// claim about global attendance.
package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	KindEvent = 31923
	KindRSVP  = 31925

	StatusAccepted  = "accepted"
	StatusTentative = "tentative"
	StatusDeclined  = "declined"

	maxEventDuration = 31 * 24 * time.Hour
)

func init() { module.Register(&Calendar{}) }

type backfillHost interface {
	Backfill() *network.Backfill
}

type Calendar struct {
	identity identity.Signer
	publish  messaging.Publisher
	backfill *network.Backfill
	notes    repository.NoteRepository
	ratings  repository.RatingRepository
	reposts  repository.RepostRepository
	docs     repository.DocumentRepository
	now      func() time.Time
	self     string
}

func (*Calendar) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "calendar", New: func() module.Module { return &Calendar{} }}
}

var (
	_ module.Provisioner = (*Calendar)(nil)
	_ module.Validator   = (*Calendar)(nil)
	_ module.Handler     = (*Calendar)(nil)
	_ module.Subscriber  = (*Calendar)(nil)
)

func (c *Calendar) Provision(ctx module.Context) error {
	c.identity, c.publish = ctx.Identity, ctx.Publish
	c.now = ctx.Now
	c.self = ""
	if c.now == nil {
		c.now = time.Now
	}
	if c.identity != nil {
		c.self = c.identity.Pubkey()
	}
	if ctx.Store != nil {
		c.notes = ctx.Store.Notes()
		c.ratings = ctx.Store.Ratings()
		c.reposts = ctx.Store.Reposts()
		if ds, ok := ctx.Store.(repository.DocumentStore); ok {
			c.docs = ds.Documents()
		}
	}
	c.backfill = nil
	if host, err := ctx.Module(relay.HostID); err == nil {
		if h, ok := host.(backfillHost); ok {
			c.backfill = h.Backfill()
		}
	}
	return nil
}

func (c *Calendar) Validate() error {
	if c.identity == nil || c.self == "" {
		return fmt.Errorf("calendar: no identity configured")
	}
	if c.notes == nil {
		return fmt.Errorf("calendar: no store configured")
	}
	if c.publish == nil {
		return fmt.Errorf("calendar: no publisher configured")
	}
	return nil
}

// Event is one latest held event revision plus its distinct latest RSVP tally.
type Event struct {
	ID              string                    `json:"id"`
	Author          string                    `json:"author"`
	D               string                    `json:"d"`
	Coordinate      string                    `json:"coordinate"`
	Title           string                    `json:"title"`
	Summary         string                    `json:"summary"`
	Description     string                    `json:"description"`
	Locations       []string                  `json:"locations"`
	Geohash         string                    `json:"g,omitempty"`
	Start           int64                     `json:"start"`
	End             int64                     `json:"end,omitempty"`
	Tags            []string                  `json:"tags"`
	PlaceTag        string                    `json:"placeTag,omitempty"`
	CreatedAt       int64                     `json:"createdAt"`
	Attending       int                       `json:"attending"`
	Tentative       int                       `json:"tentative"`
	OwnStatus       string                    `json:"ownStatus,omitempty"`
	Media           []network.MediaAttachment `json:"media,omitempty"`
	NumRaters       int                       `json:"numRaters"`
	RepostCount     int                       `json:"repostCount"`
	RepostedBySelf  bool                      `json:"repostedBySelf"`
	FromNetwork     bool                      `json:"fromNetwork,omitempty"`
	FriendAttending bool                      `json:"friendAttending,omitempty"`
	FriendBoosted   bool                      `json:"friendBoosted,omitempty"`
	DistanceMeters  int64                     `json:"distanceMeters,omitempty"`
}

type CreateRequest struct {
	D           string                    `json:"d,omitempty"`
	Title       string                    `json:"title"`
	Summary     string                    `json:"summary,omitempty"`
	Description string                    `json:"description"`
	Media       []network.MediaAttachment `json:"media,omitempty"`
	Location    string                    `json:"location,omitempty"`
	Geohash     string                    `json:"g,omitempty"`
	PlaceTag    string                    `json:"placeTag"`
	Tags        []string                  `json:"tags,omitempty"`
	Start       int64                     `json:"start"`
	End         int64                     `json:"end,omitempty"`
}

type CreateResponse struct {
	Event     Event `json:"event"`
	Published bool  `json:"published"`
}

type GetRequest struct {
	EventID    string `json:"eventId,omitempty"`
	Coordinate string `json:"coordinate,omitempty"`
	AskNetwork bool   `json:"askNetwork,omitempty"`
}

type AgendaRequest struct {
	Since int64 `json:"since,omitempty"`
	Limit int   `json:"limit,omitempty"`
}

type GetResponse struct {
	Event Event `json:"event"`
}

type FeedRequest struct {
	AskNetwork   bool     `json:"askNetwork,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	PlaceTag     string   `json:"placeTag,omitempty"`
	Authors      []string `json:"authors,omitempty"`
	AttendingBy  []string `json:"attendingBy,omitempty"`
	BoostedBy    []string `json:"boostedBy,omitempty"`
	NearGeohash  string   `json:"nearGeohash,omitempty"`
	RadiusMeters int64    `json:"radiusMeters,omitempty"`
	Since        int64    `json:"since,omitempty"`
	Limit        int      `json:"limit,omitempty"`
	Sort         string   `json:"sort,omitempty"`
}

type FeedResponse struct {
	Events []Event `json:"events"`
}

type Attendee struct {
	Pubkey    string `json:"pubkey"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"createdAt"`
}

type AttendeesRequest struct {
	EventID string `json:"eventId"`
}

type AttendeesResponse struct {
	Attendees []Attendee `json:"attendees"`
}

type RSVPRequest struct {
	EventID string `json:"eventId"`
	Status  string `json:"status"`
}

type RSVPResponse struct {
	Event     Event  `json:"event"`
	Status    string `json:"status"`
	Published bool   `json:"published"`
}

type DeleteRequest struct {
	EventID string `json:"eventId"`
}

type DeleteResponse struct {
	Deleted   bool `json:"deleted"`
	NotesGone int  `json:"notesGone"`
	Published bool `json:"published"`
}

func (c *Calendar) Operations() []module.Operation {
	return []module.Operation{
		module.Op("create", c.handleCreate),
		module.Op("get", c.handleGet),
		module.Op("feed", c.handleFeed),
		module.Op("agenda", c.handleAgenda),
		module.Op("attendees", c.handleAttendees),
		module.Op("delete", c.handleDelete),
		module.Op("rsvp", c.handleRSVP),
		module.Op("proximityAlerts", c.handleProximityAlerts),
		module.Op("setProximityAlert", c.handleSetProximityAlert),
		module.Op("deleteProximityAlert", c.handleDeleteProximityAlert),
	}
}

func (c *Calendar) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "calendar-events",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindEvent}}
			},
			Handle: c.ingestEvent,
		},
		{
			Name: "calendar-rsvps",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRSVP}}
			},
			Handle: c.ingestRSVP,
		},
		{
			Name: "calendar-deletions",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{nostr.KindDeletion}}
			},
			Handle: c.ingestDeletion,
		},
	}
}

func (c *Calendar) handleCreate(ctx context.Context, req CreateRequest) (CreateResponse, error) {
	title := strings.TrimSpace(req.Title)
	place := normalizePlaceTag(req.PlaceTag)
	if title == "" || len([]rune(title)) > 200 {
		return CreateResponse{}, fmt.Errorf("calendar: title is required and must be at most 200 characters")
	}
	if place == "" {
		return CreateResponse{}, fmt.Errorf("calendar: placeTag is required")
	}
	if req.Start <= 0 || (req.End != 0 && req.End <= req.Start) {
		return CreateResponse{}, fmt.Errorf("calendar: start is required and end must be later")
	}
	if req.End != 0 && time.Duration(req.End-req.Start)*time.Second > maxEventDuration {
		return CreateResponse{}, fmt.Errorf("calendar: events longer than 31 days are not supported")
	}
	d := strings.TrimSpace(req.D)
	if d == "" {
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			return CreateResponse{}, fmt.Errorf("calendar: generate event identifier: %w", err)
		}
		d = hex.EncodeToString(random[:])
	}
	if len(d) > 80 {
		return CreateResponse{}, fmt.Errorf("calendar: d identifier must be at most 80 characters")
	}

	summary := strings.TrimSpace(req.Summary)
	if summary == "" {
		summary = strings.TrimSpace(req.Description)
	}
	summaryRunes := []rune(summary)
	if len(summaryRunes) > 240 {
		summary = string(summaryRunes[:240])
	}
	tags := nostr.Tags{{"d", d}, {"title", title}, {"start", strconv.FormatInt(req.Start, 10)}}
	if req.End != 0 {
		tags = append(tags, nostr.Tag{"end", strconv.FormatInt(req.End, 10)})
	}
	lastDay := req.Start / 86400
	if req.End != 0 {
		lastDay = (req.End - 1) / 86400
	}
	for day := req.Start / 86400; day <= lastDay; day++ {
		tags = append(tags, nostr.Tag{"D", strconv.FormatInt(day, 10)})
	}
	if summary != "" {
		tags = append(tags, nostr.Tag{"summary", summary})
	}
	if location := strings.TrimSpace(req.Location); location != "" {
		tags = append(tags, nostr.Tag{"location", location})
	}
	if req.Geohash != "" {
		if !network.ValidGeohash(req.Geohash) {
			return CreateResponse{}, fmt.Errorf("calendar: invalid geohash")
		}
		tags = append(tags, nostr.Tag{"g", req.Geohash})
	}
	seenTags := map[string]bool{}
	for _, candidate := range append([]string{place}, req.Tags...) {
		tag := normalizePlaceTag(candidate)
		if tag == "" || seenTags[tag] {
			continue
		}
		seenTags[tag] = true
		tags = append(tags, nostr.Tag{"t", tag})
	}
	for _, m := range req.Media {
		tags = append(tags, network.MediaToImetaTag(m))
	}
	createdAt := nostr.Now()
	if existing, err := c.latestEvents(ctx); err == nil {
		coordinate := fmt.Sprintf("%d:%s:%s", KindEvent, c.self, d)
		if prior, ok := existing[coordinate]; ok && nostr.Timestamp(prior.CreatedAt+1) > createdAt {
			createdAt = nostr.Timestamp(prior.CreatedAt + 1)
		}
	}
	evt := nostr.Event{
		PubKey: c.self, Kind: KindEvent, Content: strings.TrimSpace(req.Description),
		CreatedAt: createdAt, Tags: tags,
	}
	if err := c.identity.Sign(&evt); err != nil {
		return CreateResponse{}, fmt.Errorf("calendar: sign event: %w", err)
	}
	if err := c.notes.Save(ctx, network.NoteFromEvent(evt)); err != nil {
		return CreateResponse{}, fmt.Errorf("calendar: save event: %w", err)
	}
	event, ok := eventFromNote(network.NoteFromEvent(evt))
	if !ok {
		return CreateResponse{}, fmt.Errorf("calendar: created event did not parse")
	}
	published := true
	if err := c.publish.Publish(ctx, evt); err != nil {
		published = false
	}
	return CreateResponse{Event: event, Published: published}, nil
}

func (c *Calendar) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	if req.AskNetwork && req.Coordinate != "" && c.backfill != nil {
		c.backfill.RequestCoordinate(req.Coordinate, 1)
	}
	events, err := c.latestEvents(ctx)
	if err != nil {
		return GetResponse{}, err
	}
	for _, event := range events {
		if (req.EventID != "" && event.ID == req.EventID) ||
			(req.Coordinate != "" && event.Coordinate == req.Coordinate) {
			rsvps, err := c.latestRSVPs(ctx)
			if err != nil {
				return GetResponse{}, err
			}
			decorateEvent(&event, rsvps, c.self)
			engaged := []Event{event}
			if err := c.decorateEngagement(ctx, engaged); err != nil {
				return GetResponse{}, err
			}
			return GetResponse{Event: engaged[0]}, nil
		}
	}
	return GetResponse{}, fmt.Errorf("calendar: event %q not found", req.EventID)
}

func (c *Calendar) handleFeed(ctx context.Context, req FeedRequest) (FeedResponse, error) {
	place := normalizePlaceTag(req.PlaceTag)
	wantedTags := make([]string, 0, len(req.Tags))
	seenTags := make(map[string]struct{}, len(req.Tags))
	for _, candidate := range req.Tags {
		tag := normalizePlaceTag(candidate)
		if tag == "" {
			continue
		}
		if _, duplicate := seenTags[tag]; duplicate {
			continue
		}
		seenTags[tag] = struct{}{}
		wantedTags = append(wantedTags, tag)
	}
	if req.AskNetwork && c.backfill != nil {
		switch {
		case len(wantedTags) > 0:
			c.backfill.RequestTagSearch(wantedTags, KindEvent, req.Limit)
		case place != "":
			c.backfill.RequestTagSearch([]string{place}, KindEvent, req.Limit)
		default:
			c.backfill.RequestKind(KindEvent, req.Limit)
		}
	}
	events, err := c.latestEvents(ctx)
	if err != nil {
		return FeedResponse{}, err
	}
	rsvps, err := c.latestRSVPs(ctx)
	if err != nil {
		return FeedResponse{}, err
	}
	since := req.Since
	if since == 0 {
		since = time.Now().Unix()
	}
	var near *geoPoint
	if req.NearGeohash != "" {
		point, err := decodeGeohash(req.NearGeohash)
		if err != nil {
			return FeedResponse{}, fmt.Errorf("calendar: invalid proximity geohash: %w", err)
		}
		near = &point
		if req.RadiusMeters <= 0 {
			req.RadiusMeters = 25000
		}
	}
	boosted, err := c.boostedEventIDs(ctx, req.BoostedBy)
	if err != nil {
		return FeedResponse{}, err
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	out := make([]Event, 0, len(events))
	for _, event := range events {
		if event.End != 0 {
			if event.End < since {
				continue
			}
		} else if event.Start < since {
			continue
		}
		if place != "" && !hasPlaceTag(event.Tags, place) {
			continue
		}
		if near != nil {
			if event.Geohash == "" {
				continue
			}
			distance, err := distanceMeters(*near, event.Geohash)
			if err != nil || distance > float64(req.RadiusMeters) {
				continue
			}
			event.DistanceMeters = int64(distance + 0.5)
		}
		decorateEvent(&event, rsvps, c.self)
		event.FromNetwork = pubkeyIn(req.Authors, event.Author)
		event.FriendAttending = len(req.AttendingBy) > 0 && eventAttendedBy(event, rsvps, req.AttendingBy)
		event.FriendBoosted = boosted[event.ID]
		tagMatch := false
		for _, tag := range wantedTags {
			if hasPlaceTag(event.Tags, tag) {
				tagMatch = true
				break
			}
		}
		if len(req.Authors) > 0 || len(req.AttendingBy) > 0 || len(req.BoostedBy) > 0 || len(wantedTags) > 0 {
			if !event.FromNetwork && !event.FriendAttending && !event.FriendBoosted && !tagMatch {
				continue
			}
		}
		out = append(out, event)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if near != nil && out[i].DistanceMeters != out[j].DistanceMeters {
			return out[i].DistanceMeters < out[j].DistanceMeters
		}
		if req.Sort != "soon" {
			if out[i].Attending != out[j].Attending {
				return out[i].Attending > out[j].Attending
			}
			if out[i].Tentative != out[j].Tentative {
				return out[i].Tentative > out[j].Tentative
			}
		}
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	if err := c.decorateEngagement(ctx, out); err != nil {
		return FeedResponse{}, err
	}
	return FeedResponse{Events: out}, nil
}

func (c *Calendar) handleAgenda(ctx context.Context, req AgendaRequest) (FeedResponse, error) {
	events, err := c.latestEvents(ctx)
	if err != nil {
		return FeedResponse{}, err
	}
	rsvps, err := c.latestRSVPs(ctx)
	if err != nil {
		return FeedResponse{}, err
	}
	since := req.Since
	if since == 0 {
		since = time.Now().Unix()
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	out := make([]Event, 0, len(events))
	for _, event := range events {
		if event.End != 0 {
			if event.End < since {
				continue
			}
		} else if event.Start < since {
			continue
		}
		decorateEvent(&event, rsvps, c.self)
		if event.Author != c.self && event.OwnStatus != StatusAccepted && event.OwnStatus != StatusTentative {
			continue
		}
		out = append(out, event)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	if err := c.decorateEngagement(ctx, out); err != nil {
		return FeedResponse{}, err
	}
	return FeedResponse{Events: out}, nil
}

func (c *Calendar) handleAttendees(ctx context.Context, req AttendeesRequest) (AttendeesResponse, error) {
	events, err := c.latestEvents(ctx)
	if err != nil {
		return AttendeesResponse{}, err
	}
	var target Event
	found := false
	for _, event := range events {
		if event.ID == req.EventID {
			target, found = event, true
			break
		}
	}
	if !found {
		return AttendeesResponse{}, fmt.Errorf("calendar: event %q not found", req.EventID)
	}
	rsvps, err := c.latestRSVPs(ctx)
	if err != nil {
		return AttendeesResponse{}, err
	}
	out := make([]Attendee, 0)
	for _, rsvp := range rsvps {
		if rsvp.Coordinate != target.Coordinate || rsvp.Status == StatusDeclined {
			continue
		}
		out = append(out, Attendee{Pubkey: rsvp.Author, Status: rsvp.Status, CreatedAt: rsvp.CreatedAt})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status == StatusAccepted
		}
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].Pubkey < out[j].Pubkey
	})
	return AttendeesResponse{Attendees: out}, nil
}

func (c *Calendar) handleDelete(ctx context.Context, req DeleteRequest) (DeleteResponse, error) {
	events, err := c.latestEvents(ctx)
	if err != nil {
		return DeleteResponse{}, err
	}
	var target Event
	found := false
	for _, event := range events {
		if event.ID == req.EventID {
			target, found = event, true
			break
		}
	}
	if !found {
		return DeleteResponse{}, fmt.Errorf("calendar: event %q not found", req.EventID)
	}
	if target.Author != c.self {
		return DeleteResponse{}, fmt.Errorf("calendar: cannot delete an event authored by someone else")
	}
	evt := nostr.Event{
		PubKey: c.self, Kind: nostr.KindDeletion, CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"a", target.Coordinate}, {"e", target.ID}},
	}
	if err := c.identity.Sign(&evt); err != nil {
		return DeleteResponse{}, fmt.Errorf("calendar: sign deletion: %w", err)
	}
	gone, err := c.deleteCoordinate(ctx, target.Coordinate, c.self)
	if err != nil {
		return DeleteResponse{}, err
	}
	published := true
	if err := c.publish.Publish(ctx, evt); err != nil {
		published = false
	}
	return DeleteResponse{Deleted: true, NotesGone: gone, Published: published}, nil
}

func (c *Calendar) ingestDeletion(ctx module.Context, evt *nostr.Event) error {
	count := 0
	for _, tag := range evt.Tags {
		if len(tag) < 2 || (tag[0] != "a" && tag[0] != "e") {
			continue
		}
		count++
		if count > 256 {
			break
		}
		if tag[0] == "a" {
			if _, err := c.deleteCoordinate(ctx, tag[1], evt.PubKey); err != nil {
				return err
			}
			continue
		}
		note, err := ctx.Store.Notes().Get(ctx, tag[1])
		if err != nil {
			continue
		}
		event, ok := eventFromNote(note)
		if !ok || event.Author != evt.PubKey {
			continue
		}
		if _, err := c.deleteCoordinate(ctx, event.Coordinate, evt.PubKey); err != nil {
			return err
		}
	}
	return nil
}

func (c *Calendar) deleteCoordinate(ctx context.Context, coordinate, author string) (int, error) {
	notes, err := c.notes.ListByKind(ctx, KindEvent)
	if err != nil {
		return 0, fmt.Errorf("calendar: list deletion candidates: %w", err)
	}
	gone := 0
	for _, note := range notes {
		event, ok := eventFromNote(note)
		if !ok || event.Coordinate != coordinate || event.Author != author {
			continue
		}
		n, err := c.notes.DeleteForAuthor(ctx, note.ID, author)
		if err != nil {
			return gone, fmt.Errorf("calendar: delete event revision: %w", err)
		}
		gone += n
	}
	return gone, nil
}

func (c *Calendar) handleRSVP(ctx context.Context, req RSVPRequest) (RSVPResponse, error) {
	if !validStatus(req.Status) {
		return RSVPResponse{}, fmt.Errorf("calendar: status must be accepted, tentative, or declined")
	}
	events, err := c.latestEvents(ctx)
	if err != nil {
		return RSVPResponse{}, err
	}
	var target Event
	found := false
	for _, event := range events {
		if event.ID == req.EventID {
			target, found = event, true
			break
		}
	}
	if !found {
		return RSVPResponse{}, fmt.Errorf("calendar: event %q not found", req.EventID)
	}
	digest := sha256.Sum256([]byte("calendar-rsvp\x00" + target.Coordinate))
	d := hex.EncodeToString(digest[:16])
	createdAt := nostr.Now()
	existing, err := c.latestRSVPs(ctx)
	if err != nil {
		return RSVPResponse{}, err
	}
	if prior, ok := existing[c.self+"\x00"+target.Coordinate]; ok && nostr.Timestamp(prior.CreatedAt+1) > createdAt {
		createdAt = nostr.Timestamp(prior.CreatedAt + 1)
	}
	evt := nostr.Event{
		PubKey: c.self, Kind: KindRSVP, CreatedAt: createdAt,
		Tags: nostr.Tags{
			{"a", target.Coordinate}, {"e", target.ID}, {"d", d},
			{"status", req.Status}, {"p", target.Author},
		},
	}
	if err := c.identity.Sign(&evt); err != nil {
		return RSVPResponse{}, fmt.Errorf("calendar: sign RSVP: %w", err)
	}
	if err := c.notes.Save(ctx, network.NoteFromEvent(evt)); err != nil {
		return RSVPResponse{}, fmt.Errorf("calendar: save RSVP: %w", err)
	}
	published := true
	if err := c.publish.Publish(ctx, evt); err != nil {
		published = false
	}
	rsvps, err := c.latestRSVPs(ctx)
	if err != nil {
		return RSVPResponse{}, err
	}
	decorateEvent(&target, rsvps, c.self)
	return RSVPResponse{Event: target, Status: req.Status, Published: published}, nil
}

func (c *Calendar) ingestRSVP(ctx module.Context, evt *nostr.Event) error {
	_, priorErr := ctx.Store.Notes().Get(ctx, evt.ID)
	firstIngest := errors.Is(priorErr, repository.ErrNotFound)
	if err := ctx.Store.Notes().Save(ctx, network.NoteFromEvent(*evt)); err != nil {
		return err
	}
	if !firstIngest || ctx.Notify == nil {
		return nil
	}
	var targetID, author, status string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			targetID = tag[1]
		case "p":
			author = tag[1]
		case "status":
			status = tag[1]
		}
	}
	if author == "" || author == evt.PubKey || !validStatus(status) {
		return nil
	}
	title := ""
	if targetID != "" {
		if note, err := ctx.Store.Notes().Get(ctx, targetID); err == nil {
			if event, ok := eventFromNote(note); ok {
				title = event.Title
			}
		}
	}
	if err := ctx.Notify.Notify(ctx, module.Notification{
		Type: "calendar.rsvp",
		For:  author,
		Payload: struct {
			EventID string `json:"eventId"`
			Title   string `json:"title"`
			By      string `json:"by"`
			Status  string `json:"status"`
		}{EventID: targetID, Title: title, By: evt.PubKey, Status: status},
	}); err != nil {
		return fmt.Errorf("calendar: notify RSVP: %w", err)
	}
	return nil
}

func (c *Calendar) latestEvents(ctx context.Context) (map[string]Event, error) {
	notes, err := c.notes.ListByKind(ctx, KindEvent)
	if err != nil {
		return nil, fmt.Errorf("calendar: list events: %w", err)
	}
	out := map[string]Event{}
	for _, note := range notes {
		event, ok := eventFromNote(note)
		if !ok {
			continue
		}
		prior, exists := out[event.Coordinate]
		if !exists || event.CreatedAt > prior.CreatedAt || (event.CreatedAt == prior.CreatedAt && event.ID > prior.ID) {
			out[event.Coordinate] = event
		}
	}
	return out, nil
}

type rsvpRecord struct {
	ID         string
	Coordinate string
	Author     string
	Status     string
	CreatedAt  int64
}

func (c *Calendar) latestRSVPs(ctx context.Context) (map[string]rsvpRecord, error) {
	notes, err := c.notes.ListByKind(ctx, KindRSVP)
	if err != nil {
		return nil, fmt.Errorf("calendar: list RSVPs: %w", err)
	}
	out := map[string]rsvpRecord{}
	for _, note := range notes {
		record, ok := rsvpFromNote(note)
		if !ok {
			continue
		}
		key := record.Author + "\x00" + record.Coordinate
		prior, exists := out[key]
		if !exists || record.CreatedAt > prior.CreatedAt || (record.CreatedAt == prior.CreatedAt && record.ID > prior.ID) {
			out[key] = record
		}
	}
	return out, nil
}

func eventAttendedBy(event Event, rsvps map[string]rsvpRecord, authors []string) bool {
	wanted := make(map[string]bool, len(authors))
	for _, author := range authors {
		wanted[author] = true
	}
	for _, rsvp := range rsvps {
		if rsvp.Coordinate == event.Coordinate && wanted[rsvp.Author] &&
			(rsvp.Status == StatusAccepted || rsvp.Status == StatusTentative) {
			return true
		}
	}
	return false
}

func decorateEvent(event *Event, rsvps map[string]rsvpRecord, self string) {
	event.Attending, event.Tentative = 0, 0
	event.OwnStatus = ""
	for _, rsvp := range rsvps {
		if rsvp.Coordinate != event.Coordinate {
			continue
		}
		switch rsvp.Status {
		case StatusAccepted:
			event.Attending++
		case StatusTentative:
			event.Tentative++
		}
		if rsvp.Author == self {
			event.OwnStatus = rsvp.Status
		}
	}
}

func (c *Calendar) boostedEventIDs(ctx context.Context, authors []string) (map[string]bool, error) {
	out := map[string]bool{}
	if c.reposts == nil {
		return out, nil
	}
	for _, author := range authors {
		rows, err := c.reposts.ListByReposter(ctx, author, 100)
		if err != nil {
			return nil, fmt.Errorf("calendar: list boosts by %q: %w", author, err)
		}
		for _, row := range rows {
			out[row.PostID] = true
		}
	}
	return out, nil
}

func (c *Calendar) decorateEngagement(ctx context.Context, events []Event) error {
	if len(events) == 0 || c.ratings == nil || c.reposts == nil {
		return nil
	}
	ids := make([]string, len(events))
	for i, event := range events {
		ids[i] = event.ID
	}
	ratings, err := c.ratings.SummaryForPosts(ctx, ids)
	if err != nil {
		return fmt.Errorf("calendar: rating summaries: %w", err)
	}
	reposts, err := c.reposts.CountForPosts(ctx, ids)
	if err != nil {
		return fmt.Errorf("calendar: repost counts: %w", err)
	}
	own, err := c.reposts.RepostedBy(ctx, ids, c.self)
	if err != nil {
		return fmt.Errorf("calendar: own reposts: %w", err)
	}
	for i := range events {
		events[i].NumRaters = ratings[events[i].ID].NumRaters
		events[i].RepostCount = reposts[events[i].ID]
		events[i].RepostedBySelf = own[events[i].ID]
	}
	return nil
}

func eventFromNote(note network.Note) (Event, bool) {
	var evt nostr.Event
	if len(note.Raw) == 0 || json.Unmarshal(note.Raw, &evt) != nil || evt.Kind != KindEvent {
		return Event{}, false
	}
	var title, d, summary, geohash, placeTag string
	var start, end int64
	locations := []string{}
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "d":
			d = tag[1]
		case "title":
			title = tag[1]
		case "summary":
			summary = tag[1]
		case "start":
			start, _ = strconv.ParseInt(tag[1], 10, 64)
		case "end":
			end, _ = strconv.ParseInt(tag[1], 10, 64)
		case "location":
			if strings.TrimSpace(tag[1]) != "" {
				locations = append(locations, tag[1])
			}
		case "g":
			geohash = tag[1]
		case "t":
			if placeTag == "" {
				placeTag = tag[1]
			}
		}
	}
	if title == "" || d == "" || start <= 0 {
		return Event{}, false
	}
	return Event{
		ID: evt.ID, Author: evt.PubKey, D: d,
		Coordinate: fmt.Sprintf("%d:%s:%s", KindEvent, evt.PubKey, d),
		Title:      title, Summary: summary, Description: evt.Content,
		Locations: locations, Geohash: geohash, Start: start, End: end, Tags: append([]string(nil), note.Tags...),
		PlaceTag: placeTag, CreatedAt: int64(evt.CreatedAt), Media: note.Media,
	}, true
}

func rsvpFromNote(note network.Note) (rsvpRecord, bool) {
	var evt nostr.Event
	if len(note.Raw) == 0 || json.Unmarshal(note.Raw, &evt) != nil || evt.Kind != KindRSVP {
		return rsvpRecord{}, false
	}
	var coordinate, status, d string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "a":
			coordinate = tag[1]
		case "status":
			status = tag[1]
		case "d":
			d = tag[1]
		}
	}
	if coordinate == "" || d == "" || !validStatus(status) {
		return rsvpRecord{}, false
	}
	return rsvpRecord{ID: evt.ID, Coordinate: coordinate, Author: evt.PubKey, Status: status, CreatedAt: int64(evt.CreatedAt)}, true
}

func normalizePlaceTag(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), "-"))
}

func hasPlaceTag(tags []string, place string) bool {
	for _, tag := range tags {
		if normalizePlaceTag(tag) == place {
			return true
		}
	}
	return false
}

func validStatus(status string) bool {
	return status == StatusAccepted || status == StatusTentative || status == StatusDeclined
}
