package rendezvous

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// StudyPerson is the field-study snapshot's local, pre-pseudonymization
// person row. Names and content never enter this shape: the Flutter reporter
// replaces Pubkey with a random per-install alias before telemetry encoding.
type StudyPerson struct {
	Pubkey         string             `json:"pubkey"`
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

// StudySnapshotResponse is one bounded researcher-view snapshot. It stays on
// the participant's device until the explicitly opted-in reporter has removed
// all public keys. Relationship and activity counts are local observations,
// never network-wide totals.
type StudySnapshotResponse struct {
	Self            string            `json:"self"`
	People          []StudyPerson     `json:"people"`
	Follows         []GraphFollowEdge `json:"follows"`
	Relays          []GraphRelay      `json:"relays"`
	SelfRelays      []GraphSelfRelay  `json:"selfRelays"`
	RelaysTruncated int               `json:"relaysTruncated"`
}

// authorActivityCounter is implemented by the SQL note repository. Keeping
// this narrow optional interface avoids widening every test double that
// implements NoteRepository for unrelated module tests.
type authorActivityCounter interface {
	CountPostAndCommentByAuthors(context.Context, []string) (map[string]map[int]int, error)
}

func (r *Rendezvous) handleStudySnapshot(ctx context.Context) (StudySnapshotResponse, error) {
	graph, err := r.handleGraph(ctx)
	if err != nil {
		return StudySnapshotResponse{}, err
	}
	if r.follows == nil {
		return StudySnapshotResponse{}, fmt.Errorf("rendezvous: study snapshot needs the live follow graph")
	}
	counter, ok := r.notes.(authorActivityCounter)
	if !ok {
		return StudySnapshotResponse{}, fmt.Errorf("rendezvous: study snapshot needs grouped note counts")
	}

	const (
		peopleCap = 250
		followCap = 500
		relayCap  = 100
	)
	if len(graph.People) > peopleCap {
		graph.People = graph.People[:peopleCap]
	}
	shown := map[string]struct{}{graph.Self: {}}
	for _, person := range graph.People {
		shown[person.Pubkey] = struct{}{}
	}
	follows := make([]GraphFollowEdge, 0, min(len(graph.Follows), followCap))
	for _, edge := range graph.Follows {
		if len(follows) == followCap {
			break
		}
		if _, from := shown[edge.From]; !from {
			continue
		}
		if _, to := shown[edge.To]; !to {
			continue
		}
		follows = append(follows, edge)
	}
	graph.Follows = follows
	relaysTruncated := max(0, len(graph.Relays)-relayCap)
	if len(graph.Relays) > relayCap {
		graph.Relays = graph.Relays[:relayCap]
	}

	authors := make([]string, 0, len(graph.People))
	for _, person := range graph.People {
		authors = append(authors, person.Pubkey)
	}
	activity, err := counter.CountPostAndCommentByAuthors(ctx, authors)
	if err != nil {
		return StudySnapshotResponse{}, fmt.Errorf("rendezvous: study activity counts: %w", err)
	}

	people := make([]StudyPerson, 0, len(graph.People))
	for _, person := range graph.People {
		counts := activity[person.Pubkey]
		people = append(people, StudyPerson{
			Pubkey:         person.Pubkey,
			Followed:       person.Followed,
			Follower:       person.Follower,
			Trust:          person.Trust,
			TrustFound:     person.TrustFound,
			TrustTags:      person.TrustTags,
			Agreement:      person.Agreement,
			AgreementFound: person.AgreementFound,
			Following:      len(r.follows.Following(person.Pubkey)),
			Followers:      len(r.follows.Followers(person.Pubkey)),
			Posts:          counts[network.KindTextNote],
			Replies:        counts[network.KindComment],
		})
	}
	return StudySnapshotResponse{
		Self:            graph.Self,
		People:          people,
		Follows:         graph.Follows,
		Relays:          graph.Relays,
		SelfRelays:      graph.SelfRelays,
		RelaysTruncated: relaysTruncated,
	}, nil
}
