package module

import (
	"context"
	"sync"
)

// MemoryNotifier is a Notifier that records notifications in memory. It's
// a reasonable default before persistence/push delivery lands with a
// later ticket, and doubles as a test double — several tests and the
// engine's own default previously each hand-rolled this exact type.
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
