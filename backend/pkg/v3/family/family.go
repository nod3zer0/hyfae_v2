// Package family implements independently keyed devices enrolled into one
// social identity's resource family. The social key signs versioned device
// lists; each device signs only its own proof and resource-plane events.
package family

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

const (
	// KindDeviceList is the social master key's replaceable full roster.
	KindDeviceList = 11007
	// KindDeviceProof is a device's signed proof of possession, embedded in
	// that roster rather than accepted as an independent membership claim.
	KindDeviceProof = 21011
)

var (
	ErrStaleList         = errors.New("family: stale device list")
	ErrConflictingDevice = errors.New("family: device is active in another family")
	ErrNotMember         = errors.New("family: device is not an active member")
	ErrNotResourceEvent  = errors.New("family: event kind is not resource-plane traffic")
	ErrAlreadyEnrolled   = errors.New("family: device is already enrolled")
	ErrUnknownDevice     = errors.New("family: unknown device")
)

type proofContent struct {
	V        int    `json:"v"`
	Family   string `json:"family"`
	Device   string `json:"device"`
	DeviceID string `json:"deviceId"`
	Version  uint64 `json:"version"`
}

type listContent struct {
	V       int               `json:"v"`
	Family  string            `json:"family"`
	Version uint64            `json:"version"`
	Devices map[string]Member `json:"devices"`
}

// Member is one roster entry. Revoked stays as historical evidence; it never
// authorizes new service. Proof carries the device key's own signature.
type Member struct {
	DeviceID string      `json:"deviceId"`
	Proof    nostr.Event `json:"proof"`
	Revoked  bool        `json:"revoked,omitempty"`
}

// DeviceList is a validated master-signed roster.
type DeviceList struct {
	Event   nostr.Event
	Family  string
	Version uint64
	Members map[string]Member
}

func (l *DeviceList) cloneMembers() map[string]Member {
	out := make(map[string]Member, len(l.Members))
	for key, member := range l.Members {
		out[key] = member
	}
	return out
}

// Enroll creates the next roster version. A nil current list starts at version
// 1. Re-enrolling an active device is rejected: another key does not create
// another family allowance.
func Enroll(master, device identity.Signer, deviceID string, current *DeviceList, now time.Time) (*DeviceList, error) {
	if master == nil || device == nil || deviceID == "" {
		return nil, fmt.Errorf("family: master, device, and device ID are required")
	}
	if master.Pubkey() == device.Pubkey() {
		return nil, fmt.Errorf("family: device key must be independent of the social key")
	}
	var version uint64 = 1
	if current != nil {
		version = current.Version + 1
	}
	proof, err := NewDeviceProof(master, device, deviceID, version, now)
	if err != nil {
		return nil, err
	}
	return EnrollWithProof(master, proof, current, now)
}

// NewDeviceProof creates the device-signed half of enrollment for transport as
// a JSON event. The social signer never sees the device private key.
func NewDeviceProof(master, device identity.Signer, deviceID string, version uint64, now time.Time) (nostr.Event, error) {
	if master == nil {
		return nostr.Event{}, fmt.Errorf("family: master identity is required")
	}
	return NewDeviceProofForFamily(master.Pubkey(), device, deviceID, version, now)
}

// NewDeviceProofForFamily signs only with the device key; the family ID is a
// public binding, so proof creation never needs the social private key.
func NewDeviceProofForFamily(familyID string, device identity.Signer, deviceID string, version uint64, now time.Time) (nostr.Event, error) {
	if device == nil || deviceID == "" || familyID == "" || version == 0 {
		return nostr.Event{}, fmt.Errorf("family: device, family ID, device ID, and version are required")
	}
	if familyID == device.Pubkey() {
		return nostr.Event{}, fmt.Errorf("family: device key must be independent of the social key")
	}
	proofBody, _ := json.Marshal(proofContent{
		V: 1, Family: familyID, Device: device.Pubkey(), DeviceID: deviceID, Version: version,
	})
	proof := nostr.Event{
		Kind: KindDeviceProof, PubKey: device.Pubkey(), Content: string(proofBody),
		CreatedAt: nostr.Timestamp(now.Unix()),
		Tags:      nostr.Tags{{"family", familyID}, {"family-version", strconv.FormatUint(version, 10)}},
	}
	if err := device.Sign(&proof); err != nil {
		return nostr.Event{}, fmt.Errorf("family: sign device proof: %w", err)
	}
	return proof, nil
}

