package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// studyCohortSnapshot is the identifiable first-cohort channel. This is not
// anonymous telemetry: public keys, profile text, post text, and provenance
// are deliberately stored for the owner's named testing cohort.
type studyCohortSnapshot struct {
	Self       studyCohortIdentity `json:"self"`
	Follows    []studyCohortFollow `json:"follows"`
	Relays     []studyCohortRelay  `json:"relays"`
	PostCounts map[string]int      `json:"postCounts"`
	Posts      []studyCohortPost   `json:"posts"`
}

type studyCohortIdentity struct {
	Pubkey    string `json:"pubkey"`
	Name      string `json:"name"`
	About     string `json:"about"`
	Website   string `json:"website"`
	AvatarURL string `json:"avatarUrl"`
}

type studyCohortFollow struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type studyCohortRelay struct {
	URL      string   `json:"url"`
	Kind     string   `json:"kind"`
	Users    []string `json:"users"`
	Own      bool     `json:"own"`
	Disabled bool     `json:"disabled"`
}

type studyCohortPost struct {
	ID           string   `json:"id"`
	Author       string   `json:"author"`
	Kind         int      `json:"kind"`
	Tags         []string `json:"tags"`
	Text         string   `json:"text"`
	Title        string   `json:"title,omitempty"`
	Location     string   `json:"location,omitempty"`
	Start        int64    `json:"start,omitempty"`
	End          int64    `json:"end,omitempty"`
	TargetID     string   `json:"targetId,omitempty"`
	TargetKind   int      `json:"targetKind,omitempty"`
	TargetAuthor string   `json:"targetAuthor,omitempty"`
	CreatedAt    int64    `json:"createdAt"`
	SeenOn       []string `json:"seenOn"`
}

// cohortParticipantNames resolves install IDs to the latest explicitly shared
// cohort display name without loading posts or relay provenance into admin views.
func (s *server) cohortParticipantNames(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT install_id, payload FROM study_cohort_snapshots
		 WHERE id IN (SELECT MAX(id) FROM study_cohort_snapshots GROUP BY install_id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]string{}
	for rows.Next() {
		var installID, raw string
		if err := rows.Scan(&installID, &raw); err != nil {
			return nil, err
		}
		var snapshot struct {
			Self studyCohortIdentity `json:"self"`
		}
		if json.Unmarshal([]byte(raw), &snapshot) != nil {
			continue
		}
		if name := strings.TrimSpace(snapshot.Self.Name); name != "" {
			names[installID] = name
		}
	}
	return names, rows.Err()
}

var studyPubkey = regexp.MustCompile(`^[0-9a-f]{64}$`)

func cohortText(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) > max {
		return s[:max]
	}
	return s
}

func cohortPubkey(s string) bool {
	return studyPubkey.MatchString(strings.ToLower(s))
}

func studyCohortContentKind(kind int) bool {
	switch kind {
	case 1, 6, 16, 1111, 31923:
		return true
	default:
		return false
	}
}

func normalizeStudyCohort(in *studyCohortSnapshot) (*studyCohortSnapshot, error) {
	if in == nil || !cohortPubkey(in.Self.Pubkey) {
		return nil, fmt.Errorf("cohort self pubkey required")
	}
	out := &studyCohortSnapshot{
		Self: studyCohortIdentity{
			Pubkey:    strings.ToLower(in.Self.Pubkey),
			Name:      cohortText(in.Self.Name, 160),
			About:     cohortText(in.Self.About, 4000),
			Website:   cohortText(in.Self.Website, 500),
			AvatarURL: cohortText(in.Self.AvatarURL, 1000),
		},
		Follows:    []studyCohortFollow{},
		Relays:     []studyCohortRelay{},
		PostCounts: map[string]int{},
		Posts:      []studyCohortPost{},
	}
	followSeen := map[string]bool{}
	for _, edge := range in.Follows {
		if len(out.Follows) >= 1000 {
			break
		}
		from, to := strings.ToLower(edge.From), strings.ToLower(edge.To)
		if !cohortPubkey(from) || !cohortPubkey(to) || from == to {
			continue
		}
		key := from + "\x00" + to
		if followSeen[key] {
			continue
		}
		followSeen[key] = true
		out.Follows = append(out.Follows, studyCohortFollow{From: from, To: to})
	}
	for _, relay := range in.Relays {
		if len(out.Relays) >= 200 {
			break
		}
		url := cohortText(relay.URL, 500)
		if url == "" {
			continue
		}
		clean := studyCohortRelay{
			URL: url, Kind: sanitizeToken(relay.Kind), Own: relay.Own,
			Disabled: relay.Disabled, Users: []string{},
		}
		for _, user := range relay.Users {
			if cohortPubkey(user) {
				clean.Users = append(clean.Users, strings.ToLower(user))
			}
		}
		out.Relays = append(out.Relays, clean)
	}
	for kind, count := range in.PostCounts {
		switch kind {
		case "1", "6", "16", "1111", "31923":
			out.PostCounts[kind] = clampStudyCount(count)
		}
	}
	postSeen := map[string]bool{}
	for _, post := range in.Posts {
		if len(out.Posts) >= 1000 {
			break
		}
		if !cohortPubkey(post.Author) || postSeen[post.ID] {
			continue
		}
		if !studyCohortContentKind(post.Kind) {
			continue
		}
		if len(post.ID) != 64 {
			continue
		}
		postSeen[post.ID] = true
		tags := []string{}
		for _, tag := range post.Tags {
			if tag = cohortText(tag, 128); tag != "" {
				tags = append(tags, tag)
			}
		}
		seenOn := []string{}
		for _, relay := range post.SeenOn {
			if relay = cohortText(relay, 500); relay != "" {
				seenOn = append(seenOn, relay)
			}
		}
		targetID, targetAuthor, targetKind := post.TargetID, strings.ToLower(post.TargetAuthor), post.TargetKind
		if len(targetID) != 64 || !cohortPubkey(targetAuthor) || (targetKind != 1 && targetKind != 31923) {
			targetID, targetAuthor, targetKind = "", "", 0
		}
		out.Posts = append(out.Posts, studyCohortPost{
			ID: post.ID, Author: strings.ToLower(post.Author), Kind: post.Kind,
			Tags: tags, Text: cohortText(post.Text, 20000),
			Title: cohortText(post.Title, 500), Location: cohortText(post.Location, 1000),
			Start: post.Start, End: post.End,
			TargetID: targetID, TargetAuthor: targetAuthor, TargetKind: targetKind,
			CreatedAt: post.CreatedAt, SeenOn: seenOn,
		})
	}
	return out, nil
}

func storeStudyCohort(ctx context.Context, tx *sql.Tx, installID string, ts int64, cohort *studyCohortSnapshot) error {
	payload, err := json.Marshal(cohort)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO study_cohort_snapshots (ts, install_id, payload) VALUES (?, ?, ?)`,
		ts, installID, string(payload))
	return err
}
