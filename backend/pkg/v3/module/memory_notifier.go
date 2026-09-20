package module

import (
	"context"
	"sync"
)

// MemoryNotifier is a Notifier that records notifications in memory. It's
// the engine's default (tests, and any embedding that never installs a
// Notifier of its own) and doubles as a test double — several tests
// previously each hand-rolled this exact type. Production push delivery
// (ADR 0024) installs its own Notifier at the composition root instead;
// this one never drains to any UI.
type MemoryNotifier struct {
	mu  sync.Mutex
	log []Notification
}

func (m *MemoryNotifier) Notify(_ context.Context, n Notification) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.log = append(m.log, n)
	return nil
}

// All returns every notification recorded so far.
func (m *MemoryNotifier) All() []Notification {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Notification, len(m.log))
	copy(out, m.log)
	return out
}
