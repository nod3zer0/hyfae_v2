package rendezvous

import (
	"context"
	"log"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type SelectionConfig struct {
	MaxConnections int
	FixedSlots     int
}

func DefaultSelectionConfig() SelectionConfig {
	return SelectionConfig{
		MaxConnections: 4,
		FixedSlots:     2,
	}
}

type RelaySelection struct {
	InboxRelay  string
	OutboxRelay string
	TopicRelays []string
	Coverage    *FollowCoverage
}

// SelectRelays runs the greedy set cover algorithm to maximize follow coverage
// within a connection budget. Direct translation of simulation's reconnect_topic_relays.
func SelectRelays(ctx context.Context, db *store.DB, mgr *relay.Manager, cfg SelectionConfig) (*RelaySelection, error) {
	user, err := db.Q.GetUser(ctx)
	if err != nil {
		return nil, err
	}

	selection := &RelaySelection{}

	// Identify fixed relays (inbox + outbox)
	inboxRelays := mgr.GetRelaysByRole(relay.RoleInbox)
	if len(inboxRelays) > 0 {
		selection.InboxRelay = inboxRelays[0]
	}
	outboxRelays := mgr.GetRelaysByRole(relay.RoleOutbox)
	if len(outboxRelays) > 0 {
		selection.OutboxRelay = outboxRelays[0]
	}

	// Fall back to general relays for inbox/outbox if not set
	if selection.InboxRelay == "" || selection.OutboxRelay == "" {
		generalRelays := mgr.GetRelaysByRole(relay.RoleGeneral)
		if selection.InboxRelay == "" && len(generalRelays) > 0 {
			selection.InboxRelay = generalRelays[0]
		}
		if selection.OutboxRelay == "" && len(generalRelays) > 1 {
			selection.OutboxRelay = generalRelays[1]
		} else if selection.OutboxRelay == "" && len(generalRelays) > 0 {
			selection.OutboxRelay = generalRelays[0]
		}
	}

	// Build set of fixed relay URLs
	fixedRelays := make(map[string]bool)
	if selection.InboxRelay != "" {
		fixedRelays[selection.InboxRelay] = true
	}
	if selection.OutboxRelay != "" {
		fixedRelays[selection.OutboxRelay] = true
	}

	follows, err := db.Q.GetFollows(ctx, user.NostrPub)
	if err != nil {
		return nil, err
	}

	relayCoverage := make(map[string]map[string]bool)
	for _, friendPub := range follows {
		outboxURLs, err := db.Q.GetUserOutboxRelays(ctx, friendPub)
		if err != nil {
			continue
		}
		for _, url := range outboxURLs {
			if relayCoverage[url] == nil {
				relayCoverage[url] = make(map[string]bool)
			}
			relayCoverage[url][friendPub] = true
		}
	}

	// Compute coverage from fixed relays
	coveredSoFar := make(map[string]bool)
	for url := range fixedRelays {
		for pub := range relayCoverage[url] {
			coveredSoFar[pub] = true
		}
	}

	// Available topic slots
	topicSlots := cfg.MaxConnections - len(fixedRelays)
	if topicSlots <= 0 {
		selection.Coverage, _ = ComputeFollowCoverage(ctx, db, user.NostrPub)
		return selection, nil
	}

	// Greedy set cover: pick relay with highest marginal coverage each round
	candidates := make(map[string]bool)
	for url := range relayCoverage {
		if !fixedRelays[url] {
			candidates[url] = true
		}
	}

	for i := 0; i < topicSlots && len(candidates) > 0; i++ {
		bestURL := ""
		bestMarginal := 0
		bestTotal := 0

		for url := range candidates {
			marginal := 0
			for pub := range relayCoverage[url] {
				if !coveredSoFar[pub] {
					marginal++
				}
			}
			total := len(relayCoverage[url])

			if marginal > bestMarginal || (marginal == bestMarginal && total > bestTotal) {
				bestURL = url
				bestMarginal = marginal
				bestTotal = total
			}
		}

		if bestURL == "" || bestMarginal == 0 {
			break
		}

		selection.TopicRelays = append(selection.TopicRelays, bestURL)
		for pub := range relayCoverage[bestURL] {
			coveredSoFar[pub] = true
		}
		delete(candidates, bestURL)
	}

	selection.Coverage, _ = ComputeFollowCoverage(ctx, db, user.NostrPub)

	// Unlike inbox/outbox (already connected via relay.StartupSync's initial
	// connect-all-configured-relays pass, which is why GetRelaysByRole finds them
	// above), the topic relays just chosen are brand new — nothing has connected to
	// them yet. Without this, cold-start topic-relay coverage is functionally inert
	// until the next IncrementalReselect cycle (60s later) retroactively connects
	// them, since IncrementalReselect only connects relays that are "new" relative
	// to a *previous* selection (empty on the very first evaluation).
	for _, url := range selection.TopicRelays {
		if err := mgr.ConnectRelay(url, relay.RoleTopic, mgr.SubscribedFilters()); err != nil {
			log.Printf("[rendezvous] Failed to connect topic relay %s: %v", url, err)
		}
	}

	log.Printf("[rendezvous] Selected %d topic relays, covering %d/%d follows",
		len(selection.TopicRelays), len(coveredSoFar), len(follows))

	return selection, nil
}

// IncrementalReselect evaluates current topic relays and only swaps dead-weight slots.
func IncrementalReselect(ctx context.Context, db *store.DB, mgr *relay.Manager, current *RelaySelection, cfg SelectionConfig) (*RelaySelection, error) {
	user, err := db.Q.GetUser(ctx)
	if err != nil {
		return nil, err
	}

	follows, err := db.Q.GetFollows(ctx, user.NostrPub)
	if err != nil {
		return nil, err
	}

	relayCoverage := make(map[string]map[string]bool)
	for _, friendPub := range follows {
		outboxURLs, err := db.Q.GetUserOutboxRelays(ctx, friendPub)
		if err != nil {
			continue
		}
		for _, url := range outboxURLs {
			if relayCoverage[url] == nil {
				relayCoverage[url] = make(map[string]bool)
			}
			relayCoverage[url][friendPub] = true
		}
	}

	fixedRelays := make(map[string]bool)
	if current.InboxRelay != "" {
		fixedRelays[current.InboxRelay] = true
	}
	if current.OutboxRelay != "" {
		fixedRelays[current.OutboxRelay] = true
	}

	// Compute coverage from fixed relays
	coveredByFixed := make(map[string]bool)
	for url := range fixedRelays {
		for pub := range relayCoverage[url] {
			coveredByFixed[pub] = true
		}
	}

	// Evaluate each current topic relay's marginal contribution
	type relayScore struct {
		url      string
		marginal int
	}

	coveredSoFar := make(map[string]bool)
	for k, v := range coveredByFixed {
		coveredSoFar[k] = v
	}

	var scored []relayScore
	for _, url := range current.TopicRelays {
		marginal := 0
		for pub := range relayCoverage[url] {
			if !coveredSoFar[pub] {
				marginal++
			}
		}
		scored = append(scored, relayScore{url: url, marginal: marginal})
		for pub := range relayCoverage[url] {
			coveredSoFar[pub] = true
		}
	}

	// Sort by marginal contribution descending
	sort.Slice(scored, func(i, j int) bool {
		return scored[i].marginal > scored[j].marginal
	})

	// Keep relays with positive marginal coverage
	newSelection := &RelaySelection{
		InboxRelay:  current.InboxRelay,
		OutboxRelay: current.OutboxRelay,
	}

	topicSlots := cfg.MaxConnections - len(fixedRelays)
	coveredSoFar = make(map[string]bool)
	for k, v := range coveredByFixed {
		coveredSoFar[k] = v
	}

	keptRelays := make(map[string]bool)
	for _, rs := range scored {
		if len(newSelection.TopicRelays) >= topicSlots {
			break
		}
		if rs.marginal > 0 {
			newSelection.TopicRelays = append(newSelection.TopicRelays, rs.url)
			keptRelays[rs.url] = true
			for pub := range relayCoverage[rs.url] {
				coveredSoFar[pub] = true
			}
		}
	}

	// Fill open slots with greedy selection from candidates
	openSlots := topicSlots - len(newSelection.TopicRelays)
	if openSlots > 0 {
		for i := 0; i < openSlots; i++ {
			bestURL := ""
			bestMarginal := 0

			for url := range relayCoverage {
				if fixedRelays[url] || keptRelays[url] {
					continue
				}
				marginal := 0
				for pub := range relayCoverage[url] {
					if !coveredSoFar[pub] {
						marginal++
					}
				}
				if marginal > bestMarginal {
					bestURL = url
					bestMarginal = marginal
				}
			}

			if bestURL == "" || bestMarginal == 0 {
				break
			}

			newSelection.TopicRelays = append(newSelection.TopicRelays, bestURL)
			keptRelays[bestURL] = true
			for pub := range relayCoverage[bestURL] {
				coveredSoFar[pub] = true
			}
		}
	}

	// Disconnect dropped relays, connect new ones
	oldSet := make(map[string]bool)
	for _, url := range current.TopicRelays {
		oldSet[url] = true
	}
	newSet := make(map[string]bool)
	for _, url := range newSelection.TopicRelays {
		newSet[url] = true
	}

	for url := range oldSet {
		if !newSet[url] {
			mgr.DisconnectRelay(url)
			log.Printf("[rendezvous] Dropped dead-weight relay %s", url)
		}
	}

	for url := range newSet {
		if !oldSet[url] {
			// Must pass the real subscribed-filter set, not nil — otherwise this
			// dynamically-added relay never dispatches events to any handler (see
			// Manager.ConnectRelay's guard and Manager.SubscribedFilters' doc comment).
			if err := mgr.ConnectRelay(url, relay.RoleTopic, mgr.SubscribedFilters()); err != nil {
				log.Printf("[rendezvous] Failed to connect new topic relay %s: %v", url, err)
			}
		}
	}

	newSelection.Coverage, _ = ComputeFollowCoverage(ctx, db, user.NostrPub)

	log.Printf("[rendezvous] Incremental reselect: %d topic relays, %d/%d follows covered",
		len(newSelection.TopicRelays), len(coveredSoFar), len(follows))

	return newSelection, nil
}
