// resource_host.go — the data-saver policy's host side: the `net`
// module's dataSaver ops, the device-condition push, and the one
// function that re-paces the live components when the posture changes.
//
// A host module because the policy spans the composition root's live
// components (the backfill's sweep gate and sink pacer, the healer's
// probe gate and tick, the fulfiller's serve gate) — the same reason
// net.state is a host op: no existing module may claim the others'
// figures, and the re-pacing writes belongs to the one place that owns
// the handles.
//
// The device condition (metered, charging, battery level) is the
// HOST's observation — the engine never guesses it. The frontend pushes
// it through net.hostState on change and on app resume (the
// app_resume_observer pattern); unknown signals fall open (toward
// Full) so a host that cannot report battery state never silently
// silences a node.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"golang.org/x/time/rate"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/resourcepolicy"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	dataSaverPolicySetting = "dataSaver.policy"
	dataSaverUsageSetting  = "dataSaver.usage"
)

// resourceUsageCheckpoint is the persisted {day, used} pair.
type resourceUsageCheckpoint struct {
	// Day is the local-midnight start the usage belongs to, RFC3339.
	Day    string                       `json:"day"`
	Used   int64                        `json:"used"`
	Hourly []resourcepolicy.UsageBucket `json:"hourly,omitempty"`
}

// resourcePolicyHost carries the policy state for the net module's
// dataSaver ops. Fields are written under resourceMu by InitEngine and
// the ops, read by the gate closures.
type resourcePolicyHost struct {
	store repository.SettingsRepository
	zone  *time.Location

	policy *resourcepolicy.Policy
	source *resourcepolicy.Source
	meter  *resourcepolicy.DayMeter

	// checkpointThrottle bounds the usage write to once per interval:
	// every counted byte must not cost a settings write.
	lastCheckpoint time.Time
}

// resourceState is the composition root's one instance. Nil store (a
// test or a tier without settings) keeps the default policy.
var resourceState *resourcePolicyHost

var resourceMu = make(chan struct{}, 1)

// withResource locks the policy state. A channel mutex: the ops run on
// engine goroutines and the boot path holds lifecycleMu — no lock
// ordering between them exists except this one, which nothing else
// takes.
func withResource(fn func(r *resourcePolicyHost)) {
	resourceMu <- struct{}{}
	defer func() { <-resourceMu }()
	if resourceState != nil {
		fn(resourceState)
	}
}

// initResourcePolicy loads the persisted policy and usage into a fresh
// Source, installs the meter, and wires the gates onto the live
// components. Called by InitEngine after the store opens and the
// network components exist; safe to call again on a re-init (the
// shutdown path drops the gates' owners first).
func initResourcePolicy(store repository.SettingsRepository) {
	zone := time.Local
	host := &resourcePolicyHost{store: store, zone: zone}
	policy := resourcepolicy.DefaultPolicy()
	if store != nil {
		if raw, err := store.Get(context.Background(), dataSaverPolicySetting); err == nil && raw != "" {
			var p resourcepolicy.Policy
			if err := json.Unmarshal([]byte(raw), &p); err == nil {
				// ServeParticipation's zero is false; a persisted
				// policy predating the field must read as the default
				// (on), so the persisted shape always carries the
				// field explicitly — written by set below.
				policy = p
			}
		}
	}
	meter := resourcepolicy.NewDayMeter(zone, host.checkpointUsage)
	if store != nil {
		if raw, err := store.Get(context.Background(), dataSaverUsageSetting); err == nil && raw != "" {
			var cp resourceUsageCheckpoint
			if err := json.Unmarshal([]byte(raw), &cp); err == nil {
				if day, err := time.Parse(time.RFC3339, cp.Day); err == nil {
					meter.Restore(day, cp.Used)
					meter.RestoreHistory(cp.Hourly, time.Now())
				}
			}
		}
	}
	source := resourcepolicy.NewSource()
	source.SetClock(time.Now)
	source.SetMeter(meter)
	source.Update(&policy, nil)

	host.policy = &policy
	host.source = source
	host.meter = meter

	// The incoming-bytes charge for the pump's delivery loop: reads the
	// meter (which rolls its own day), adds the note's size. Nil when
	// there is no meter (no settings) — the pump skips charging.
	if meter != nil {
		ingestByteMeter = func(n int64) {
			if n > 0 {
				meter.Add(n, time.Now())
			}
		}
	} else {
		ingestByteMeter = nil
	}

	// The init path's swap: THE one writer that must land even when the
	// global is nil — withResource guards on resourceState != nil, so on
	// a cold process the guarded callback never ran and the global
	// stayed nil forever; every dataSaver.get answered "net: data saver
	// not initialized" (the owner's toast, 2026-12-05). The assignment
	// therefore happens under the mutex directly, not through the guard:
	// this IS the initialization, not an update of an initialized state.
	resourceMu <- struct{}{}
	resourceState = host
	<-resourceMu
	applyResourcePolicy()
}

