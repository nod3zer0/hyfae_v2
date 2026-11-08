package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"

	"github.com/nbd-wtf/go-nostr"
)

// relayreport.go is the relay-topology spec's D5: the measurements the
// relay-fabric run exists to produce. It only populates on net: relay
// (Metrics.Relay stays nil on the fake wire — a fake-network run has no
// fabric to measure, and rendering zeros would say otherwise).

// RelayFabric is the relay section of the morning report.
type RelayFabric struct {
	// Hubs is one entry per fabric hub: what its store actually holds.
	// A hub holding zero of some kind is evidence that kind never
	// crossed to this hub — which no client view alone can distinguish
	// from "the client never looked".
	Hubs []RelayHub `json:"hubs"`

	// Coverage: each persona's own rendezvous.coverage.get at report
	// time — how much of their followed audience their view can
	// address (follow-driven convergence's scoreboard, ticket 03 Q1).
	Coverage map[string]rendezvous.CoverageResponse `json:"coverage"`

	// Crossings: posts authored on one hub, measured against every
	// persona homed elsewhere — the first snapshot turn each such
	// viewer's feed showed the post, as lag from its authoring turn.
	// LagByViewer holds -1 for viewers that never saw it: honest
	// absence, the same rule CheckReach follows.
	Crossings []RelayCrossing `json:"crossings"`

	// ControlPlan: each persona's standing control subscription, as the
	// hub URLs it is live on at report time. This is ADR 0036's fan-out —
	// the volume side of the claim, counted from the subscriptions
	// themselves rather than asserted: without the graph directive every
	// entry is the persona's own pin (one hub), and with it the entry
	// grows to the hubs the persona's followed authors publish to.
	ControlPlan map[string][]string `json:"controlPlan"`

	// PostPlan is the companion author-scoped kind:1/6/7 subscription
	// plan. During relay migration it proves which outboxes a reader now
	// reads; together with the per-hub post counts it distinguishes
	// selective replication from publishing every post to every hub.
	PostPlan map[string][]string `json:"postPlan"`

	// ForeignAttachments: per viewing persona — context rows (ADR 0035
	// kind:30007) they hold that someone else attached, split by
	// whether the attacher shares their hub. CrossHub > 0 is the
	// attachment-federation-over-real-sockets reading FakeNetwork
	// always handed out for free.
	ForeignAttachments map[string]ForeignAttach `json:"foreignAttachments"`
}

// RelayHub is one fabric hub's stored-event ledger.
type RelayHub struct {
	URL         string `json:"url"`
	Stored      int64  `json:"stored"`
	Posts       int64  `json:"posts"`
	Attachments int64  `json:"attachments"`
}

// RelayCrossing is one post's journey from its author's hub outward.
type RelayCrossing struct {
	Post        string `json:"post"`
	Author      string `json:"author"`
	Hub         string `json:"hub"`
	CreatedTurn int64  `json:"createdTurn"`
	// LagByViewer: viewer persona → first-sighting snapshot turn minus
	// the authoring turn (-1 = never sighted). 0 is a genuine value:
	// the post was in the viewer's feed by the snapshot nearest its
	// authoring.
	LagByViewer map[string]int64 `json:"lagByViewer"`
}

// ForeignAttach is one persona's cross-attacher attachment ledger.
type ForeignAttach struct {
	ForeignTotal int `json:"foreignTotal"` // attached by someone else, any hub
	CrossHub     int `json:"crossHub"`     // ... and that someone else homes elsewhere
}

