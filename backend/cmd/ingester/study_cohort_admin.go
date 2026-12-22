package main

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

type cohortPersonView struct {
	Key       string   `json:"key"`
	Pubkey    string   `json:"pubkey"`
	Name      string   `json:"name"`
	About     string   `json:"about"`
	Website   string   `json:"website"`
	AvatarURL string   `json:"avatarUrl"`
	InstallID string   `json:"installId"`
	Following []string `json:"following"`
	Followers []string `json:"followers"`
}

type cohortPostView struct {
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

type cohortTagView struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type cohortViewData struct {
	GeneratedAt int64              `json:"generatedAt"`
	People      []cohortPersonView `json:"people"`
	Posts       []cohortPostView   `json:"posts"`
	Tags        []cohortTagView    `json:"tags"`
}

func (s *server) handleAdminCohort(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, "admin_cohort.html", nil)
}

func (s *server) handleAdminCohortData(w http.ResponseWriter, r *http.Request) {
	s.writeCohortView(w, r)
}

func (s *server) handleAdminContent(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, "admin_content.html", nil)
}

func (s *server) handleAdminContentData(w http.ResponseWriter, r *http.Request) {
	s.writeCohortView(w, r)
}

func (s *server) writeCohortView(w http.ResponseWriter, r *http.Request) {
	data, err := s.cohortView(r)
	if err != nil {
		http.Error(w, "cohort data", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func (s *server) cohortView(r *http.Request) (cohortViewData, error) {
	data := cohortViewData{
		GeneratedAt: time.Now().Unix(),
		People:      []cohortPersonView{},
		Posts:       []cohortPostView{},
		Tags:        []cohortTagView{},
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT install_id, payload FROM study_cohort_snapshots
		 WHERE id IN (SELECT MAX(id) FROM study_cohort_snapshots GROUP BY install_id)`)
	if err != nil {
		return data, err
	}
	defer rows.Close()

	people := map[string]*cohortPersonView{}
	postSeen := map[string]bool{}
	tagCounts := map[string]int{}
	for rows.Next() {
		var installID, raw string
		if err := rows.Scan(&installID, &raw); err != nil {
			return data, err
		}
		var snapshot studyCohortSnapshot
		if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
			continue
		}
		self := snapshot.Self
		person := people[self.Pubkey]
		if person == nil {
			person = &cohortPersonView{
				Key: self.Pubkey, Pubkey: self.Pubkey,
				Following: []string{}, Followers: []string{},
			}
			people[self.Pubkey] = person
		}
		// A later self snapshot upgrades a previously discovered contact;
		// never replace its already collected relationship edges.
		person.Name = self.Name
		person.About = self.About
		person.Website = self.Website
		person.AvatarURL = self.AvatarURL
		person.InstallID = installID
		for _, edge := range snapshot.Follows {
			if edge.From == self.Pubkey && !containsString(person.Following, edge.To) {
				person.Following = append(person.Following, edge.To)
			}
			if edge.To == self.Pubkey && !containsString(person.Followers, edge.From) {
				person.Followers = append(person.Followers, edge.From)
			}
			// Include named participants and known contacts in the people index.
			for _, pubkey := range []string{edge.From, edge.To} {
				if people[pubkey] == nil {
					people[pubkey] = &cohortPersonView{
						Key: pubkey, Pubkey: pubkey, Name: "",
						Following: []string{}, Followers: []string{},
					}
				}
			}
			if !containsString(people[edge.From].Following, edge.To) {
				people[edge.From].Following = append(people[edge.From].Following, edge.To)
			}
			if !containsString(people[edge.To].Followers, edge.From) {
				people[edge.To].Followers = append(people[edge.To].Followers, edge.From)
			}
		}
		for _, post := range snapshot.Posts {
			if postSeen[post.ID] {
				continue
			}
			postSeen[post.ID] = true
			data.Posts = append(data.Posts, cohortPostView(post))
			for _, tag := range post.Tags {
				tagCounts[tag]++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return data, err
	}
	for _, person := range people {
		sort.Strings(person.Following)
		sort.Strings(person.Followers)
		data.People = append(data.People, *person)
	}
	sort.Slice(data.People, func(i, j int) bool {
		a, b := strings.ToLower(data.People[i].Name), strings.ToLower(data.People[j].Name)
		if a == b {
			return data.People[i].Pubkey < data.People[j].Pubkey
		}
		if a == "" {
			return false
		}
		if b == "" {
			return true
		}
		return a < b
	})
	sort.Slice(data.Posts, func(i, j int) bool {
		if data.Posts[i].CreatedAt == data.Posts[j].CreatedAt {
			return data.Posts[i].ID < data.Posts[j].ID
		}
		return data.Posts[i].CreatedAt > data.Posts[j].CreatedAt
	})
	for tag, count := range tagCounts {
		data.Tags = append(data.Tags, cohortTagView{Name: tag, Count: count})
	}
	sort.Slice(data.Tags, func(i, j int) bool {
		if data.Tags[i].Count == data.Tags[j].Count {
			return data.Tags[i].Name < data.Tags[j].Name
		}
		return data.Tags[i].Count > data.Tags[j].Count
	})
	return data, nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
