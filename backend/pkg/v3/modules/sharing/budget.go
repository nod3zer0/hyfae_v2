package sharing

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	allowanceSettingsKey = "sharing.allowance.v1"
	allowanceEntryCap    = 1024
	checkpointInterval   = 30 * time.Second
)

type allowanceUsage struct {
	Started int64 `json:"started"`
	Items   int   `json:"items"`
	Bytes   int64 `json:"bytes"`
}

// allowanceMeter owns rule and outer-pool reservations. Reads never mutate;
// Reserve/Release are the only spending operations, as in WelcomeAllowance.
type allowanceMeter struct {
	mu            sync.Mutex
	settings      repository.SettingsRepository
	now           func() time.Time
	used          map[string]allowanceUsage
	lastSaved     time.Time
	familyForPeer func(string) (string, bool)
}

func newAllowanceMeter(settings repository.SettingsRepository, now func() time.Time) *allowanceMeter {
	if now == nil {
		now = time.Now
	}
	m := &allowanceMeter{settings: settings, now: now, used: map[string]allowanceUsage{}, familyForPeer: func(string) (string, bool) { return "", false }}
	if settings != nil {
		if raw, err := settings.Get(context.Background(), allowanceSettingsKey); err == nil && raw != "" {
			_ = json.Unmarshal([]byte(raw), &m.used)
		}
	}
	return m
}

func (m *allowanceMeter) keys(rule Rule, requester string) []string {
	identity := requester
	if family, ok := m.familyForPeer(requester); ok {
		identity = "family:" + family
	} else {
		identity = "peer:" + requester
	}
	if rule.Limit.PerRequester {
		keys := []string{rule.ID + "|" + identity}
		if rule.Limit.PoolItems > 0 || rule.Limit.PoolBytes > 0 {
			keys = append(keys, rule.ID+"|shared")
		}
		return keys
	}
	return []string{rule.ID + "|shared"}
}

func capped(items int, bytes int64, window int64) bool {
	return items > 0 || bytes > 0 || window > 0
}

// remainingKey is a pure read. Expired usage is treated as absent but only a
// later Reserve prunes it, keeping diagnostics side-effect free.
func (m *allowanceMeter) remainingKey(key string, items int, bytes int64, window time.Duration, now time.Time) network.Allowance {
	if items <= 0 && bytes <= 0 {
		return network.NoLimit
	}
	left := network.Allowance{Items: items, Bytes: bytes}
	usage, ok := m.used[key]
	if !ok || window <= 0 || now.Sub(time.Unix(usage.Started, 0)) >= window {
		return left
	}
	left.Items -= usage.Items
	left.Bytes -= usage.Bytes
	if left.Items < 0 {
		left.Items = 0
	}
	if left.Bytes < 0 {
		left.Bytes = 0
	}
	return left
}

func minAllowance(a, b network.Allowance) network.Allowance {
	if a.Uncapped() {
		return b
	}
	if b.Uncapped() {
		return a
	}
	if b.Items < a.Items {
		a.Items = b.Items
	}
	if b.Bytes < a.Bytes {
		a.Bytes = b.Bytes
	}
	return a
}

func (m *allowanceMeter) remaining(rule Rule, requester string) network.Allowance {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.remainingLocked(rule, requester)
}

func (m *allowanceMeter) remainingLocked(rule Rule, requester string) network.Allowance {
	now := m.now()
	limit := rule.Limit
	left := network.NoLimit
	if capped(limit.Items, limit.Bytes, limit.WindowSeconds) {
		keys := m.keys(rule, requester)
		left = m.remainingKey(keys[0], limit.Items, limit.Bytes, time.Duration(limit.WindowSeconds)*time.Second, now)
		if limit.PerRequester && len(keys) > 1 {
			pool := m.remainingKey(keys[1], limit.PoolItems, limit.PoolBytes, time.Duration(limit.PoolWindowSeconds)*time.Second, now)
			left = minAllowance(left, pool)
		}
	}
	return left
}

func (m *allowanceMeter) reserve(rule Rule, requester string, items int, bytes int64) network.Allowance {
	if items <= 0 || bytes <= 0 {
		return network.Allowance{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	left := m.remainingLocked(rule, requester)
	if left.Uncapped() {
		return network.NoLimit
	}
	granted := network.Allowance{Items: min(left.Items, items), Bytes: min(left.Bytes, bytes)}
	if granted.Items <= 0 || granted.Bytes <= 0 {
		return network.Allowance{}
	}
	now := m.now()
	for _, key := range m.keys(rule, requester) {
		limit := rule.Limit
		window := limit.WindowSeconds
		capItems, capBytes := limit.Items, limit.Bytes
		if key == rule.ID+"|shared" && limit.PerRequester {
			window, capItems, capBytes = limit.PoolWindowSeconds, limit.PoolItems, limit.PoolBytes
		}
		usage := m.used[key]
		if usage.Started == 0 || now.Sub(time.Unix(usage.Started, 0)) >= time.Duration(window)*time.Second {
			usage = allowanceUsage{Started: now.Unix()}
		}
		usage.Items += min(granted.Items, capItems)
		usage.Bytes += min(granted.Bytes, capBytes)
		m.used[key] = usage
	}
	m.pruneLocked(now)
	m.checkpointLocked(false)
	return granted
}

func (m *allowanceMeter) release(rule Rule, requester string, items int, bytes int64) {
	if items <= 0 && bytes <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, key := range m.keys(rule, requester) {
		usage, ok := m.used[key]
		if !ok {
			continue
		}
		usage.Items -= items
		usage.Bytes -= bytes
		if usage.Items < 0 {
			usage.Items = 0
		}
		if usage.Bytes < 0 {
			usage.Bytes = 0
		}
		m.used[key] = usage
	}
	m.checkpointLocked(false)
}

func (m *allowanceMeter) pruneLocked(now time.Time) {
	for key, usage := range m.used {
		// A 31-day bound covers every configurable rolling window without
		// retaining one attacker-chosen identity forever.
		if now.Sub(time.Unix(usage.Started, 0)) > 31*24*time.Hour {
			delete(m.used, key)
		}
	}
	if len(m.used) <= allowanceEntryCap {
		return
	}
	for len(m.used) > allowanceEntryCap {
		oldestKey, oldest := "", time.Time{}
		for key, usage := range m.used {
			at := time.Unix(usage.Started, 0)
			if oldestKey == "" || at.Before(oldest) {
				oldestKey, oldest = key, at
			}
		}
		delete(m.used, oldestKey)
	}
}

func (m *allowanceMeter) checkpointLocked(force bool) {
	if m.settings == nil || (!force && !m.lastSaved.IsZero() && m.now().Sub(m.lastSaved) < checkpointInterval) {
		return
	}
	raw, err := json.Marshal(m.used)
	if err == nil {
		_ = m.settings.Save(context.Background(), allowanceSettingsKey, string(raw))
	}
	m.lastSaved = m.now()
}

func (m *allowanceMeter) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.checkpointLocked(true)
}
