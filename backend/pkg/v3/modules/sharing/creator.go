package sharing

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

const remoteResourceEventCap = 256

func resourceFamilyTag(event nostr.Event) string {
	for _, tag := range event.Tags {
		if len(tag) >= 2 && tag[0] == "family" {
			return tag[1]
		}
	}
	return ""
}

// recordResourceEvent retains the newest signed presence/capability edition per
// family device. Verification happens at read time so roster-later delivery is
// valid; stale editions never replace newer ones.
func (s *Status) recordResourceEvent(event nostr.Event) {
	familyID := resourceFamilyTag(event)
	if familyID == "" || event.PubKey == "" || !event.CheckID() {
		return
	}
	valid, err := event.CheckSignature()
	if err != nil || !valid {
		return
	}
	key := fmt.Sprintf("%s\x00%d\x00%s", familyID, event.Kind, event.PubKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	if previous, ok := s.remote[key]; ok && event.CreatedAt <= previous.CreatedAt {
		return
	}
	s.remote[key] = event
	if len(s.remote) <= remoteResourceEventCap {
		return
	}
	oldestKey, oldest := "", time.Time{}
	for key, candidate := range s.remote {
		at := time.Unix(int64(candidate.CreatedAt), 0)
		if oldestKey == "" || at.Before(oldest) {
			oldestKey, oldest = key, at
		}
	}
	delete(s.remote, oldestKey)
}

// CreatorAvailability verifies current roster membership before using any
// cached resource event. A fresh presence says only that the device recently
// published presence; support and successful retrieval are reported separately.
func (s *Status) CreatorAvailability(pubkey string) (CreatorAvailability, error) {
	result := CreatorAvailability{Pubkey: pubkey, State: "availability-unknown", Devices: []DeviceStatus{}}
	roster := s.policy.CurrentDeviceList(pubkey)
	if roster == nil {
		return result, nil
	}
	now := s.now()
	s.mu.RLock()
	events := make([]nostr.Event, 0, len(s.remote))
	for _, event := range s.remote {
		if resourceFamilyTag(event) == pubkey {
			events = append(events, event)
		}
	}
	activity := append([]network.ServeObservation(nil), s.activity...)
	s.mu.RUnlock()
	for deviceKey, member := range roster.Members {
		device := DeviceStatus{Pubkey: deviceKey, DeviceID: member.DeviceID, Revoked: member.Revoked, RosterVersion: roster.Version}
		for _, event := range events {
			if event.PubKey != deviceKey || time.Unix(int64(event.CreatedAt), 0).After(now.Add(5*time.Minute)) {
				continue
			}
			if _, err := s.policy.VerifyResource(event); err != nil {
				continue
			}
			switch event.Kind {
			case network.KindPresence:
				if _, ok := network.ParsePresence(network.NoteFromEvent(event)); !ok {
					continue
				}
				at := int64(event.CreatedAt)
				device.PresenceAt = at
				if at > result.PresenceAt {
					result.PresenceAt = at
				}
			case network.KindCapabilities:
				doc, ok := network.ParseNodeCapabilities(network.NoteFromEvent(event))
				if !ok {
					continue
				}
				device.Capabilities = network.SortedProtocolNames(doc.Protocols)
				for _, capability := range device.Capabilities {
					if capability == "wantlist-v1" {
						result.EventsSupported = true
					}
					if capability == "webrtc-media" {
						result.MediaSupported = true
					}
				}
			}
		}
		for _, observation := range activity {
			if observation.Direction != "in" || observation.Requester != deviceKey {
				continue
			}
			at := observation.At.Unix()
			if at > device.LastSuccessAt {
				device.LastSuccessAt = at
			}
			if at > result.LastSuccessAt {
				result.LastSuccessAt = at
			}
		}
		result.Devices = append(result.Devices, device)
	}
	// A direct fetch from the social author is also creator evidence, separate
	// from the enrolled availability devices.
	for _, observation := range activity {
		if observation.Direction == "in" && observation.Requester == pubkey && observation.At.Unix() > result.LastSuccessAt {
			result.LastSuccessAt = observation.At.Unix()
		}
	}
	sort.Slice(result.Devices, func(i, j int) bool { return result.Devices[i].DeviceID < result.Devices[j].DeviceID })
	if result.PresenceAt > 0 && now.Sub(time.Unix(result.PresenceAt, 0)) < network.PresenceFreshnessWindow {
		result.State = "recently-present"
	}
	return result, nil
}

func (s *Status) validateCreator(pubkey string) error {
	if strings.TrimSpace(pubkey) == "" {
		return fmt.Errorf("sharing: creator pubkey is required")
	}
	return nil
}