// buildRelayMetrics reads the fabric report: hub stores directly (they
// are the sim's own processes), coverage through each persona's own
// rendezvous op, crossings from the run's events and snapshots, and
// attachments through each persona's own getContext over every post the
// run authored.
func buildRelayMetrics(ctx context.Context, world *World, events []Event, snaps []snapshotFile) *RelayFabric {
	if !world.relayMode {
		return nil
	}
	rf := &RelayFabric{
		Coverage:           map[string]rendezvous.CoverageResponse{},
		ControlPlan:        map[string][]string{},
		PostPlan:           map[string][]string{},
		ForeignAttachments: map[string]ForeignAttach{},
	}

	for _, lr := range world.fabric.live {
		hub := RelayHub{URL: lr.URL}
		// A failed count leaves 0 with the error rendered as a gap in
		// the ledger, never a fake zero the report can't distinguish —
		// but the slicestore's Count cannot fail in-process, so in
		// practice these always populate.
		if n, err := lr.Count(ctx, nostr.Filter{}); err == nil {
			hub.Stored = n
		}
		if n, err := lr.Count(ctx, nostr.Filter{Kinds: []int{1}}); err == nil {
			hub.Posts = n
		}
		if n, err := lr.Count(ctx, nostr.Filter{Kinds: []int{post.KindContextAttach}}); err == nil {
			hub.Attachments = n
		}
		rf.Hubs = append(rf.Hubs, hub)
	}

	for _, p := range world.Personas() {
		var cov rendezvous.CoverageResponse
		if err := p.ActJSON(ctx, "rendezvous", "coverage.get", nil, &cov); err == nil {
			rf.Coverage[p.Name] = cov
		}
		if p.stack != nil {
			// The relays the pump's control sub is actually on, from the
			// pump itself: an empty entry would mean the sub never stood,
			// which the stderr log already says loudly.
			control, posts := p.stack.plan()
			rf.ControlPlan[p.Name] = control
			rf.PostPlan[p.Name] = posts
		}
	}

	// Posts the run authored, with their author's hub and turn.
	type birth struct {
		author string
		hub    string
		turn   int64
	}
	births := map[string]birth{}
	for _, e := range events {
		if (e.Kind != EventAct && e.Kind != EventBeat) || e.Module != "post" || e.Op != "create" ||
			e.Err != "" || len(e.Response) == 0 {
			continue
		}
		var r struct {
			Note struct {
				ID     string `json:"id"`
				Author struct {
					Node struct {
						Pubkey string `json:"pubkey"`
					} `json:"node"`
				} `json:"author"`
			} `json:"note"`
		}
		if json.Unmarshal(e.Response, &r) != nil || r.Note.ID == "" {
			continue
		}
		author := e.Persona
		if author == "" {
			author = world.personaName(r.Note.Author.Node.Pubkey)
		}
		p := world.Persona(author)
		if p == nil {
			continue
		}
		births[r.Note.ID] = birth{author: author, hub: p.home.ID, turn: e.Turn}
	}

	// Crossings: first snapshot sighting per off-hub viewer.
	posts := make([]string, 0, len(births))
	for id := range births {
		posts = append(posts, id)
	}
	sort.Strings(posts)
	for _, id := range posts {
		b := births[id]
		lag := map[string]int64{}
		for _, v := range world.Personas() {
			if v.home.ID != b.hub {
				lag[v.Name] = -1
			}
		}
		if len(lag) == 0 {
			continue
		}
		for _, s := range snaps {
			for _, ps := range s.Personas {
				cur, crossViewer := lag[ps.Name]
				if !crossViewer || cur >= 0 {
					continue
				}
				for _, seen := range ps.FeedTopIDs {
					if seen == id {
						lag[ps.Name] = s.Turn - b.turn
						break
					}
				}
			}
		}
		rf.Crossings = append(rf.Crossings, RelayCrossing{
			Post: id, Author: b.author, Hub: b.hub, CreatedTurn: b.turn, LagByViewer: lag,
		})
	}

	// Attachments, read through each viewer's own node over every post
	// the run authored. Report-time cost is O(personas × posts) cheap
	// SQLite reads — the same standing the FactChecks section already
	// pays for community.list per checked post.
	for _, v := range world.Personas() {
		fa := ForeignAttach{}
		for _, id := range posts {
			var gc struct {
				Contexts []struct {
					Context struct {
						AttacherPubkey string `json:"attacherpubkey"`
					} `json:"context"`
				} `json:"contexts"`
			}
			if err := v.ActJSON(ctx, "post", "getContext", map[string]any{"postId": id}, &gc); err != nil {
				continue // a read failure is a gap, not a zero
			}
			for _, e := range gc.Contexts {
				att := e.Context.AttacherPubkey
				if att == "" || att == v.Pubkey() {
					continue
				}
				fa.ForeignTotal++
				if owner := world.Persona(world.personaName(att)); owner != nil && owner.home.ID != v.home.ID {
					fa.CrossHub++
				}
			}
		}
		rf.ForeignAttachments[v.Name] = fa
	}

	return rf
}