// EnrollWithProof signs a roster around an already signed device proof. This is
// the air-gapped/QR/file enrollment shape: proof and roster travel independently.
func EnrollWithProof(master identity.Signer, proof nostr.Event, current *DeviceList, now time.Time) (*DeviceList, error) {
	if master == nil {
		return nil, fmt.Errorf("family: master signer is required")
	}
	var version uint64 = 1
	members := map[string]Member{}
	if current != nil {
		version = current.Version + 1
		members = current.cloneMembers()
	}
	var claimed proofContent
	if err := json.Unmarshal([]byte(proof.Content), &claimed); err != nil {
		return nil, fmt.Errorf("family: decode device proof: %w", err)
	}
	if proof.Kind != KindDeviceProof || proof.PubKey != claimed.Device || !proof.CheckID() ||
		claimed.V != 1 || claimed.Family != master.Pubkey() || claimed.DeviceID == "" || claimed.Version != version {
		return nil, fmt.Errorf("family: device proof does not match enrollment")
	}
	valid, err := proof.CheckSignature()
	if err != nil || !valid {
		return nil, fmt.Errorf("family: invalid device proof signature")
	}
	if existing, ok := members[proof.PubKey]; ok && !existing.Revoked {
		return nil, ErrAlreadyEnrolled
	}
	members[proof.PubKey] = Member{DeviceID: claimed.DeviceID, Proof: proof}
	return signList(master, members, version, now)
}

// Revoke marks a device unusable for future family service while preserving its
// membership history. Past verified work remains attributable to the family.
func Revoke(master identity.Signer, current *DeviceList, device string, now time.Time) (*DeviceList, error) {
	if current == nil {
		return nil, ErrUnknownDevice
	}
	member, ok := current.Members[device]
	if !ok || member.Revoked {
		return nil, ErrUnknownDevice
	}
	member.Revoked = true
	members := current.cloneMembers()
	members[device] = member
	return signList(master, members, current.Version+1, now)
}

func signList(master identity.Signer, members map[string]Member, version uint64, now time.Time) (*DeviceList, error) {
	body, err := json.Marshal(listContent{V: 1, Family: master.Pubkey(), Version: version, Devices: members})
	if err != nil {
		return nil, err
	}
	evt := nostr.Event{
		Kind: KindDeviceList, PubKey: master.Pubkey(), Content: string(body),
		CreatedAt: nostr.Timestamp(now.Unix()),
		Tags:      nostr.Tags{{"family", master.Pubkey()}, {"family-version", strconv.FormatUint(version, 10)}},
	}
	if err := master.Sign(&evt); err != nil {
		return nil, fmt.Errorf("family: sign device list: %w", err)
	}
	return ParseDeviceList(evt)
}

// ParseDeviceList verifies the master signature, every embedded device proof,
// and all cross-field bindings before any membership can influence service.
func ParseDeviceList(evt nostr.Event) (*DeviceList, error) {
	if evt.Kind != KindDeviceList || !evt.CheckID() {
		return nil, fmt.Errorf("family: invalid device list kind or id")
	}
	ok, err := evt.CheckSignature()
	if err != nil || !ok {
		return nil, fmt.Errorf("family: invalid device list signature")
	}
	var body listContent
	if err := json.Unmarshal([]byte(evt.Content), &body); err != nil {
		return nil, fmt.Errorf("family: decode device list: %w", err)
	}
	if body.V != 1 || body.Family != evt.PubKey || body.Version == 0 {
		return nil, fmt.Errorf("family: malformed device list")
	}
	if !hasTagValue(evt.Tags, "family", body.Family) ||
		!hasTagValue(evt.Tags, "family-version", strconv.FormatUint(body.Version, 10)) {
		return nil, fmt.Errorf("family: device list tags do not match content")
	}
	list := &DeviceList{Event: evt, Family: body.Family, Version: body.Version, Members: map[string]Member{}}
	for device, member := range body.Devices {
		proof := member.Proof
		if proof.Kind != KindDeviceProof || proof.PubKey != device || !proof.CheckID() {
			return nil, fmt.Errorf("family: malformed proof for %s", device)
		}
		valid, err := proof.CheckSignature()
		if err != nil || !valid {
			return nil, fmt.Errorf("family: invalid device proof for %s", device)
		}
		var claimed proofContent
		if err := json.Unmarshal([]byte(proof.Content), &claimed); err != nil {
			return nil, fmt.Errorf("family: decode device proof: %w", err)
		}
		if claimed.V != 1 || claimed.Family != body.Family || claimed.Device != device ||
			claimed.DeviceID != member.DeviceID || claimed.Version == 0 || claimed.Version > body.Version {
			return nil, fmt.Errorf("family: device proof does not match roster")
		}
		list.Members[device] = member
	}
	return list, nil
}

// Directory tracks the newest list per family and one active family per device.
type Directory struct {
	lists       map[string]*DeviceList
	memberships map[string]string // device -> family
}

func NewDirectory() *Directory {
	return &Directory{lists: map[string]*DeviceList{}, memberships: map[string]string{}}
}

