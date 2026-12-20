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
	policy *Policy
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
	return nil
}

func (s *Sharing) Validate() error {
	if s.policy == nil {
		return fmt.Errorf("sharing: policy not configured")
	}
	return s.policy.Config().Validate()
}

func (s *Sharing) Cleanup() error {
	if s.policy != nil {
		s.policy.Close()
	}
	return nil
}

func (s *Sharing) Operations() []module.Operation {
	return []module.Operation{
		module.Op("policy.get", s.handlePolicyGet),
		module.Op("policy.set", s.handlePolicySet),
		module.Op("policy.simulate", s.handlePolicySimulate),
	}
}

func (s *Sharing) handlePolicyGet(context.Context, struct{}) (PolicyGetResponse, error) {
	return PolicyGetResponse{Policy: s.policy.Config()}, nil
}

func (s *Sharing) handlePolicySet(ctx context.Context, req PolicySetRequest) (PolicySetResponse, error) {
	config, err := s.policy.SetConfig(ctx, req.Policy)
	return PolicySetResponse{Policy: config}, err
}

func (s *Sharing) handlePolicySimulate(_ context.Context, req SimulateRequest) (SimulateResponse, error) {
	return s.policy.Simulate(req.Request), nil
}

// ServingPolicy returns the one resource-aware policy installed on both event
// and media serving paths.
func (s *Sharing) ServingPolicy() *Policy { return s.policy }

func (s *Sharing) SetAvailability(list *family.DeviceList) {
	if s.policy != nil {
		s.policy.SetAvailability(list)
	}
}

var _ module.Provisioner = (*Sharing)(nil)
var _ module.Validator = (*Sharing)(nil)
var _ module.Handler = (*Sharing)(nil)
var _ module.CleanerUpper = (*Sharing)(nil)
var _ network.ServePolicy = (*Policy)(nil)
