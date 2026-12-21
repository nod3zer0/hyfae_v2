package sharing

import "nod3zer0/hyfae-v2/backend/pkg/v3/network"

// PlaneStatus is one independently failing service plane. State is serving,
// degraded, paused, starting, or off; Reason always explains a non-serving state.
type PlaneStatus struct {
	Plane         string `json:"plane"`
	State         string `json:"state"`
	Reason        string `json:"reason,omitempty"`
	Active        int    `json:"active"`
	LastSuccessAt int64  `json:"lastSuccessAt,omitempty"`
}

// Coverage separates the locally discovered archive from checkpoint-backed
// completeness. TargetEvents is -1 while no signed checkpoint is available.
type Coverage struct {
	FamilyID         string `json:"familyId"`
	Completeness     string `json:"completeness"`
	DiscoveredEvents int    `json:"discoveredEvents"`
	TargetEvents     int    `json:"targetEvents"`
	HeldEvents       int    `json:"heldEvents"`
	ReferencedMedia  int    `json:"referencedMedia"`
	HeldMedia        int    `json:"heldMedia"`
	MediaBytes       int64  `json:"mediaBytes"`
	PinnedMedia      int    `json:"pinnedMedia"`
	LatestEventAt    int64  `json:"latestEventAt,omitempty"`
	CheckpointID     string `json:"checkpointId,omitempty"`
}

// MirrorStatus summarizes the durable media outbox, not relay delivery claims.
type MirrorStatus struct {
	State     string `json:"state"`
	Pending   int    `json:"pending"`
	Uploaded  int    `json:"uploaded"`
	Failed    int    `json:"failed"`
	Canceled  int    `json:"canceled"`
	LastError string `json:"lastError,omitempty"`
}

// DeviceStatus is one roster member and its freshest verified service evidence.
type DeviceStatus struct {
	Pubkey        string   `json:"pubkey"`
	DeviceID      string   `json:"deviceId"`
	Revoked       bool     `json:"revoked"`
	RosterVersion uint64   `json:"rosterVersion"`
	Capabilities  []string `json:"capabilities,omitempty"`
	PresenceAt    int64    `json:"presenceAt,omitempty"`
	LastSuccessAt int64    `json:"lastSuccessAt,omitempty"`
}

// AvailabilitySnapshot is the single daemon/desktop operator status contract.
type AvailabilitySnapshot struct {
	ObservedAt      int64          `json:"observedAt"`
	SelfPubkey      string         `json:"selfPubkey"`
	FamilyID        string         `json:"familyId"`
	RosterVersion   uint64         `json:"rosterVersion,omitempty"`
	Serving         bool           `json:"serving"`
	Posture         string         `json:"posture"`
	Reason          string         `json:"reason,omitempty"`
	ConnectedRelays int            `json:"connectedRelays"`
	KnownRelays     int            `json:"knownRelays"`
	UsedBytes       int64          `json:"usedBytes"`
	DailyCapBytes   int64          `json:"dailyCapBytes"`
	ServeCapacity   int            `json:"serveCapacity"`
	Events          PlaneStatus    `json:"events"`
	Media           PlaneStatus    `json:"media"`
	Sync            PlaneStatus    `json:"sync"`
	Mirror          MirrorStatus   `json:"mirror"`
	Coverage        Coverage       `json:"coverage"`
	Devices         []DeviceStatus `json:"devices"`
}

// CreatorAvailability is a remote, roster-verified view. PresenceAt proves only
// a fresh signed presence edition; LastSuccessAt is this client's own fetch evidence.
type CreatorAvailability struct {
	Pubkey          string         `json:"pubkey"`
	State           string         `json:"state"`
	PresenceAt      int64          `json:"presenceAt,omitempty"`
	LastSuccessAt   int64          `json:"lastSuccessAt,omitempty"`
	EventsSupported bool           `json:"eventsSupported"`
	MediaSupported  bool           `json:"mediaSupported"`
	Devices         []DeviceStatus `json:"devices"`
}

// CreatorRequest names the social author/family whose availability is read.
type CreatorRequest struct {
	Pubkey string `json:"pubkey"`
}

// ContentItem is one event or media object and its current operator state.
type ContentItem struct {
	Resource       network.Resource `json:"resource"`
	Plane          string           `json:"plane"`
	Retained       bool             `json:"retained"`
	Pinned         bool             `json:"pinned"`
	Shareable      bool             `json:"shareable"`
	Seeding        bool             `json:"seeding"`
	ActiveSessions int              `json:"activeSessions"`
	MirrorState    string           `json:"mirrorState,omitempty"`
	LastServedAt   int64            `json:"lastServedAt,omitempty"`
	BytesServed    int64            `json:"bytesServed"`
}

// ContentListRequest filters the creator/family archive without content bodies.
type ContentListRequest struct {
	Author string `json:"author,omitempty"`
	Tag    string `json:"tag,omitempty"`
	Filter string `json:"filter,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// ContentListResponse includes missing referenced media so the missing filter
// can explain an incomplete archive rather than hiding it.
type ContentListResponse struct {
	Items []ContentItem `json:"items"`
	Total int           `json:"total"`
}

// ActivityListRequest bounds local-only observations newest-first.
type ActivityListRequest struct {
	Direction string `json:"direction,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

// ActivityListResponse contains no post body, file path, or request query.
type ActivityListResponse struct {
	Observations []network.ServeObservation `json:"observations"`
}
