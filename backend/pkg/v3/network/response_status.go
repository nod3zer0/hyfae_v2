package network

import "sort"

// ResponseStatus separates an accepted publication from an attached listener.
// Wanted being false means this manager knows of no attached request, not that
// the underlying durable want is satisfied or globally absent.
type ResponseStatus struct {
	Handle    string   `json:"handle"`
	Accepted  []string `json:"accepted"`
	Listening []string `json:"listening"`
}

func (c *ConnectionManager) ResponseStatus(handle string) (ResponseStatus, bool) {
	b := c.responseBook()
	b.mu.Lock()
	defer b.mu.Unlock()
	out := ResponseStatus{Handle: handle, Accepted: []string{}, Listening: []string{}}
	found := false
	for relay, session := range b.sessions {
		req := session.requests[handle]
		if req == nil {
			continue
		}
		found = true
		out.Listening = append(out.Listening, relay)
		if req.accepted[relay] {
			out.Accepted = append(out.Accepted, relay)
		}
	}
	sort.Strings(out.Accepted)
	sort.Strings(out.Listening)
	return out, found
}

// ResponseListenerCount reports aggregated response sessions, not physical
// sockets and not the number of durable outstanding wants.
func (c *ConnectionManager) ResponseListenerCount() int {
	b := c.responseBook()
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.sessions)
}
