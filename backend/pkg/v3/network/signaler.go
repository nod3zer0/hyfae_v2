package network

// Signaler is a BackgroundService that handles the interactive parts of relay
// coordination that Rendezvous — being a pure planner — cannot do itself:
//
//   - exchanging relay preferences with peers (which relays each side uses);
//   - negotiating a common rendezvous point / NAT-traversal offer-answer so two
//     clients can meet on the same relay or open a direct transport;
//   - requesting spin-up of an embedded/ephemeral relay when no shared one exists.
//
// It does round-trips, so by the "long-lived → BackgroundService" rule it is a
// service, not a method. Its results are written into NetworkView (relay lists,
// transport availability) where Rendezvous reads them; it never plans or dials
// on its own.
type Signaler struct {
	conn *ConnectionManager
	view *NetworkView
	done chan struct{}
}

// NewSignaler creates a Signaler that negotiates over conn and publishes what it
// learns into view.
func NewSignaler(conn *ConnectionManager, view *NetworkView) *Signaler {
	return &Signaler{
		conn: conn,
		view: view,
		done: make(chan struct{}),
	}
}

// Start launches Loop in the background.
func (s *Signaler) Start() error {
	go s.Loop()
	return nil
}

// Loop services incoming signaling messages and drives outgoing negotiations,
// writing discovered relay lists and transport availability into the view. Runs
// until Stop.
func (s *Signaler) Loop() {
}

// Stop signals Loop to exit.
func (s *Signaler) Stop() error {
	close(s.done)
	return nil
}
