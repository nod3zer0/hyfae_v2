package network

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// KindWatermark is the publication watermark (main-functions ticket 06):
// an author-published, parameterized-replaceable event whose (kind,
// pubkey, d-tag) address pins it to one ISO week, carrying per-kind
// counts of everything the author published that week. Followers
// compare the counts against what they have actually seen since Monday
// UTC and gap-fill the difference via a wantlist — the detection half
// of "did my author's posts reach me".
//
// 30006 joins the NIP-33 parameterized-replaceable range the community
// note (30005, retired — ticket 11) used to occupy; see ADR 0023's
// registry for the row.
const KindWatermark = 30006

// Watermark is the payload of a kind-30006 event: how many notes of
// each kind the author published in the week named by Week.
type Watermark struct {
	// From is the author, stamped from the note's signer on parse —
	// never read from the payload (the same From invariant every
	// coordination event applies).
	From string `json:"from"`
	// Week is the ISO-week tag ("2026-W41") the event's d-tag also
	// carries; the payload copy lets a parser key the counts without
	// re-reading the note's tags.
	Week string `json:"week"`
	// Counts maps a wire kind to how many events of that kind the author
	// published during Week. Per-kind — not one total — so a burst of
	// one kind cannot mask a gap in another (the ticket's own
	// anti-haywire measure); the map covers every kind this client
	// generates, growth be handled later if it ever matters.
	Counts map[string]int `json:"counts"`
}

// ISOWeekTag returns the ISO-week tag ("2026-W41") for t, computed in
// UTC: the watermark's weekly window resets each Monday 00:00 UTC, so
// author and follower independently derive the same week address from
// their own clocks without exchanging it.
func ISOWeekTag(t time.Time) string {
	y, w := t.UTC().ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

// WeekStart returns the Monday 00:00 UTC that begins t's ISO week — the
// lower bound a follower's "seen since Monday" count uses.
func WeekStart(t time.Time) time.Time {
	t = t.UTC()
	// ISO weeks start Monday; Sunday is the only weekday that moves
	// forward rather than back when we truncate to the week's Monday.
	offset := (int(t.Weekday()) + 6) % 7 // Monday=0 ... Sunday=6
	day := t.AddDate(0, 0, -offset)
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
}

// toNote encodes the watermark as an unsigned Note with the ISO-week
// d-tag set — the parameterized-replaceable address. Test-only: the
// production publish path is SignedNote, whose re-marshal keeps Raw
// verifiable; unsigned notes exist so round-trip and parse-rejection
// tests can build the wire shape without a signer.
func (w Watermark) toNote(author social.Contact) Note {
	w.From = author.Node.Pubkey
	body, _ := json.Marshal(w)
	return Note{
		Author:    author,
		Kind:      KindWatermark,
		Content:   string(body),
		DTag:      w.Week,
		Timestamp: time.Now(),
	}
}

// SignedNote encodes the watermark and signs it with signer, returning
// the wire-publishable Note whose Raw bytes wssConn.Publish requires —
// the same sign-then-Raw shape the post module's create path uses.
// Signed events are re-marshaled into Raw rather than copied from the
// wire; a nostr event's signature is over its structured fields, so
// re-marshaled bytes verify identically (note.go's own Raw contract).
func (w Watermark) SignedNote(signer SignerOfEvents, author social.Contact, at time.Time) (Note, error) {
	if signer == nil {
		return Note{}, fmt.Errorf("network: watermark needs a signer")
	}
	if w.Week == "" {
		return Note{}, fmt.Errorf("network: watermark names no week")
	}
	evt := nostr.Event{
		PubKey:    author.Node.Pubkey,
		Kind:      KindWatermark,
		Content:   string(mustJSON(w)),
		CreatedAt: nostr.Timestamp(at.Unix()),
		Tags:      nostr.Tags{nostr.Tag{"d", w.Week}},
	}
	if err := signer.Sign(&evt); err != nil {
		return Note{}, fmt.Errorf("network: sign watermark: %w", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return Note{}, fmt.Errorf("network: marshal watermark: %w", err)
	}
	return Note{
		ID:        evt.ID,
		Author:    author,
		Kind:      KindWatermark,
		Content:   evt.Content,
		DTag:      w.Week,
		Timestamp: at,
		Raw:       raw,
	}, nil
}

// ParseWatermark decodes a watermark from a note, returning false when
// the note is not one or is malformed (no week named, or no counters at
// all — an empty counters map would make every follower-side comparison
// trivially pass and silently mask gaps). From is taken from the note
// author, never the payload.
func ParseWatermark(note Note) (Watermark, bool) {
	return parseEvent[Watermark](note, KindWatermark, func(w Watermark) bool {
		return w.Week != "" && len(w.Counts) > 0
	})
}

func (w *Watermark) stampFrom(pubkey string) { w.From = pubkey }

// SignerOfEvents is the narrow signing seam the watermark needs: sign a
// nostr event. pkg/v3/identity's Signer satisfies it structurally; the
// interface lives here so the network package keeps its no-identity-
// import rule (the package signs nothing itself — its callers do).
type SignerOfEvents interface {
	Sign(evt *nostr.Event) error
}

// mustJSON marshals v, panicking only on a type the compiler already
// proved marshable (Watermark is maps and strings).
func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
