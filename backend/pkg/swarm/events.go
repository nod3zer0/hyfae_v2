package swarm

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

const (
	KindNIP94FileMetadata   = 1063
	KindSeederAnnouncement  = 20094
	KindVolunteerOffer      = 20095
	KindUploadRequest       = 20096
	KindUploadAccept        = 20097
	KindPeerAddress         = 10094
	KindSeedingReport       = 30094

	SeederAnnounceTTL       = 5 * time.Minute
	PeerAddressTTL          = 1 * time.Hour
	PeerAddressInterval     = 30 * time.Minute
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

// SeederAnnouncement represents a parsed Kind 20094 ephemeral event.
type SeederAnnouncement struct {
	SHA256      string
	CID         string
	PeerID      string
	Multiaddr   string
	HTTPGateway string
	ExpiresAt   int64
	AuthorPub   string
}

// BuildSeederAnnouncement creates a Kind 20094 ephemeral event.
func BuildSeederAnnouncement(a SeederAnnouncement) nostr.Event {
	expiration := time.Now().Add(SeederAnnounceTTL).Unix()
	if a.ExpiresAt > 0 {
		expiration = a.ExpiresAt
	}

	tags := nostr.Tags{
		{"x", a.SHA256},
		{"expiration", strconv.FormatInt(expiration, 10)},
	}
	if a.CID != "" {
		tags = append(tags, nostr.Tag{"cid", a.CID})
	}
	if a.PeerID != "" {
		tags = append(tags, nostr.Tag{"peer_id", a.PeerID})
	}
	if a.Multiaddr != "" {
		tags = append(tags, nostr.Tag{"multiaddr", a.Multiaddr})
	}
	if a.HTTPGateway != "" {
		tags = append(tags, nostr.Tag{"http_gateway", a.HTTPGateway})
	}

	return nostr.Event{
		Kind:      KindSeederAnnouncement,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
}

// ParseSeederAnnouncement extracts seeder info from a Kind 20094 event.
func ParseSeederAnnouncement(ev *nostr.Event) (*SeederAnnouncement, error) {
	if ev.Kind != KindSeederAnnouncement {
		return nil, fmt.Errorf("expected kind %d, got %d", KindSeederAnnouncement, ev.Kind)
	}

	a := &SeederAnnouncement{AuthorPub: ev.PubKey}

	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "x":
			a.SHA256 = tag[1]
		case "cid":
			a.CID = tag[1]
		case "peer_id":
			a.PeerID = tag[1]
		case "multiaddr":
			a.Multiaddr = tag[1]
		case "http_gateway":
			a.HTTPGateway = tag[1]
		case "expiration":
			a.ExpiresAt, _ = strconv.ParseInt(tag[1], 10, 64)
		}
	}

	if a.SHA256 == "" {
		return nil, fmt.Errorf("seeder announcement missing x (sha256) tag")
	}

	return a, nil
}

// PeerAddress represents a parsed Kind 10094 replaceable event.
// Advertises a node's network addresses so friends can connect.
type PeerAddress struct {
	PeerID      string
	Multiaddrs  []string
	HTTPGateway string
	YggAddr     string
	ExpiresAt   int64
	AuthorPub   string
}

