package network

import (
	"fmt"
	"sync"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// recordingDialer returns one fakeConn per address and keeps them so tests can
// assert which relays actually received a note.
type recordingDialer struct {
	transport Transport
	// refuse, when true, makes every Dial fail — the "endpoint
	// resolves but the connection is refused" state (used by the
	// Fulfiller's failed-delivery test, where transport usability is
	// fine and the DIAL is what breaks).
	refuse bool
	mu     sync.Mutex
	conns  map[string]*fakeConn
}

func (d *recordingDialer) Transport() Transport { return d.transport }
func (d *recordingDialer) Dial(addr Address) (Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.refuse {
		return nil, fmt.Errorf("connection refused")
	}
	if d.conns == nil {
		d.conns = make(map[string]*fakeConn)
	}
	c := d.conns[addr.Addr]
	if c == nil {
		c = &fakeConn{ep: Endpoint{Address: addr}}
		d.conns[addr.Addr] = c
	}
	return c, nil
}

func (d *recordingDialer) published(addr string) []Note {
	d.mu.Lock()
	defer d.mu.Unlock()
	if c := d.conns[addr]; c != nil {
		return c.published
	}
	return nil
}

// mirrorSetup wires a ConnectionManager whose Mirror path fans out over a
// recordingDialer, with self's outbox on r-self and one follower reading r-cov.
func mirrorSetup(t *testing.T) (*ConnectionManager, *recordingDialer) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("self", []Relay{relayA("r-self", RelayOutbox)})
	view.SetRelayList("fan", []Relay{relayA("r-cov", RelayInbox)})

	follows := social.NewFollowGraph()
	follows.Follow("fan", "self")

	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", follows), view)
	mgr.RegisterDialer(dialer)
	return mgr, dialer
}
