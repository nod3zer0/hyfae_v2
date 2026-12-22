package network

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// Shared content-kind vocabulary for read paths. The wire wrapper and the
// target it presents are different things: kind 6/16 is attribution for a
// boost, while the target is the post/event a reader should see.
const (
	KindRepost        = 6
	KindGenericRepost = 16
	KindCalendarEvent = 31923
)

// PrimaryContentKinds are target-shaped cards: ordinary posts and calendar
// events. Comments intentionally remain thread-only rather than feed cards.
func PrimaryContentKinds() []int {
	return []int{KindTextNote, KindCalendarEvent}
}

// SearchableContentKinds includes wrappers because their embedded targets are
// indexed and returned, never the wrapper's raw JSON as a separate result.
func SearchableContentKinds() []int {
	return []int{KindTextNote, KindCalendarEvent, KindRepost, KindGenericRepost}
}

func IsPrimaryContentKind(kind int) bool {
	return kind == KindTextNote || kind == KindCalendarEvent
}

func IsRepostKind(kind int) bool {
	return kind == KindRepost || kind == KindGenericRepost
}

func IsSearchableContentKind(kind int) bool {
	return IsPrimaryContentKind(kind) || IsRepostKind(kind)
}

// ContentDetails is the calendar metadata stored in signed tags rather than
// the generic note row's content column. Zero times mean absent.
type ContentDetails struct {
	Title    string
	Location string
	Start    int64
	End      int64
}

// ContentDetailsFromNote decodes calendar tags without duplicating that rule
// across search, feeds, and cohort views.
func ContentDetailsFromNote(note Note) ContentDetails {
	var details ContentDetails
	if note.Kind != KindCalendarEvent || len(note.Raw) == 0 {
		return details
	}
	var event nostr.Event
	if json.Unmarshal(note.Raw, &event) != nil {
		return details
	}
	for _, tag := range event.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "title":
			details.Title = tag[1]
		case "location":
			details.Location = tag[1]
		case "start":
			details.Start, _ = strconv.ParseInt(tag[1], 10, 64)
		case "end":
			details.End, _ = strconv.ParseInt(tag[1], 10, 64)
		}
	}
	return details
}

// ContentView is the target-shaped presentation of a note. RepostID and
// BoostedBy are empty for primary content; BoostedAt is the wrapper's time.
type ContentView struct {
	Note      Note
	Details   ContentDetails
	Resolved  bool
	RepostID  string
	BoostedBy string
	BoostedAt time.Time
}

// ContentFromNote resolves a signed repost wrapper to its embedded target.
// Resolution is deliberately independent of local storage: a self-contained
// NIP-18 wrapper remains searchable/renderable even before the target's own
// event arrives. Invalid wrappers are unresolved, never shown as JSON posts.
func ContentFromNote(note Note) ContentView {
	if !IsRepostKind(note.Kind) {
		return ContentView{Note: note, Details: ContentDetailsFromNote(note), Resolved: true}
	}
	view := ContentView{
		Note: note, RepostID: note.ID, BoostedBy: note.Author.Node.Pubkey,
		BoostedAt: note.Timestamp,
	}
	var wrapper nostr.Event
	if len(note.Raw) == 0 || json.Unmarshal(note.Raw, &wrapper) != nil {
		return view
	}
	var target nostr.Event
	if json.Unmarshal([]byte(wrapper.Content), &target) != nil {
		return view
	}
	if note.Kind == KindRepost && target.Kind != KindTextNote {
		return view
	}
	if note.Kind == KindGenericRepost && target.Kind == KindTextNote {
		return view
	}
	view.Note = NoteFromEvent(target)
	view.Details = ContentDetailsFromNote(view.Note)
	view.Resolved = true
	return view
}

// ContentSearchText is the human-readable target text to index. Calendar
// titles/locations are included alongside descriptions; reposts contribute
// their target's text, not wrapper metadata or escaped JSON.
func ContentSearchText(note Note) string {
	view := ContentFromNote(note)
	if !view.Resolved {
		return ""
	}
	parts := []string{view.Note.Content}
	if view.Details.Title != "" {
		parts = append(parts, view.Details.Title)
	}
	if view.Details.Location != "" {
		parts = append(parts, view.Details.Location)
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}