// BuildPeerAddress creates a Kind 10094 replaceable event advertising network addresses.
func BuildPeerAddress(p PeerAddress) nostr.Event {
	expiration := time.Now().Add(PeerAddressTTL).Unix()
	if p.ExpiresAt > 0 {
		expiration = p.ExpiresAt
	}

	tags := nostr.Tags{
		{"expiration", strconv.FormatInt(expiration, 10)},
	}
	if p.PeerID != "" {
		tags = append(tags, nostr.Tag{"peer_id", p.PeerID})
	}
	for _, ma := range p.Multiaddrs {
		tags = append(tags, nostr.Tag{"multiaddr", ma})
	}
	if p.HTTPGateway != "" {
		tags = append(tags, nostr.Tag{"http_gateway", p.HTTPGateway})
	}
	if p.YggAddr != "" {
		tags = append(tags, nostr.Tag{"ygg", p.YggAddr})
	}

	return nostr.Event{
		Kind:      KindPeerAddress,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
}

// ParsePeerAddress extracts network addresses from a Kind 10094 event.
func ParsePeerAddress(ev *nostr.Event) (*PeerAddress, error) {
	if ev.Kind != KindPeerAddress {
		return nil, fmt.Errorf("expected kind %d, got %d", KindPeerAddress, ev.Kind)
	}

	p := &PeerAddress{AuthorPub: ev.PubKey}
	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "peer_id":
			p.PeerID = tag[1]
		case "multiaddr":
			p.Multiaddrs = append(p.Multiaddrs, tag[1])
		case "http_gateway":
			p.HTTPGateway = tag[1]
		case "ygg":
			p.YggAddr = tag[1]
		case "expiration":
			p.ExpiresAt, _ = strconv.ParseInt(tag[1], 10, 64)
		}
	}
	return p, nil
}

// PeerAttestation represents a parsed Kind 30094 peer attestation.
// "I (attester) received X bytes / Y blocks from pubkey Z (subject)."
type PeerAttestation struct {
	SubjectPub     string
	BytesReceived  int64
	BlocksReceived int64
	AttesterPub    string
	EventID        string
}

// BuildPeerAttestation creates a Kind 30094 parameterized replaceable event.
// The d-tag includes the subject pubkey so each attester can have one attestation per subject.
func BuildPeerAttestation(a PeerAttestation) nostr.Event {
	return nostr.Event{
		Kind:      KindSeedingReport,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"d", "peer-attestation:" + a.SubjectPub},
			{"p", a.SubjectPub},
			{"bytes_received", strconv.FormatInt(a.BytesReceived, 10)},
			{"blocks_received", strconv.FormatInt(a.BlocksReceived, 10)},
		},
	}
}

// ParsePeerAttestation extracts attestation data from a Kind 30094 event.
func ParsePeerAttestation(ev *nostr.Event) (*PeerAttestation, error) {
	if ev.Kind != KindSeedingReport {
		return nil, fmt.Errorf("expected kind %d, got %d", KindSeedingReport, ev.Kind)
	}

	a := &PeerAttestation{
		AttesterPub: ev.PubKey,
		EventID:     ev.ID,
	}

	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "p":
			a.SubjectPub = tag[1]
		case "bytes_received":
			a.BytesReceived, _ = strconv.ParseInt(tag[1], 10, 64)
		case "blocks_received":
			a.BlocksReceived, _ = strconv.ParseInt(tag[1], 10, 64)
		}
	}

	if a.SubjectPub == "" {
		return nil, fmt.Errorf("peer attestation missing p (subject pubkey) tag")
	}

	return a, nil
}

// VolunteerOffer represents a parsed Kind 20095 ephemeral event.
// A desktop/server node announces it can accept uploads from mobile nodes.
type VolunteerOffer struct {
	PeerID       string
	HTTPGateway  string
	MaxFileSize  int64
	AcceptedMIME string // comma-separated MIME types, or "*" for all
	ExpiresAt    int64
	AuthorPub    string
}

