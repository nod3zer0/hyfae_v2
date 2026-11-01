package network

// subscription_plan.go is the one answer to "if a standing subscription on this
// filter were stood up right now, which relays would carry it". Subscribe uses it
// to dial; StandRelays exposes it to callers who cannot dial but must say
// something true about the same question — today the kind-11003 announcement,
// which names the relays this node listens on for peer signaling
// (relays-as-trackers ticket 04d).
//
// The extraction is the point of the file. The peer leg's subscription is
// graph-scoped and p-tagged, so its plan is the coverage set plus the pins, and
// when there is no graph yet it is the day-zero fallback — a rule with three
// branches and two of them depending on state that changes at runtime. A
// publisher that rebuilt the rule from a description would be right until the
// first time the planner grew a branch, and the failure of a stale announcement is
// silent in the direction that matters: a peer dials a relay we never read, waits
// out the fetch cap, and the caller learns only that hyfae peers are unreliable.

// SignalFilter is the shape of the relay leg's standing subscription: the
// signaling kinds this node reads, p-tagged to itself, graph-scoped (ADR 0036).
// The kinds vary because the peer plane is optional and the blob plane is not
// (relayleg's subscriptionKinds), which is the only reason this is a function and
// not a constant.
//
// One constructor rather than two copies because the announcement of where we
// listen (kind 11003) is built by asking StandRelays about exactly this filter: a
// second spelling elsewhere would name the relays some other subscription reads,
// which is the same lie as not reading them at all.
func SignalFilter(self string, kinds ...int) Filter {
	return Filter{
		Kinds:       kinds,
		TagValues:   map[string][]string{"p": {self}},
		GraphScoped: true,
	}
}

// readPlan is the endpoint set Subscribe runs a standing subscription on: the
// planner's answer, or — for a plan that would be empty — the day-zero union of
// pins and bootstrap seeds.
func (c *ConnectionManager) readPlan(filter Filter) []Endpoint {
	endpoints := c.rendezvous.GetOptimalRelays(filter)
	if len(endpoints) > 0 {
		return endpoints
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
	return c.rendezvous.rankEndpoints(fallback)
}

// StandRelays names the relays a standing subscription on filter would run on, in
// plan order, each once. It is a read of the same plan Subscribe would act on, so
// an announcement built from it describes this node's behaviour rather than a
// description of it.
//
// Two properties come from rankEndpoints rather than from anything here, and both
// matter to what gets published: one relay appears once whatever named it (pin and
// a peer's list and a coverage pick are three spellings of one URL), and a relay
// with no known address never enters the plan at all — so an announcement cannot
// name a relay this node could not itself dial.
//
// Empty is a possible answer (no pins, no graph, no planner) and callers must
// treat it as "I could not say", not "I listen nowhere": the kind-11003 builder
// publishes an empty listen set only because an empty listen set is a true and
// useful statement about a peer plane whose rendezvous is a pubkey, not because it
// read this and got nothing.
//
// A ConnectionManager without a planner reports nothing rather than panicking:
// the announcement is the only caller today, and a host that built no planner has
// no subscription to describe — the peer plane it would have served is not
// standing either.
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
