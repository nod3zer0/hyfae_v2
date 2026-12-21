package sync

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	deviceNamespace       = "sync-devices"
	deviceInventoryMarker = "device-inventory-v1"
	syncRecentWindow      = 15 * time.Minute
)

// DeviceStatus describes sync evidence, not network presence. LastSeenAt is the
// newest accepted sync record's timestamp, never an online/last-login claim.
type DeviceStatus struct {
	DeviceID     string `json:"deviceId"`
	Current      bool   `json:"current"`
	State        string `json:"state"`
	LastSeenAt   int64  `json:"lastSeenAt,omitempty"`
	LastStream   string `json:"lastStream,omitempty"`
	LastRevision int64  `json:"lastRevision,omitempty"`
	Conflicts    int    `json:"conflicts"`
}

type DevicesResponse struct {
	Devices []DeviceStatus `json:"devices"`
}

type deviceActivity struct {
	LastSeenAt   int64  `json:"lastSeenAt,omitempty"`
	LastStream   string `json:"lastStream,omitempty"`
	LastRevision int64  `json:"lastRevision,omitempty"`
}

func activityForRecord(record Record, now time.Time) deviceActivity {
	seenAt := record.CreatedAt
	if seenAt > now.Unix() {
		seenAt = now.Unix()
	}
	return deviceActivity{LastSeenAt: seenAt, LastStream: record.Stream, LastRevision: record.Revision}
}

func newerActivity(candidate, current deviceActivity) deviceActivity {
	if candidate.LastSeenAt < current.LastSeenAt {
		return current
	}
	if candidate.LastSeenAt == current.LastSeenAt && candidate.LastRevision <= current.LastRevision {
		return current
	}
	return candidate
}

func (s *Sync) recordDevice(ctx context.Context, record Record) error {
	if record.DeviceID == "" {
		return nil
	}
	candidate := activityForRecord(record, s.now())
	activity := candidate
	doc, err := s.docs.Get(ctx, deviceNamespace, record.DeviceID)
	if err == nil {
		var current deviceActivity
		if json.Unmarshal([]byte(doc.Body), &current) == nil {
			activity = newerActivity(candidate, current)
			if activity == current {
				return nil
			}
		}
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	body, _ := json.Marshal(activity)
	return s.docs.Put(ctx, repository.Document{Namespace: deviceNamespace, ID: record.DeviceID, Body: string(body), Revision: record.Revision})
}

// ensureDeviceInventory backfills pre-registry installations once. Live merges
// update the same registry afterwards; relay replays do not refresh timestamps.
func (s *Sync) ensureDeviceInventory(ctx context.Context) error {
	inventory, ok := s.docs.(repository.DocumentPrefixRepository)
	if !ok {
		return nil
	}
	if _, err := s.docs.Get(ctx, metaNamespace, deviceInventoryMarker); err == nil {
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	documents, err := inventory.ListPrefix(ctx, streamPrefix)
	if err != nil {
		return err
	}
	latest := map[string]deviceActivity{}
	for _, doc := range documents {
		var record Record
		if json.Unmarshal([]byte(doc.Body), &record) != nil || record.DeviceID == "" {
			continue
		}
		candidate := activityForRecord(record, s.now())
		latest[record.DeviceID] = newerActivity(candidate, latest[record.DeviceID])
	}
	for deviceID, activity := range latest {
		if err := s.recordDevice(ctx, Record{DeviceID: deviceID, CreatedAt: activity.LastSeenAt, Stream: activity.LastStream, Revision: activity.LastRevision}); err != nil {
			return err
		}
	}
	return s.docs.Put(ctx, repository.Document{Namespace: metaNamespace, ID: deviceInventoryMarker, Body: "1", Revision: 1})
}

func (s *Sync) handleDevices(ctx context.Context, _ struct{}) (DevicesResponse, error) {
	if err := s.ensureDevice(ctx); err != nil {
		return DevicesResponse{}, err
	}
	if err := s.ensureDeviceInventory(ctx); err != nil {
		return DevicesResponse{}, err
	}
	documents, err := s.docs.List(ctx, deviceNamespace)
	if err != nil {
		return DevicesResponse{}, err
	}
	activities := map[string]deviceActivity{}
	for _, doc := range documents {
		var activity deviceActivity
		if json.Unmarshal([]byte(doc.Body), &activity) == nil {
			activities[doc.ID] = activity
		}
	}
	if _, found := activities[s.deviceID]; !found {
		if err := s.docs.Put(ctx, repository.Document{Namespace: deviceNamespace, ID: s.deviceID, Body: "{}", Revision: 0}); err != nil {
			return DevicesResponse{}, err
		}
		activities[s.deviceID] = deviceActivity{}
	}
	conflicts := map[string]int{}
	conflictDocs, err := s.docs.List(ctx, conflictNamespace)
	if err != nil {
		return DevicesResponse{}, err
	}
	for _, doc := range conflictDocs {
		var record Record
		if json.Unmarshal([]byte(doc.Body), &record) != nil {
			continue
		}
		reviewed, err := s.conflictReviewed(ctx, conflictID(record.Stream, record.RecordID, record.DeviceID, record.Revision))
		if err != nil {
			return DevicesResponse{}, err
		}
		if !reviewed {
			conflicts[record.DeviceID]++
		}
	}
	out := DevicesResponse{Devices: []DeviceStatus{}}
	now := s.now()
	for id, activity := range activities {
		state := "registered"
		if id == s.deviceID {
			state = "this-device"
		} else if activity.LastSeenAt > 0 && now.Sub(time.Unix(activity.LastSeenAt, 0)) <= syncRecentWindow {
			state = "recent-sync"
		} else if activity.LastSeenAt > 0 {
			state = "stale-sync"
		}
		if conflicts[id] > 0 && id != s.deviceID {
			state = "attention"
		}
		out.Devices = append(out.Devices, DeviceStatus{
			DeviceID: id, Current: id == s.deviceID, State: state,
			LastSeenAt: activity.LastSeenAt, LastStream: activity.LastStream,
			LastRevision: activity.LastRevision, Conflicts: conflicts[id],
		})
	}
	sort.Slice(out.Devices, func(i, j int) bool {
		if out.Devices[i].Current != out.Devices[j].Current {
			return out.Devices[i].Current
		}
		if out.Devices[i].LastSeenAt != out.Devices[j].LastSeenAt {
			return out.Devices[i].LastSeenAt > out.Devices[j].LastSeenAt
		}
		return out.Devices[i].DeviceID < out.Devices[j].DeviceID
	})
	return out, nil
}