func BuildVolunteerOffer(v VolunteerOffer) nostr.Event {
	expiration := time.Now().Add(SeederAnnounceTTL).Unix()
	if v.ExpiresAt > 0 {
		expiration = v.ExpiresAt
	}

	tags := nostr.Tags{
		{"expiration", strconv.FormatInt(expiration, 10)},
	}
	if v.PeerID != "" {
		tags = append(tags, nostr.Tag{"peer_id", v.PeerID})
	}
	if v.HTTPGateway != "" {
		tags = append(tags, nostr.Tag{"http_gateway", v.HTTPGateway})
	}
	if v.MaxFileSize > 0 {
		tags = append(tags, nostr.Tag{"max_file_size", strconv.FormatInt(v.MaxFileSize, 10)})
	}
	if v.AcceptedMIME != "" {
		tags = append(tags, nostr.Tag{"accepted_mime", v.AcceptedMIME})
	}

	return nostr.Event{
		Kind:      KindVolunteerOffer,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
}

func ParseVolunteerOffer(ev *nostr.Event) (*VolunteerOffer, error) {
	if ev.Kind != KindVolunteerOffer {
		return nil, fmt.Errorf("expected kind %d, got %d", KindVolunteerOffer, ev.Kind)
	}

	v := &VolunteerOffer{AuthorPub: ev.PubKey}
	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "peer_id":
			v.PeerID = tag[1]
		case "http_gateway":
			v.HTTPGateway = tag[1]
		case "max_file_size":
			v.MaxFileSize, _ = strconv.ParseInt(tag[1], 10, 64)
		case "accepted_mime":
			v.AcceptedMIME = tag[1]
		case "expiration":
			v.ExpiresAt, _ = strconv.ParseInt(tag[1], 10, 64)
		}
	}
	return v, nil
}

// UploadRequest represents a parsed Kind 20096 ephemeral event.
// A mobile node requests a volunteer to accept an upload.
type UploadRequest struct {
	SHA256   string
	FileSize int64
	MimeType string
	UploadID string
	// p-tag targets a specific volunteer pubkey
	TargetPub string
	AuthorPub string
}

func BuildUploadRequest(u UploadRequest) nostr.Event {
	tags := nostr.Tags{
		{"x", u.SHA256},
		{"size", strconv.FormatInt(u.FileSize, 10)},
		{"m", u.MimeType},
		{"upload_id", u.UploadID},
	}
	if u.TargetPub != "" {
		tags = append(tags, nostr.Tag{"p", u.TargetPub})
	}

	return nostr.Event{
		Kind:      KindUploadRequest,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
}

func ParseUploadRequest(ev *nostr.Event) (*UploadRequest, error) {
	if ev.Kind != KindUploadRequest {
		return nil, fmt.Errorf("expected kind %d, got %d", KindUploadRequest, ev.Kind)
	}

	u := &UploadRequest{AuthorPub: ev.PubKey}
	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "x":
			u.SHA256 = tag[1]
		case "size":
			u.FileSize, _ = strconv.ParseInt(tag[1], 10, 64)
		case "m":
			u.MimeType = tag[1]
		case "upload_id":
			u.UploadID = tag[1]
		case "p":
			u.TargetPub = tag[1]
		}
	}
	if u.SHA256 == "" {
		return nil, fmt.Errorf("upload request missing x (sha256) tag")
	}
	return u, nil
}

// UploadAccept represents a parsed Kind 20097 ephemeral event.
// A volunteer accepts an upload request, providing URL and token.
type UploadAccept struct {
	UploadID    string
	UploadURL   string
	UploadToken string
	TargetPub   string
	AuthorPub   string
}

func BuildUploadAccept(a UploadAccept) nostr.Event {
	tags := nostr.Tags{
		{"upload_id", a.UploadID},
		{"upload_url", a.UploadURL},
		{"upload_token", a.UploadToken},
	}
	if a.TargetPub != "" {
		tags = append(tags, nostr.Tag{"p", a.TargetPub})
	}

	return nostr.Event{
		Kind:      KindUploadAccept,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
}

func ParseUploadAccept(ev *nostr.Event) (*UploadAccept, error) {
	if ev.Kind != KindUploadAccept {
		return nil, fmt.Errorf("expected kind %d, got %d", KindUploadAccept, ev.Kind)
	}

	a := &UploadAccept{AuthorPub: ev.PubKey}
	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "upload_id":
			a.UploadID = tag[1]
		case "upload_url":
			a.UploadURL = tag[1]
		case "upload_token":
			a.UploadToken = tag[1]
		case "p":
			a.TargetPub = tag[1]
		}
	}
	if a.UploadID == "" {
		return nil, fmt.Errorf("upload accept missing upload_id tag")
	}
	return a, nil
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
