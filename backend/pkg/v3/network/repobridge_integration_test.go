package network_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// recordingConn/recordingDialer are minimal fakes for this external test
// package — pkg/v3/network's own internal test fakes (package network) are
// unexported and unreachable here, and importing repobridge from an
// internal network test would cycle (repobridge imports network).

type recordingConn struct {
	ep        network.Endpoint
	published []network.Note
}

func (c *recordingConn) Endpoint() network.Endpoint { return c.ep }

func (c *recordingConn) Healthy() bool { return true }
func (c *recordingConn) Close() error               { return nil }
func (c *recordingConn) Publish(n network.Note) error {
	c.published = append(c.published, n)
	return nil
}
func (c *recordingConn) Query(network.Filter) ([]network.Note, error) { return nil, nil }
func (c *recordingConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	return nil, func() {}, nil
}

type recordingDialer struct {
	conn *recordingConn
}

func (d *recordingDialer) Transport() network.Transport { return network.TransportWSS }
func (d *recordingDialer) Dial(addr network.Address) (network.Conn, error) {
	d.conn.ep = network.Endpoint{Relay: network.Relay{ID: addr.Addr}, Address: addr}
	return d.conn, nil
}

// TestFulfiller_ServesAWikiRevisionByIDFromARepositoryBackedSource is
// ticket 13's headline capability end to end: a wiki revision that lives
// only in repository.Store (never touched NoteStore) is servable to a
// peer's FetchRequest, verbatim, once Fulfiller is given a MultiSource
// combining NoteStore with a repobridge.Source.
func TestFulfiller_ServesAWikiRevisionByIDFromARepositoryBackedSource(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()

	rev := repository.WikiRevision{
		ID: "r1", DTag: "golang-basics", Title: "Golang Basics", Content: "hi",
		AuthorPubkey: "author-1", CreatedAt: 100, RawEvent: []byte("signed-r1"),
	}
	if err := store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("SaveRevision: %v", err)
	}

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := &recordingConn{}
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&recordingDialer{conn: conn})

	// r1 lives only in the repository-backed source; NoteStore never heard of it.
	noteStore := network.NewNoteStore(8)
	src := network.NewMultiSource(noteStore, repobridge.New(store))
	self := social.Contact{Node: social.NewNode("self", "")}
	f := network.NewFulfiller(mgr, src, self, nil, 0)
	f.JitterMax = 0

	req := network.FetchRequest{IDs: []string{"r1"}, Transports: []network.Transport{network.TransportWSS}}.
		ToNote(social.Contact{Node: social.NewNode("requester", "")})
	req.ID = "R"
	req.SeenOn = []string{"req-relay"}

	if !f.OnFetch(req) {
		t.Fatal("OnFetch = false, want true — the wiki revision is held via the repository-backed source")
	}

	var delivered []network.Note
	for _, n := range conn.published {
		if n.Kind != network.KindFulfillmentMarker {
			delivered = append(delivered, n)
		}
	}
	if len(delivered) != 1 || delivered[0].ID != "r1" || string(delivered[0].Raw) != "signed-r1" {
		t.Fatalf("delivered = %+v, want the wiki revision served verbatim", delivered)
	}
}
