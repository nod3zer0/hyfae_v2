// Package sharing owns resource-aware serving policy and its operator reads.
// Acquisition/retention keep their existing modules; this module decides who
// may discover or receive each held public event or media object.
package sharing

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() { module.Register(&Sharing{}) }

// Sharing is the module wrapper around the concurrently used Policy. The FFI
// root preconfigures it before network services start; manifest-built engines
// construct the same policy during Provision.
type Sharing struct {
	policy       *Policy
	status       *Status
	availability *family.DeviceList
}

func (*Sharing) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "sharing", New: func() module.Module { return &Sharing{} }}
}

// Configure creates the policy before relay/WebRTC services request decisions.
func (s *Sharing) Configure(settings repository.SettingsRepository, self string) {
	if s.policy == nil {
		s.policy = NewPolicy(settings, self, nil)
	}
}

func (s *Sharing) Provision(ctx module.Context) error {
	if ctx.Identity == nil {
		return fmt.Errorf("sharing: no identity configured")
	}
	if s.policy == nil {
		s.policy = NewPolicy(ctx.Store.Settings(), ctx.Identity.Pubkey(), ctx.Now)
	}
	s.policy.Provision(ctx, ctx.Store)
	if s.status == nil {
		s.status = newStatus(ctx.Store, s.policy, ctx.Identity.Pubkey(), ctx.Now)
		s.status.setAvailability(s.availability)
	}
	return nil
}

func (s *Sharing) Validate() error {
	if s.policy == nil {
		return fmt.Errorf("sharing: policy not configured")
	}
	if err := s.policy.Config().Validate(); err != nil {
		return err
	}
	return s.status.validate()
}

func (s *Sharing) Cleanup() error {
	if s.policy != nil {
		s.policy.Close()
	}
	if s.status != nil {
		s.status.close()
	}
	return nil
}

func (s *Sharing) Operations() []module.Operation {
	return []module.Operation{
		module.Op("policy.get", s.handlePolicyGet),
		module.Op("policy.set", s.handlePolicySet),
		module.Op("policy.reset", s.handlePolicyReset),
		module.Op("policy.simulate", s.handlePolicySimulate),
		module.Op("status.get", s.handleStatusGet),
		module.Op("content.list", s.handleContentList),
		module.Op("activity.list", s.handleActivityList),
		module.Op("creator.get", s.handleCreatorGet),
		module.Op("device.proof", s.handleDeviceProof),
		module.Op("device.enroll", s.handleDeviceEnroll),
		module.Op("device.revoke", s.handleDeviceRevoke),
	}
}

func (s *Sharing) handlePolicyGet(context.Context, struct{}) (PolicyGetResponse, error) {
	return PolicyGetResponse{Policy: s.policy.Config()}, nil
}

func (s *Sharing) handlePolicySet(ctx context.Context, req PolicySetRequest) (PolicySetResponse, error) {
	config, err := s.policy.SetConfig(ctx, req.Policy)
	return PolicySetResponse{Policy: config}, err
}

func (s *Sharing) handlePolicyReset(ctx context.Context, _ struct{}) (PolicySetResponse, error) {
	config, err := s.policy.SetConfig(ctx, DefaultPolicyConfig())
	return PolicySetResponse{Policy: config}, err
}

func (s *Sharing) handlePolicySimulate(_ context.Context, req SimulateRequest) (SimulateResponse, error) {
	return s.policy.Simulate(req.Request), nil
}

func (s *Sharing) handleStatusGet(ctx context.Context, _ struct{}) (AvailabilitySnapshot, error) {
	return s.status.Snapshot(ctx)
}

func (s *Sharing) handleContentList(ctx context.Context, req ContentListRequest) (ContentListResponse, error) {
	return s.status.Content(ctx, req)
}

func (s *Sharing) handleActivityList(ctx context.Context, req ActivityListRequest) (ActivityListResponse, error) {
	return s.status.Activity(ctx, req), nil
}

// SetRuntimeStatus supplies live relay/data-saver/WebRTC facts from the
// composition root without giving the module ownership of those components.
func (s *Sharing) SetRuntimeStatus(runtime RuntimeStatus) {
	if s.status != nil {
		s.status.setRuntime(runtime)
	}
}

// RecordObservation is the composition root's completed-transfer sink.
func (s *Sharing) RecordObservation(observation network.ServeObservation) {
	if s.status != nil {
		s.status.Record(observation)
	}
}

// StatusSnapshot is the in-process daemon counterpart of status.get.
func (s *Sharing) StatusSnapshot(ctx context.Context) (AvailabilitySnapshot, error) {
	return s.status.Snapshot(ctx)
}

// ServingPolicy returns the one resource-aware policy installed on both event
// and media serving paths.
func (s *Sharing) ServingPolicy() *Policy { return s.policy }

func (s *Sharing) SetAvailability(list *family.DeviceList) {
	s.availability = list
	if s.policy != nil {
		s.policy.SetAvailability(list)
	}
	if s.status != nil {
		s.status.setAvailability(list)
	}
}

var _ module.Provisioner = (*Sharing)(nil)
var _ module.Validator = (*Sharing)(nil)
var _ module.Handler = (*Sharing)(nil)
var _ module.CleanerUpper = (*Sharing)(nil)
var _ module.Worker = (*Sharing)(nil)
var _ module.Subscriber = (*Sharing)(nil)
var _ network.ServePolicy = (*Policy)(nil)
