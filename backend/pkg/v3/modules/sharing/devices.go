package sharing

import (
	"context"
	"fmt"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
)

type DeviceProofRequest struct {
	Family   string `json:"family"`
	DeviceID string `json:"deviceId"`
	Version  uint64 `json:"version"`
}

type DeviceProofResponse struct {
	Proof nostr.Event `json:"proof"`
}

type DeviceEnrollRequest struct {
	Proof nostr.Event `json:"proof"`
}

type DeviceRevokeRequest struct {
	Pubkey string `json:"pubkey"`
}

type DeviceRosterResponse struct {
	Roster nostr.Event `json:"roster"`
}

// DeviceProof is also the headless daemon's in-process enrollment seam.
func (s *Sharing) DeviceProof(req DeviceProofRequest) (DeviceProofResponse, error) {
	return s.handleDeviceProof(context.Background(), req)
}

func (s *Sharing) handleDeviceProof(_ context.Context, req DeviceProofRequest) (DeviceProofResponse, error) {
	identity := s.policy.ctx.Identity
	if identity == nil {
		return DeviceProofResponse{}, fmt.Errorf("sharing: no device identity configured")
	}
	proof, err := family.NewDeviceProofForFamily(req.Family, identity, req.DeviceID, req.Version, s.policy.ctx.Now())
	if err != nil {
		return DeviceProofResponse{}, err
	}
	return DeviceProofResponse{Proof: proof}, nil
}

func (s *Sharing) handleDeviceEnroll(ctx context.Context, req DeviceEnrollRequest) (DeviceRosterResponse, error) {
	identity := s.policy.ctx.Identity
	if identity == nil || s.policy.ctx.Publish == nil {
		return DeviceRosterResponse{}, fmt.Errorf("sharing: social signer and publisher are required")
	}
	current := s.policy.CurrentDeviceList(identity.Pubkey())
	roster, err := family.EnrollWithProof(identity, req.Proof, current, s.policy.ctx.Now())
	if err != nil {
		return DeviceRosterResponse{}, err
	}
	if err := s.policy.ctx.Publish.Publish(ctx, roster.Event); err != nil {
		return DeviceRosterResponse{}, fmt.Errorf("sharing: publish device roster: %w", err)
	}
	s.SetAvailability(roster)
	return DeviceRosterResponse{Roster: roster.Event}, nil
}

func (s *Sharing) handleDeviceRevoke(ctx context.Context, req DeviceRevokeRequest) (DeviceRosterResponse, error) {
	identity := s.policy.ctx.Identity
	if identity == nil || s.policy.ctx.Publish == nil {
		return DeviceRosterResponse{}, fmt.Errorf("sharing: social signer and publisher are required")
	}
	current := s.policy.CurrentDeviceList(identity.Pubkey())
	roster, err := family.Revoke(identity, current, req.Pubkey, s.policy.ctx.Now())
	if err != nil {
		return DeviceRosterResponse{}, err
	}
	if err := s.policy.ctx.Publish.Publish(ctx, roster.Event); err != nil {
		return DeviceRosterResponse{}, fmt.Errorf("sharing: publish device roster: %w", err)
	}
	s.SetAvailability(roster)
	return DeviceRosterResponse{Roster: roster.Event}, nil
}
