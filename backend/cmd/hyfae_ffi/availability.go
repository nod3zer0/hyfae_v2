package main

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

type availabilitySpec struct {
	Family        string          `json:"family"`
	Roster        json.RawMessage `json:"roster"`
	ExportDir     string          `json:"exportDir,omitempty"`
	WebBundleDir  string          `json:"webBundleDir,omitempty"`
	PublicBaseURL string          `json:"publicBaseUrl,omitempty"`
}

var (
	availabilitySession bool
	availabilityFamily  string
	availabilityList    *family.DeviceList
)

func availabilityResourceBinder(signer identity.Signer, note network.Note) (network.Note, error) {
	if availabilityList == nil {
		return network.Note{}, fmt.Errorf("hyfae: no verified availability roster")
	}
	return family.SignResourceNote(signer, availabilityList, note, time.Now())
}

func verifyAvailability(spec *availabilitySpec, devicePubkey string) error {
	if spec.Family == "" || len(spec.Roster) == 0 {
		return fmt.Errorf("hyfae: availability requires a family and signed roster")
	}
	var evt nostr.Event
	if err := json.Unmarshal(spec.Roster, &evt); err != nil {
		return fmt.Errorf("hyfae: decode availability roster: %w", err)
	}
	directory := family.NewDirectory()
	list, err := directory.Apply(evt)
	if err != nil {
		return fmt.Errorf("hyfae: invalid availability roster: %w", err)
	}
	if !directory.ActiveMember(spec.Family, devicePubkey) {
		return fmt.Errorf("hyfae: device %s is not active in family %s", devicePubkey, spec.Family)
	}
	availabilityList = list
	return nil
}

// Availability is a serving role, not anonymous reading: the independently
// sealed device persists, but it still cannot author social content. Reads and
// ordinary relay/retention administration remain available; follow writes are
// restricted to the enrolled family itself.
func availabilityOperationAllowed(req EngineRequest) bool {
	if anonymousReadOps[req.Module][req.Operation] {
		return true
	}
	switch req.Module {
	case "sharing":
		switch req.Operation {
		case "policy.get", "policy.set", "policy.reset", "policy.simulate", "status.get", "content.list", "activity.list", "creator.get", "device.proof":
			return true
		}
	case "mailbox":
		if req.Operation != "configure" {
			return false
		}
		var payload struct{ Family string }
		return json.Unmarshal(req.Payload, &payload) == nil && payload.Family == availabilityFamily
	case "follow":
		if req.Operation != "add" && req.Operation != "remove" {
			return false
		}
		var payload struct{ Pubkey string }
		if json.Unmarshal(req.Payload, &payload) != nil {
			return false
		}
		return payload.Pubkey == availabilityFamily
	case "relay":
		switch req.Operation {
		case "add", "remove", "set_type", "set_enabled":
			return true
		}
	case "retention":
		switch req.Operation {
		case "get", "set", "preview", "apply", "cancel", "run", "diagnostics",
			"interest.get", "interest.set", "subscription.set", "subscription.remove", "subscription.list":
			return true
		}
	}
	return false
}