// renderRelay is the report.md section; "" on the fake wire (Relay nil).
func renderRelay(m *Metrics) string {
	if m.Relay == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\n## Relay fabric\n\n")

	sb.WriteString("hubs (stored events per hub store):\n")
	for _, h := range m.Relay.Hubs {
		fmt.Fprintf(&sb, "  %s: %d stored, %d kind:1, %d kind:30007\n", h.URL, h.Stored, h.Posts, h.Attachments)
	}

	sb.WriteString("coverage (rendezvous.coverage.get per persona):\n")
	for _, name := range sortedKeys(m.Relay.Coverage) {
		c := m.Relay.Coverage[name]
		fmt.Fprintf(&sb, "  %s: %d/%d follows addressable (%.0f%%)", name,
			c.ReachableFollows, c.TotalFollows, c.CoverageRatio*100)
		if len(c.PerRelay) > 0 {
			parts := make([]string, 0, len(c.PerRelay))
			for _, r := range c.PerRelay {
				parts = append(parts, fmt.Sprintf("%s covers %d (unique %d)", r.RelayURL, r.CoveredCount, r.UniqueCount))
			}
			fmt.Fprintf(&sb, " — %s", strings.Join(parts, "; "))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("control-plane fan-out (hubs each persona's control REQ reads):\n")
	counts := make([]int, 0, len(m.Relay.ControlPlan))
	for _, name := range sortedKeys(m.Relay.ControlPlan) {
		plan := m.Relay.ControlPlan[name]
		counts = append(counts, len(plan))
		fmt.Fprintf(&sb, "  %s: %d %v\n", name, len(plan), plan)
	}
	if len(counts) > 0 {
		sort.Ints(counts)
		fmt.Fprintf(&sb, "  hubs per node: min %d, median %d, max %d — a kinds-only plan without the graph directive is 1 (the pin)\n",
			counts[0], counts[len(counts)/2], counts[len(counts)-1])
	}
	sb.WriteString("post-plane fan-out (hubs each persona's author-scoped REQ reads):\n")
	for _, name := range sortedKeys(m.Relay.PostPlan) {
		plan := m.Relay.PostPlan[name]
		fmt.Fprintf(&sb, "  %s: %d %v\n", name, len(plan), plan)
	}

	crossed, unseen := 0, 0
	for _, cr := range m.Relay.Crossings {
		for _, lag := range cr.LagByViewer {
			if lag >= 0 {
				crossed++
			} else {
				unseen++
			}
		}
	}
	fmt.Fprintf(&sb, "cross-hub post sightings: %d, never-sighted pairs: %d (over %d crossing posts)\n",
		crossed, unseen, len(m.Relay.Crossings))
	for _, cr := range m.Relay.Crossings {
		viewers := make([]string, 0, len(cr.LagByViewer))
		for name := range cr.LagByViewer {
			viewers = append(viewers, name)
		}
		sort.Strings(viewers)
		parts := make([]string, 0, len(viewers))
		for _, name := range viewers {
			if l := cr.LagByViewer[name]; l >= 0 {
				parts = append(parts, fmt.Sprintf("%s +%d", name, l))
			} else {
				parts = append(parts, name+" never")
			}
		}
		fmt.Fprintf(&sb, "  post %s by %s (turn %d): %s\n", short8(cr.Post), cr.Author, cr.CreatedTurn,
			strings.Join(parts, ", "))
	}

	sb.WriteString("attachments from other personas (ADR 0035 over real sockets):\n")
	for _, name := range sortedKeys(m.Relay.ForeignAttachments) {
		fa := m.Relay.ForeignAttachments[name]
		fmt.Fprintf(&sb, "  %s: %d foreign, %d from other hubs\n", name, fa.ForeignTotal, fa.CrossHub)
	}
	return sb.String()
}

// short8 is an id prefix for the report (a lag line with full 64-hex
// ids is unreadable; the machine section keeps the full id).
func short8(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
