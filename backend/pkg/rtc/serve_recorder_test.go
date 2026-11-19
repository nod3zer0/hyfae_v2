package rtc

import (
	"sync"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// requesting peer and the served sha256 — and never for a session the
// gate refused. The round-trip into SQL and the fn:contribution axis is
// the repository's business (contribution_test.go); these tests pin the
// rtc-side firing rule the repository row's meaning depends on.

type servedRecord struct {
	requester string
	sha256    string
}

func recordServerServes(m *Manager) *serveRecorderSpy {
	spy := &serveRecorderSpy{}
	m.SetServeRecorder(func(requester, sha256 string, bytes int64) {
		spy.mu.Lock()
		spy.records = append(spy.records, servedRecord{requester: requester, sha256: sha256})
		spy.mu.Unlock()
	})
	return spy
}

type serveRecorderSpy struct {
	mu      sync.Mutex
	records []servedRecord
}

func (s *serveRecorderSpy) snapshot() []servedRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]servedRecord(nil), s.records...)
}

// TestServeRecorder_FiresOncePerServedSession: a chunked fetch asks many
// pieces from each source, but each source fired the recorder exactly
// once — one served fetch session, one row, one item — with the
// fetcher's pubkey and the blob's sha256.
func TestServeRecorder_FiresOncePerServedSession(t *testing.T) {
	data, sha := blob(600 << 10)
	_, manifest := newSwarmMemoryStore(t, data, sha)
	h := newSwarmHarness(t, data, sha, 2, nil)

	spies := make([]*serveRecorderSpy, len(h.servers))
	for i, m := range h.servers {
		spies[i] = recordServerServes(m)
	}

	path, err := h.fetch(t, sha, manifest.Root)
	if err != nil {
		t.Fatalf("two-source fetch: %v", err)
	}
	defer blobfile.Remove(path)

	deadline := time.Now().Add(3 * time.Second)
	for {
		if allFired(spies) || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for i, spy := range spies {
		got := spy.snapshot()
		if len(got) != 1 {
			t.Fatalf("server %d recorded %d serves, want exactly 1 (one session, many chunks): %+v", i, len(got), got)
		}
		if got[0].requester != fetcherPub {
			t.Fatalf("server %d recorded requester %q, want fetcher %q", i, got[0].requester, fetcherPub)
		}
		if got[0].sha256 != sha {
			t.Fatalf("server %d recorded sha %q, want %q", i, got[0].sha256, sha)
		}
	}
}

// TestServeRecorder_RefusedSessionNeverFires: a session whose every chunk
// request the gate denies helped nobody, and a refused transfer is not a
// contribution — the same rule the event plane's fulfiller applies to
// failed deliveries.
func TestServeRecorder_RefusedSessionNeverFires(t *testing.T) {
	data, sha := blob(600 << 10)
	_, manifest := newSwarmMemoryStore(t, data, sha)
	h := newSwarmHarness(t, data, sha, 2, func(i int, _ *swarmMemoryStore, cfg *Config) {
		if i == 0 {
			cfg.ServeChunks = func(_ string, _ int64) bool { return false }
		}
	})

	refused := recordServerServes(h.servers[0])
	willing := recordServerServes(h.servers[1])

	path, err := h.fetch(t, sha, manifest.Root)
	if err != nil {
		t.Fatalf("fetch via the one willing source: %v", err)
	}
	defer blobfile.Remove(path)

	deadline := time.Now().Add(3 * time.Second)
	for len(willing.snapshot()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := willing.snapshot(); len(got) != 1 {
		t.Fatalf("willing source recorded %d serves, want 1", len(got))
	}
	if got := refused.snapshot(); len(got) != 0 {
		t.Fatalf("refused source recorded %d serves, want 0: %+v", len(got), got)
	}
}

func allFired(spies []*serveRecorderSpy) bool {
	for _, s := range spies {
		if len(s.snapshot()) == 0 {
			return false
		}
	}
	return true
}
