package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strings"
)

// The graph payload is a separate closed schema inside kind=graph events.
// Aliases are validated, not arbitrary labels: raw pubkeys, display names,
// note ids, and content have no fields and cannot pass the alias grammar.
var (
	studyPersonAlias = regexp.MustCompile(`^p_[0-9a-f]{12}$`)
	studyRelayAlias  = regexp.MustCompile(`^r_[0-9a-f]{12}$`)
)

type studyGraphSnapshot struct {
	People          []studyGraphPerson `json:"people"`
	Follows         []studyGraphFollow `json:"follows"`
	Relays          []studyGraphRelay  `json:"relays"`
	RelaysTruncated int                `json:"relaysTruncated"`
}

type studyGraphPerson struct {
	ID             string             `json:"id"`
	Followed       bool               `json:"followed"`
	Follower       bool               `json:"follower"`
	Trust          float64            `json:"trust"`
	TrustFound     bool               `json:"trustFound"`
	TrustTags      map[string]float64 `json:"trustTags"`
	Agreement      float64            `json:"agreement"`
	AgreementFound bool               `json:"agreementFound"`
	Following      int                `json:"following"`
	Followers      int                `json:"followers"`
	Posts          int                `json:"posts"`
	Replies        int                `json:"replies"`
}

type studyGraphFollow struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type studyGraphRelay struct {
	ID       string   `json:"id"`
	Host     string   `json:"host"`
	Kind     string   `json:"kind"`
	Users    []string `json:"users"`
	Disabled bool     `json:"disabled"`
	Self     bool     `json:"self"`
}

func normalizeStudyGraph(in *studyGraphSnapshot) (*studyGraphSnapshot, error) {
	if in == nil {
		return nil, fmt.Errorf("graph payload required")
	}
	out := &studyGraphSnapshot{
		People:          []studyGraphPerson{},
		Follows:         []studyGraphFollow{},
		Relays:          []studyGraphRelay{},
		RelaysTruncated: clampStudyCount(in.RelaysTruncated),
	}
	shown := map[string]bool{"self": true}
	for i, person := range in.People {
		if i == 250 {
			break
		}
		if !studyPersonAlias.MatchString(person.ID) || shown[person.ID] {
			return nil, fmt.Errorf("invalid or duplicate person alias")
		}
		clean := person
		clean.Following = clampStudyCount(clean.Following)
		clean.Followers = clampStudyCount(clean.Followers)
		clean.Posts = clampStudyCount(clean.Posts)
		clean.Replies = clampStudyCount(clean.Replies)
		clean.Trust = clampFloat(clean.Trust, 0, 1)
		clean.Agreement = clampFloat(clean.Agreement, -1, 1)
		clean.TrustTags = map[string]float64{}
		for _, rawTag := range sortedKeys(person.TrustTags) {
			if len(clean.TrustTags) == 12 {
				break
			}
			tag := strings.TrimSpace(capText(rawTag))
			if tag == "" {
				continue
			}
			if len(tag) > 64 {
				tag = tag[:64]
			}
			clean.TrustTags[tag] = clampFloat(person.TrustTags[rawTag], 0, 1)
		}
		out.People = append(out.People, clean)
		shown[clean.ID] = true
	}
	for _, edge := range in.Follows {
		if len(out.Follows) == 500 {
			break
		}
		if (edge.From != "self" && !studyPersonAlias.MatchString(edge.From)) ||
			!studyPersonAlias.MatchString(edge.To) || !shown[edge.From] || !shown[edge.To] {
			continue
		}
		out.Follows = append(out.Follows, edge)
	}
	relayIDs := map[string]bool{}
	for _, relay := range in.Relays {
		if len(out.Relays) == 100 {
			out.RelaysTruncated = clampStudyCount(out.RelaysTruncated + 1)
			continue
		}
		if !studyRelayAlias.MatchString(relay.ID) || relayIDs[relay.ID] {
			return nil, fmt.Errorf("invalid or duplicate relay alias")
		}
		clean := relay
		clean.Host = sanitizeStudyRelayHost(relay.Host)
		if clean.Host == "" {
			continue
		}
		clean.Kind = sanitizeToken(clean.Kind)
		clean.Users = []string{}
		for _, user := range relay.Users {
			if studyPersonAlias.MatchString(user) && shown[user] {
				clean.Users = append(clean.Users, user)
			}
		}
		out.Relays = append(out.Relays, clean)
		relayIDs[clean.ID] = true
	}
	return out, nil
}

func sanitizeStudyRelayHost(raw string) string {
	host := strings.ToLower(strings.TrimSpace(capText(raw)))
	if len(host) > 255 {
		host = host[:255]
	}
	if strings.HasPrefix(host, "npub1") {
		return "nostr-identity-host"
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	if host == "localhost" {
		return host
	}
	if ip := net.ParseIP(host); ip != nil {
		switch {
		case ip.IsLoopback():
			return "localhost"
		case ip.IsPrivate() || ip.IsLinkLocalUnicast():
			return "private-ip"
		default:
			return "ip-literal"
		}
	}
	// An IPv6 zone suffix is still an IP literal, not a DNS hostname.
	if strings.Contains(host, ":") {
		return "ip-literal"
	}
	return host
}

func clampStudyCount(n int) int {
	if n < 0 {
		return 0
	}
	if n > 1000000 {
		return 1000000
	}
	return n
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func storeStudyGraph(ctx context.Context, tx *sql.Tx, installID string, ts int64, graph *studyGraphSnapshot) error {
	payload, err := json.Marshal(graph)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO study_graph_snapshots
		   (ts, install_id, payload, people_count, relay_count, follow_count)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		ts, installID, string(payload), len(graph.People), len(graph.Relays), len(graph.Follows))
	return err
}