// checkpointUsage is the meter's persistence callback: throttled to one
// settings write per minute, so the counter's cost stays a counter's.
func (h *resourcePolicyHost) checkpointUsage(day time.Time, used int64, hourly []resourcepolicy.UsageBucket) {
	if h.store == nil {
		return
	}
	if !h.lastCheckpoint.IsZero() && time.Since(h.lastCheckpoint) < time.Minute {
		return
	}
	h.lastCheckpoint = time.Now()
	raw, err := json.Marshal(resourceUsageCheckpoint{
		Day:    day.Format(time.RFC3339),
		Used:   used,
		Hourly: hourly,
	})
	if err != nil {
		return
	}
	_ = h.store.Save(context.Background(), dataSaverUsageSetting, string(raw))
}

// resourceGates returns the gate closures the composition root wires
// onto the live components. Each reads the current posture once per
// decision; nil-returning when there is no source (resourceState nil)
// means the components keep their nil-gate default.
func resourceGates() (maintenance func() bool, rotationScale func() float64, serve func() bool, probe func() bool) {
	withResource(func(r *resourcePolicyHost) {
		if r.source == nil {
			return
		}
		maintenance = func() bool { return r.source.MaintenanceAllowed() }
		rotationScale = func() float64 { return r.source.RotationBatchScale() }
		serve = func() bool { return r.source.ServingAllowed() }
		probe = func() bool { return r.source.Posture() == resourcepolicy.Full }
	})
	return
}

// applyResourcePolicy re-paces the live components from the current
// policy: the sweep gate + rotation scale, the healer's gate, the
// fulfiller's serve gate, and the background ingest pacer's rate. One
// function because the composition root owns all the handles — a
// posture change is a composition-root event, not a per-module one.
func applyResourcePolicy() {
	maintenance, rotationScale, serve, probe := resourceGates()

	if netConn != nil {
		withResource(func(r *resourcePolicyHost) {
			if r.policy != nil {
				netConn.SetRelayCapacity(r.policy.RelayCapacity)
			}
		})
	}
	if netBackfill != nil {
		netBackfill.SetMaintenanceGate(maintenance, rotationScale)
	}
	if netHealer != nil {
		netHealer.SetProbeGate(probe)
	}
	if netFul != nil {
		netFul.SetServeGate(serve)
	}
	if netSinkPace != nil {
		scale := 1.0
		withResource(func(r *resourcePolicyHost) {
			if r.source != nil {
				scale = r.source.IngestPaceScale()
			}
		})
		// SetLimit is rate.Limiter's intended runtime mutation: the
		// burst stays, the rate follows the posture. Scale 1 keeps
		// today's rate.
		netSinkPace.SetLimit(rate.Limit(float64(network.BudgetBackgroundAdmitPerSecond) * scale))
	}
}

