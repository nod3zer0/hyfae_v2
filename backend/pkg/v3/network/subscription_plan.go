package network

// subscription_plan.go is the one answer to "if a standing subscription on this
// filter were stood up right now, which relays would carry it". Subscribe uses it
// to dial; StandRelays exposes the same plan to callers without changing it.

// SignalFilter is the shape of the media relay leg's standing subscription:
// signaling kinds this node reads, p-tagged to itself, graph-scoped (ADR 0036).
// A direct event-signaling leg no longer exists (ADR 0051).
func SignalFilter(self string, kinds ...int) Filter {
	return Filter{
		Kinds:       kinds,
		TagValues:   map[string][]string{"p": {self}},
		GraphScoped: true,
	}
}

// CoordinationFilter is the shape of the Subscriber's standing coordination
// subscription — exactly the coordination kinds, nothing else. The
// planner's coordination reception leg keys on this exact shape
// (coordinationOnlyKinds), so every composition root must stand the leg
// through this constructor or the inbox reception half silently vanishes.
func CoordinationFilter() Filter {
	return Filter{Kinds: CoordinationKinds()}
}

// readPlan is the endpoint set Subscribe runs a standing subscription on: the
// planner's answer, or — for a plan that would be empty — the day-zero union of
// pins and bootstrap seeds.
func (c *ConnectionManager) readPlan(filter Filter) []Endpoint {
	endpoints, _ := c.readPlanDetailed(filter)
	return endpoints
}

func (c *ConnectionManager) readPlanDetailed(filter Filter) ([]Endpoint, bool) {
	endpoints := c.rendezvous.GetOptimalRelays(filter)
	// Home holds are read anchors, not only reconnect targets. Merge them
	// even when Rendezvous already selected a plan: otherwise a fallback
	// promoted into Home can be connected and still carry no subscription,
	// leaving the degraded anchor as the only read leg.
	if anchors := c.homeRelays(); len(anchors) > 0 {
		seen := make(map[string]struct{}, len(endpoints)+len(anchors))
		for _, ep := range endpoints {
			seen[ep.Relay.ID] = struct{}{}
		}
		for _, relay := range anchors {
			if _, duplicate := seen[relay.ID]; duplicate {
				continue
			}
			if ep, ok := c.rendezvous.bestEndpoint(relay); ok {
				endpoints = append(endpoints, ep)
				seen[relay.ID] = struct{}{}
			}
		}
	}
	// A degraded plan may use any healthy connection the node already
	// holds as a read fallback. The route need not be temporary, Home, or
	// stable-automatic: a live pooled relay is a working alternative, and
	// leaving it unsubscribed keeps the dead plan as the only read leg.
	degradedPlan := false
	for _, ep := range endpoints {
		if c.view.Health(ep.Relay.ID).Degraded {
			degradedPlan = true
			break
		}
	}
	if degradedPlan {
		seen := make(map[string]struct{}, len(endpoints))
		for _, ep := range endpoints {
			seen[ep.Relay.ID] = struct{}{}
		}
		for id, conn := range c.pooledByRelay() {
			if _, duplicate := seen[id]; duplicate {
				continue
			}
			if c.view.Health(id).Degraded || !conn.Healthy() {
				continue
			}
			relay, ok := c.view.RelayByID(id)
			if !ok {
				continue
			}
			if ep, ok := c.rendezvous.bestEndpoint(relay); ok {
				endpoints = append(endpoints, ep)
				seen[id] = struct{}{}
			}
		}
	}
	if len(endpoints) > 0 {
		return endpoints, false
	}
	// A pinned relay is the user saying "I want this one in my
	// plan" — the kinds-only pump's plan is otherwise empty, and
	// without the union here a manually pinned relay would never
	// carry a standing subscription no matter how many restarts
	// (see ticket 35: a relay added by the user that the pump
	// never subscribes to).
	pinned := c.view.PinnedRelays()
	fallback := make([]Relay, 0, len(pinned)+len(DefaultBootstrapRelays))
	fallback = append(fallback, pinned...)
	fallback = append(fallback, DefaultBootstrapRelays...)
	return c.rendezvous.rankEndpoints(fallback), true
}

// StandRelays names the relays a standing subscription on filter would run on,
// in plan order, each once, using the same plan Subscribe would dial. Duplicate
// nominations collapse to one URL, and relays with no known address are absent.
// Empty means there is no plan; it does not assert that the node listens nowhere.
// A ConnectionManager without a planner reports nothing rather than panicking.
func (c *ConnectionManager) StandRelays(filter Filter) []string {
	if c == nil || c.rendezvous == nil {
		return nil
	}
	endpoints := c.readPlan(filter)
	ids := make([]string, 0, len(endpoints))
	for _, ep := range endpoints {
		ids = append(ids, ep.Relay.ID)
	}
	return ids
}
