package moderation

import (
	"context"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

type NetworkPerson struct {
	Pubkey   string `json:"pubkey"`
	Distance int    `json:"distance"`
}

type NetworkReport struct {
	Label          repository.PersonLabel `json:"label"`
	Trusted        bool                   `json:"trusted"`
	AgreeVoters    []NetworkPerson        `json:"agreeVoters"`
	DisagreeVoters []NetworkPerson        `json:"disagreeVoters"`
}

type NetworkListCitation struct {
	Author         string `json:"author"`
	ListID         string `json:"listId"`
	ListName       string `json:"listName"`
	ReportEventID  string `json:"reportEventId"`
	Value          string `json:"value"`
	TrustedCurator bool   `json:"trustedCurator"`
	Subscribed     bool   `json:"subscribed"`
}

type NetworkContextRequest struct {
	Pubkey string `json:"pubkey"`
}

type NetworkContextResponse struct {
	Pubkey                   string                `json:"pubkey"`
	FirstSeen                int64                 `json:"firstSeen"`
	Followers                []NetworkPerson       `json:"followers"`
	Vouchers                 []NetworkPerson       `json:"vouchers"`
	ObservedAttestationCount int                   `json:"observedAttestationCount"`
	TrustedAttestationCount  int                   `json:"trustedAttestationCount"`
	TrustedAttesters         []NetworkPerson       `json:"trustedAttesters"`
	Reports                  []NetworkReport       `json:"reports"`
	ListCitations            []NetworkListCitation `json:"listCitations"`
	ListException            bool                  `json:"listException"`
}

func networkPerson(pubkey string, graph map[string]int) NetworkPerson {
	return NetworkPerson{Pubkey: pubkey, Distance: graph[pubkey]}
}

func sortNetworkPeople(people []NetworkPerson) {
	sort.Slice(people, func(i, j int) bool { return people[i].Pubkey < people[j].Pubkey })
}

func (m *Moderation) trustedNetworkPerson(engine *wot.WoTEngine, pubkey string) bool {
	return pubkey == m.self || (pubkey != "" && carriesBelief(engine, pubkey))
}

func (m *Moderation) handleNetworkContext(ctx context.Context, req NetworkContextRequest) (NetworkContextResponse, error) {
	pubkey, err := normalizeMuteKey(req.Pubkey)
	if err != nil {
		return NetworkContextResponse{}, err
	}
	out := NetworkContextResponse{
		Pubkey: pubkey, Followers: []NetworkPerson{}, Vouchers: []NetworkPerson{},
		TrustedAttesters: []NetworkPerson{}, Reports: []NetworkReport{}, ListCitations: []NetworkListCitation{},
		ListException: m.listExceptions(ctx)[pubkey],
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return out, fmt.Errorf("moderation: rehydrate network context: %w", err)
	}
	graph := m.followGraph(ctx)
	if m.store != nil {
		if first, _, _, err := m.store.FirstSeen().StructuralFacts(ctx, pubkey); err == nil {
			out.FirstSeen = first.Unix()
		}
	}
	if m.follows != nil {
		followers, err := m.follows.ListFollowers(ctx, pubkey)
		if err != nil {
			return out, fmt.Errorf("moderation: list followers: %w", err)
		}
		for _, follower := range followers {
			if m.trustedNetworkPerson(engine, follower) {
				out.Followers = append(out.Followers, networkPerson(follower, graph))
			}
		}
	}
	var vouches repository.VouchListRepository
	if m.store != nil {
		vouches = m.store.Vouches()
	} else if m.vouches != nil {
		vouches = m.vouches
	}
	if vouches != nil {
		editions, err := vouches.ListVouchLists(ctx)
		if err != nil {
			return out, fmt.Errorf("moderation: list vouches: %w", err)
		}
		for _, edition := range editions {
			if !m.trustedNetworkPerson(engine, edition.Author) {
				continue
			}
			for _, candidate := range vouchPubkeysJSON(edition.Pubkeys) {
				if candidate == pubkey {
					out.Vouchers = append(out.Vouchers, networkPerson(edition.Author, graph))
					break
				}
			}
		}
	}
	if pubkey != m.self {
		standing, err := m.handleRealPersonStanding(ctx, RealPersonStandingRequest{Pubkey: pubkey})
		if err == nil {
			out.ObservedAttestationCount = standing.AttestedCount
			out.TrustedAttestationCount = standing.TrustedCount
			for _, attester := range standing.TrustedAttesters {
				out.TrustedAttesters = append(out.TrustedAttesters, networkPerson(attester, graph))
			}
		}
	}
	rows, err := m.notes.ListPersonLabels(ctx, pubkey)
	if err != nil {
		return out, fmt.Errorf("moderation: list person reports: %w", err)
	}
	for _, label := range rows {
		if label.Namespace != labels.NamespaceUGC {
			continue
		}
		report := NetworkReport{
			Label: label, Trusted: m.trustedNetworkPerson(engine, label.LabelerPubkey),
			AgreeVoters: []NetworkPerson{}, DisagreeVoters: []NetworkPerson{},
		}
		if label.EventID != "" {
			votes, err := m.notes.ListPersonFlagVotes(ctx, label.EventID, label.LabelerPubkey, label.Namespace, label.Value)
			if err != nil {
				return out, fmt.Errorf("moderation: list person report votes: %w", err)
			}
			for _, vote := range votes {
				if !m.trustedNetworkPerson(engine, vote.VoterPubkey) {
					continue
				}
				if vote.Agree {
					report.AgreeVoters = append(report.AgreeVoters, networkPerson(vote.VoterPubkey, graph))
				} else {
					report.DisagreeVoters = append(report.DisagreeVoters, networkPerson(vote.VoterPubkey, graph))
				}
			}
		}
		sortNetworkPeople(report.AgreeVoters)
		sortNetworkPeople(report.DisagreeVoters)
		out.Reports = append(out.Reports, report)
	}
	if repo, err := m.artifactRepo(); err == nil {
		entries, err := repo.EntriesForSubject(ctx, pubkey)
		if err != nil {
			return out, fmt.Errorf("moderation: list citations: %w", err)
		}
		subscriptions := m.listSubscriptions(ctx)
		for _, entry := range entries {
			citation := NetworkListCitation{
				Author: entry.Author, ListID: entry.ListID, ReportEventID: entry.ReportEventID,
				Value: entry.Value, TrustedCurator: m.trustedNetworkPerson(engine, entry.Author),
				Subscribed: subscriptions[listCoordinate(entry.Author, entry.ListID)] != "",
			}
			if current, err := repo.CurrentList(ctx, entry.Author, entry.ListID); err == nil {
				if body, ok := decodeCuratedListBody(current.Body); ok {
					citation.ListName = body.Name
				}
			}
			out.ListCitations = append(out.ListCitations, citation)
		}
	}
	sortNetworkPeople(out.Followers)
	sortNetworkPeople(out.Vouchers)
	sortNetworkPeople(out.TrustedAttesters)
	return out, nil
}