// resourceConditionPush is what net.hostState does with the frontend's
// observation: store it on the source and re-evaluate. The posture
// transition is the return value so the pusher (and the log) sees what
// the observation changed.
func resourceConditionPush(c resourcepolicy.Condition) resourcepolicy.Posture {
	var posture resourcepolicy.Posture
	withResource(func(r *resourcePolicyHost) {
		if r.source != nil {
			posture = r.source.Update(nil, &c)
		}
	})
	applyResourcePolicy()
	return posture
}

// DataSaverReading is net.dataSaver.get's answer.
type DataSaverReading struct {
	Policy        resourcepolicy.Policy        `json:"policy"`
	Condition     resourcepolicy.Condition     `json:"condition"`
	Posture       resourcepolicy.Posture       `json:"posture"`
	UsedBytes     int64                        `json:"usedBytes"`
	DayStart      string                       `json:"dayStart"`
	Hourly        []resourcepolicy.UsageBucket `json:"hourly"`
	RelayCapacity network.RelayCapacityHealth  `json:"relayCapacity"`
}

// DataSaverSetRequest is net.dataSaver.set's payload: the whole policy,
// validated then persisted. ServeParticipation is carried explicitly —
// its zero must not silently turn serving off.
type DataSaverSetRequest struct {
	Policy resourcepolicy.Policy `json:"policy"`
}

// dataSaverGet answers the current policy, the last condition, the
// evaluated posture, and today's usage — the settings screen's read.
func dataSaverGet(_ context.Context, _ struct{}) (DataSaverReading, error) {
	var reading DataSaverReading
	var have bool
	withResource(func(r *resourcePolicyHost) {
		if r.source == nil {
			return
		}
		rd := r.source.Reading()
		reading = DataSaverReading{
			Policy:    rd.Policy,
			Condition: rd.Condition,
			Posture:   rd.Posture,
			UsedBytes: rd.UsedBytes,
			DayStart:  rd.DayStart.Format(time.RFC3339),
		}
		if r.meter != nil {
			reading.Hourly = r.meter.History(time.Now())
		}
		if netConn != nil {
			reading.RelayCapacity = netConn.RelayCapacityHealth()
		}
		have = true
	})
	if !have {
		return DataSaverReading{}, errors.New("net: data saver not initialized")
	}
	return reading, nil
}

// dataSaverSet validates and persists the policy, then applies it. The
// validation is the policy's own invariants: thresholds in range,
// postures known, cap non-negative.
func dataSaverSet(_ context.Context, req DataSaverSetRequest) (DataSaverReading, error) {
	p := req.Policy
	if p.BatteryThresholdPct < 0 || p.BatteryThresholdPct > 100 {
		return DataSaverReading{}, fmt.Errorf("net: battery threshold %d out of range", p.BatteryThresholdPct)
	}
	if p.DailyCapBytes < 0 {
		return DataSaverReading{}, fmt.Errorf("net: daily cap %d negative", p.DailyCapBytes)
	}
	if p.RelayCapacity < 0 || p.RelayCapacity > 64 {
		return DataSaverReading{}, fmt.Errorf("net: relay capacity %d outside 0..64", p.RelayCapacity)
	}
	if p.MeteredPosture < resourcepolicy.Full || p.MeteredPosture > resourcepolicy.Quiet ||
		p.UnmeteredPosture < resourcepolicy.Full || p.UnmeteredPosture > resourcepolicy.Quiet ||
		p.BatteryPosture < resourcepolicy.Full || p.BatteryPosture > resourcepolicy.Quiet {
		return DataSaverReading{}, fmt.Errorf("net: unknown posture in policy")
	}

	withResource(func(r *resourcePolicyHost) {
		if r.store != nil {
			raw, err := json.Marshal(p)
			if err == nil {
				_ = r.store.Save(context.Background(), dataSaverPolicySetting, string(raw))
			}
		}
		if r.source != nil {
			r.source.Update(&p, nil)
		}
		if r.policy != nil {
			*r.policy = p
		}
	})
	applyResourcePolicy()
	return dataSaverGet(context.Background(), struct{}{})
}