// Apply accepts only a strictly newer roster. Replaying an older list cannot
// restore revoked membership, and a device cannot be active in two families.
func (d *Directory) Apply(evt nostr.Event) (*DeviceList, error) {
	candidate, err := ParseDeviceList(evt)
	if err != nil {
		return nil, err
	}
	if d.lists == nil {
		d.lists = map[string]*DeviceList{}
	}
	if d.memberships == nil {
		d.memberships = map[string]string{}
	}
	if current := d.lists[candidate.Family]; current != nil && candidate.Version <= current.Version {
		return nil, ErrStaleList
	}
	for device, member := range candidate.Members {
		if member.Revoked {
			continue
		}
		if other, ok := d.memberships[device]; ok && other != candidate.Family {
			if d.lists[other] != nil && d.lists[other].Version >= candidate.Version {
				return nil, ErrConflictingDevice
			}
		}
	}
	d.lists[candidate.Family] = candidate
	for device, member := range candidate.Members {
		if member.Revoked {
			if d.memberships[device] == candidate.Family {
				delete(d.memberships, device)
			}
		} else {
			d.memberships[device] = candidate.Family
		}
	}
	return candidate, nil
}

// ActiveMember reports current enrollment without treating a family tag as
// evidence. It is the availability node's boot admission check.
func (d *Directory) ActiveMember(familyID, device string) bool {
	list := d.lists[familyID]
	if list == nil {
		return false
	}
	member, ok := list.Members[device]
	return ok && !member.Revoked && d.memberships[device] == familyID
}

// CurrentList returns the newest verified roster for familyID, or nil when no
// roster has been observed. Callers must treat its members as enrollment claims
// only; presence and service quality are separate evidence.
func (d *Directory) CurrentList(familyID string) *DeviceList {
	if d == nil {
		return nil
	}
	return d.lists[familyID]
}

// ActiveFamilyForDevice resolves the one family a device may currently serve
// for. It is the quota identity for family-aware sharing: extra device keys do
// not create extra allowances. Empty means no current roster proves membership.
func (d *Directory) ActiveFamilyForDevice(device string) (string, bool) {
	if d == nil || device == "" {
		return "", false
	}
	familyID, ok := d.memberships[device]
	if !ok || !d.ActiveMember(familyID, device) {
		return "", false
	}
	return familyID, true
}

var resourceKinds = map[int]bool{
	30002: true, 30006: true, 30008: true, 30009: true, 30010: true,
	11002: true, 11004: true, 11006: true,
	21002: true, 21003: true, 21004: true, 21006: true, 21008: true,
	21009: true, 21010: true,
}

// SignResource binds one resource event to the device's current roster version.
// Social content kinds are deliberately absent from resourceKinds.
func SignResource(device identity.Signer, list *DeviceList, evt *nostr.Event, now time.Time) error {
	if device == nil || list == nil || evt == nil {
		return fmt.Errorf("family: device, roster, and event are required")
	}
	if !resourceKinds[evt.Kind] {
		return ErrNotResourceEvent
	}
	member, ok := list.Members[device.Pubkey()]
	if !ok || member.Revoked {
		return ErrNotMember
	}
	evt.PubKey = device.Pubkey()
	evt.CreatedAt = nostr.Timestamp(now.Unix())
	evt.Tags = append(evt.Tags,
		nostr.Tag{"family", list.Family},
		nostr.Tag{"family-version", strconv.FormatUint(list.Version, 10)},
	)
	return device.Sign(evt)
}

// VerifyResource checks the event signature and independently enrolled device
// mapping. A family tag by itself proves nothing.
func (d *Directory) VerifyResource(evt nostr.Event) (*DeviceList, error) {
	if !resourceKinds[evt.Kind] {
		return nil, ErrNotResourceEvent
	}
	if !evt.CheckID() {
		return nil, fmt.Errorf("family: invalid resource event id")
	}
	valid, err := evt.CheckSignature()
	if err != nil || !valid {
		return nil, fmt.Errorf("family: invalid resource event signature")
	}
	familyID := tagValue(evt.Tags, "family")
	versionText := tagValue(evt.Tags, "family-version")
	version, err := strconv.ParseUint(versionText, 10, 64)
	if familyID == "" || err != nil || version == 0 {
		return nil, fmt.Errorf("family: resource event has no valid family proof")
	}
	list := d.lists[familyID]
	if list == nil {
		return nil, fmt.Errorf("family: no current roster for %s", familyID)
	}
	if version > list.Version {
		return nil, fmt.Errorf("family: resource proof is newer than the roster")
	}
	member, ok := list.Members[evt.PubKey]
	if !ok || member.Revoked || d.memberships[evt.PubKey] != familyID {
		return nil, ErrNotMember
	}
	return list, nil
}

func hasTagValue(tags nostr.Tags, key, value string) bool {
	return tagValue(tags, key) == value
}

func tagValue(tags nostr.Tags, key string) string {
	for _, tag := range tags {
		if len(tag) >= 2 && tag[0] == key {
			return tag[1]
		}
	}
	return ""
}

// ActiveDeviceIDs is a deterministic view for enrollment UI and audit; it is
// not an allowance multiplier.
func (l *DeviceList) ActiveDeviceIDs() []string {
	out := make([]string, 0, len(l.Members))
	for device, member := range l.Members {
		if !member.Revoked {
			out = append(out, device)
		}
	}
	sort.Strings(out)
	return out
}
