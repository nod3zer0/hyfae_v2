package swarm

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

const (
	KindNIP94FileMetadata = 1063

	// PeerAddressTTL still gates UpsertPeerAddrFromPost's fallback write
	// (the kind-10094 announcement path that used it directly was retired
	// — relays-as-trackers ticket 13 — but the post-embedded fallback
	// remains).
	PeerAddressTTL = 1 * time.Hour
)

// NIP94Manifest represents a parsed Kind 1063 file metadata event.
type NIP94Manifest struct {
	URL       string
	MimeType  string
	SHA256    string
	Size      int64
	Dim       string
	CID       string
	Blurhash  string
	Fallback  string
	AuthorPub string
	EventID   string
}

// BuildNIP94Event creates a Kind 1063 file metadata event.
func BuildNIP94Event(m NIP94Manifest) nostr.Event {
	tags := nostr.Tags{
		{"url", m.URL},
		{"m", m.MimeType},
		{"x", m.SHA256},
		{"size", strconv.FormatInt(m.Size, 10)},
	}
	if m.Dim != "" {
		tags = append(tags, nostr.Tag{"dim", m.Dim})
	}
	if m.CID != "" {
		tags = append(tags, nostr.Tag{"cid", m.CID})
	}
	if m.Blurhash != "" {
		tags = append(tags, nostr.Tag{"blurhash", m.Blurhash})
	}
	if m.Fallback != "" {
		tags = append(tags, nostr.Tag{"fallback", m.Fallback})
	}

	return nostr.Event{
		Kind:      KindNIP94FileMetadata,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
}

// ParseNIP94Event extracts file metadata from a Kind 1063 event.
func ParseNIP94Event(ev *nostr.Event) (*NIP94Manifest, error) {
	if ev.Kind != KindNIP94FileMetadata {
		return nil, fmt.Errorf("expected kind %d, got %d", KindNIP94FileMetadata, ev.Kind)
	}

	m := &NIP94Manifest{
		AuthorPub: ev.PubKey,
		EventID:   ev.ID,
	}

	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "url":
			m.URL = tag[1]
		case "m":
			m.MimeType = tag[1]
		case "x":
			m.SHA256 = tag[1]
		case "size":
			m.Size, _ = strconv.ParseInt(tag[1], 10, 64)
		case "dim":
			m.Dim = tag[1]
		case "cid":
			m.CID = tag[1]
		case "blurhash":
			m.Blurhash = tag[1]
		case "fallback":
			m.Fallback = tag[1]
		}
	}

	if m.SHA256 == "" && m.URL == "" {
		return nil, fmt.Errorf("NIP-94 event missing both x (sha256) and url tags")
	}

	return m, nil
}

// ParseDim parses a "WxH" dimension string into width and height.
func ParseDim(dim string) (int, int) {
	parts := strings.SplitN(dim, "x", 2)
	if len(parts) != 2 {
		return 0, 0
	}
	w, _ := strconv.Atoi(parts[0])
	h, _ := strconv.Atoi(parts[1])
	return w, h
}
