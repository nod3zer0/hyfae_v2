package rendezvous

import (
	"context"
	"math"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// participation.go is the read half of the participation ledger
// (relays-as-trackers ticket 05): the durable per-day buckets folded into
// 24h/7d/30d windows, the ratios the spec locks, and the
// seed/balanced/leech classification. The write half lives in the
// components that observe serving (the fulfiller's and backfill's
// participation sinks, the blob leg's widened recorder) and lands in the
// store through the composition root's one writer.
//
// The math is the spec's, stated once so every consumer reads the same
// shape:
//
//   - volume is damped with log1p — the 101st served item adds far less
//     than the first, which is what stops a volume flood from reading as
//     ten seeds' worth of participation;
//   - bytes convert to items at 4 KiB per item, the evidence floor's own
//     ratio (64 KiB or 16 items is one floor, so 64/16 = 4 KiB per item);
//   - the plane blend is 70% event / 20% blob / 10% relay help — the relay
//     share can never exceed a tenth of the score by construction, which
//     is the "coordination-help bonus capped at 25%" with margin, and the
//     displayed bonus repeats the cap explicitly;
//   - the window blend is 70% 24h / 30% 7d — yesterday outweighs the
//     week, and the 30d window exists for display, not for the score;
//   - the classification speaks only above the evidence floor (16 item
//     equivalents inside the 7d window, the score's widest input); below
//     it a peer stays neutral, no matter what a ratio of almost-nothing
//     to almost-nothing says.

// participationBytesPerItem converts bytes to item equivalents at the
// evidence floor's own ratio: 64 KiB counts like 16 items, so 1 item
// counts like 4 KiB.
const participationBytesPerItem = 4096

// participationMinimumEvidence is the smallest raw volume (item
// equivalents, 7d window) the classification will speak about.
const participationMinimumEvidence = 16

// Classification thresholds: a peer whose blended out/in ratio reaches
// 1.25 with the evidence to say so is a seed; below 0.8 it is a leech; in
// between, balanced.
const (
	participationSeedLine  = 1.25
	participationLeechLine = 0.8
)

// ParticipationRatioCeiling caps the serialized exchange ratio: JSON has
// no infinity, and a peer that served everything and took nothing reads
// as the cap, not as a protocol error.
const ParticipationRatioCeiling = 99.0

// ParticipationSide is one direction's raw counters for one window.
type ParticipationSide struct {
	Items    int64 `json:"items"`
	Bytes    int64 `json:"bytes"`
	Requests int64 `json:"requests"`
	Answered int64 `json:"answered"`
	Declined int64 `json:"declined"`
}

// volume is the side's raw item equivalents: items plus their byte
// equivalents at the floor's ratio. This is the display's volume and the
// evidence floor's input — the damped curve wraps it only inside the
// score.
func (s ParticipationSide) volume() float64 {
	return float64(s.Items) + float64(s.Bytes)/participationBytesPerItem
}

// add folds src into s, the counters additive the way the buckets are.
func (s *ParticipationSide) add(src ParticipationSide) {
	s.Items += src.Items
	s.Bytes += src.Bytes
	s.Requests += src.Requests
	s.Answered += src.Answered
	s.Declined += src.Declined
}

// ParticipationWindow is one window: both directions' raw counters and
// the two ratios the display reads.
type ParticipationWindow struct {
	Out ParticipationSide `json:"out"`
	In  ParticipationSide `json:"in"`
	// ServedRatio is out / (out + in): 1 is a pure seed, 0 a pure leech,
	// -1 when neither side moved anything.
	ServedRatio float64 `json:"servedRatio"`
	// ExchangeRatio is out / in, capped at ParticipationRatioCeiling.
	ExchangeRatio float64 `json:"exchangeRatio"`
}

// ParticipationPeer is one counterparty's participation readout.
type ParticipationPeer struct {
	Pubkey string `json:"pubkey"`
	// Day, Week and Month are the 24h, 7d and 30d windows.
	Day   ParticipationWindow `json:"day"`
	Week  ParticipationWindow `json:"week"`
	Month ParticipationWindow `json:"month"`
	// Classification is the blended verdict: "seed", "balanced", "leech",
	// or "" — neutral, the little-evidence answer.
	Classification string `json:"classification"`
	// RelayHelpBonus is the coordination plane's share of the blended
	// score, capped at a quarter.
	RelayHelpBonus float64 `json:"relayHelpBonus"`
}

// ParticipationResponse is `rendezvous.participation`'s answer: the local
// node's own totals plus one row per counterparty with observed exchange,
// peers sorted by pubkey for deterministic rendering.
type ParticipationResponse struct {
	Self  ParticipationPeer   `json:"self"`
	Peers []ParticipationPeer `json:"peers"`
}

// participationWindowBuckets is the three window edges as day strings.
// The bucket key sorts lexicographically, so a row belongs to a window
// when its day string is >= that window's edge; the windows nest, and the
// folding assigns each row to its narrowest window.
func participationWindowBuckets(now time.Time) (day, week, month string) {
	return repository.ParticipationDay(now),
		repository.ParticipationDay(now.Add(-7 * 24 * time.Hour)),
		repository.ParticipationDay(now.Add(-30 * 24 * time.Hour))
}

// participationDamped is the score's volume curve: log1p over the raw
// item equivalents, the diminishing-returns shape the spec locks.
func participationDamped(side ParticipationSide) float64 {
	return math.Log1p(side.volume())
}

// parseParticipationDay turns a bucket string back into its midnight, the
// window read's since bound.
func parseParticipationDay(day string) time.Time {
	t, err := time.Parse(repository.ParticipationDayLayout, day)
	if err != nil {
		return time.Time{}
	}
	return t
}

// handleParticipation folds the ledger into the response. Zero rows is a
// valid answer — a fresh account reads as all-neutral, not as an error,
// and a failed read degrades to the same empty shape (the net.state
// posture: half a snapshot still answers).
func (r *Rendezvous) handleParticipation(ctx context.Context, _ struct{}) (ParticipationResponse, error) {
	resp := ParticipationResponse{Peers: []ParticipationPeer{}}
	if r.participation == nil {
		return resp, nil
	}
	now := time.Now()
	day, week, month := participationWindowBuckets(now)
	rows, err := r.participation.Rows(ctx, parseParticipationDay(month))
	if err != nil {
		return resp, nil
	}

	// Fold: per peer × direction × plane, three window slots (day, week,
	// month). The plane split is what the score reads; the display sums
	// the planes back per direction.
	type bucketKey struct{ peer, direction, plane string }
	fold := make(map[bucketKey][3]ParticipationSide)
	for _, row := range rows {
		slot := participationSlot(row.Day, day, week, month)
		if slot < 0 {
			continue
		}
		k := bucketKey{row.Peer, row.Direction, row.Plane}
		w := fold[k]
		w[slot].Items += row.Items
		w[slot].Bytes += row.Bytes
		w[slot].Requests += row.Requests
		w[slot].Answered += row.Answered
		w[slot].Declined += row.Declined
		fold[k] = w
	}

	// Per peer: the three windows' out/in sides, then the blended scores
	// that classify.
	peers := make(map[string]*participationFold)
	for k := range fold {
		if _, ok := peers[k.peer]; !ok {
			peers[k.peer] = &participationFold{}
		}
	}
	for k, w := range fold {
		p := peers[k.peer]
		p.setSide(k.direction, k.plane, w)
	}

	out := make([]ParticipationPeer, 0, len(peers))
	for pubkey, pf := range peers {
		out = append(out, pf.peer(pubkey))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pubkey < out[j].Pubkey })
	resp.Peers = out

	// Self is the node's own balance: everything it served (every peer's
	// out side) against everything it consumed (every peer's in side).
	self := &participationFold{}
	for _, pf := range peers {
		self.absorb(pf)
	}
	resp.Self = self.peer("self")
	return resp, nil
}

// participationSlot names a row's narrowest window: 0 day, 1 week, 2
// month, -1 outside every window (the retention keeps them, the fold
// ignores them).
func participationSlot(rowDay, day, week, month string) int {
	switch {
	case rowDay >= day:
		return 0
	case rowDay >= week:
		return 1
	case rowDay >= month:
		return 2
	default:
		return -1
	}
}

// participationFold is one peer's folded ledger: per direction × plane,
// the three window slots. The peer's display and score both read from
// this, so the two can never disagree about what was observed.
type participationFold struct {
	// sides[direction][plane][slot].
	sides map[string]map[string][3]ParticipationSide
}

func (f *participationFold) side(direction, plane string) [3]ParticipationSide {
	if f.sides == nil {
		f.sides = make(map[string]map[string][3]ParticipationSide)
	}
	byPlane, ok := f.sides[direction]
	if !ok {
		byPlane = make(map[string][3]ParticipationSide)
		f.sides[direction] = byPlane
	}
	return byPlane[plane]
}

func (f *participationFold) setSide(direction, plane string, w [3]ParticipationSide) {
	if f.sides == nil {
		f.sides = make(map[string]map[string][3]ParticipationSide)
	}
	byPlane, ok := f.sides[direction]
	if !ok {
		byPlane = make(map[string][3]ParticipationSide)
		f.sides[direction] = byPlane
	}
	byPlane[plane] = w
}

// absorb folds another peer's fold into this one — the self row's whole
// sum, direction by direction, plane by plane, slot by slot.
func (f *participationFold) absorb(other *participationFold) {
	for direction, byPlane := range other.sides {
		for plane, w := range byPlane {
			mine := f.side(direction, plane)
			for slot := range w {
				mine[slot].add(w[slot])
			}
			f.setSide(direction, plane, mine)
		}
	}
}

// participationPlaneScore blends one direction's three planes at the
// spec's 70/20/10.
func participationPlaneScore(ev, blob, relay float64) float64 {
	return 0.70*ev + 0.20*blob + 0.10*relay
}

// directionScore is one direction's blended score: the plane-weighted
// damped volume per nested window, then the 70/30 window blend. Linearity
// makes this the plane blends' own 70/20/10 — one fold, one arithmetic.
func (f *participationFold) directionScore(direction string) float64 {
	planeScore := func(slot int) float64 {
		return participationPlaneScore(
			participationDamped(f.cumSide(direction, "event", slot)),
			participationDamped(f.cumSide(direction, "blob", slot)),
			participationDamped(f.cumSide(direction, "relay", slot)))
	}
	return 0.70*planeScore(0) + 0.30*planeScore(1)
}

// cumSide sums one direction × plane across the window's slots, the
// windows nest: the week's rows are the day's plus the rest of the week,
// the month's are the week's plus the rest of the month. slot 0 is the
// day alone, 1 the week to date, 2 the month to date.
func (f *participationFold) cumSide(direction, plane string, slot int) ParticipationSide {
	out := ParticipationSide{}
	w := f.side(direction, plane)
	for i := 0; i <= slot; i++ {
		out.add(w[i])
	}
	return out
}

// windowSide sums one direction's planes across the window's slots — the
// display's raw counters for one nested window.
func (f *participationFold) windowSide(direction string, slot int) ParticipationSide {
	out := ParticipationSide{}
	for _, plane := range []string{"event", "blob", "relay"} {
		out.add(f.cumSide(direction, plane, slot))
	}
	return out
}

// peer renders the fold into the response row: the three windows with
// their ratios, the blended classification, and the relay-help bonus.
func (f *participationFold) peer(pubkey string) ParticipationPeer {
	p := ParticipationPeer{Pubkey: pubkey}
	windows := []*ParticipationWindow{&p.Day, &p.Week, &p.Month}
	for slot := range windows {
		out := f.windowSide("out", slot)
		in := f.windowSide("in", slot)
		w := ParticipationWindow{Out: out, In: in, ServedRatio: -1, ExchangeRatio: 0}
		total := out.volume() + in.volume()
		if total > 0 {
			w.ServedRatio = out.volume() / total
			if in.volume() > 0 {
				w.ExchangeRatio = math.Min(out.volume()/in.volume(), ParticipationRatioCeiling)
			} else if out.volume() > 0 {
				w.ExchangeRatio = ParticipationRatioCeiling
			}
		}
		*windows[slot] = w
	}

	outBlend := f.directionScore("out")
	inBlend := f.directionScore("in")
	// The evidence floor reads the raw 7d volume, not the damped score:
	// the floor is about how much actually moved, and damping a small
	// number would only shrink it further.
	evidence := f.windowSide("out", 1).volume() + f.windowSide("in", 1).volume()
	switch {
	case evidence < participationMinimumEvidence:
		p.Classification = "" // neutral: little evidence stays little
	case inBlend <= 0 && outBlend > 0:
		p.Classification = "seed"
	case outBlend > 0:
		ratio := outBlend / inBlend
		switch {
		case ratio >= participationSeedLine:
			p.Classification = "seed"
		case ratio < participationLeechLine:
			p.Classification = "leech"
		default:
			p.Classification = "balanced"
		}
	case inBlend > 0:
		p.Classification = "leech"
	}

	// The relay-help bonus: the coordination plane's share of the peer's
	// blended volume, capped at a quarter, read off the 7d window (the
	// score's widest input). With the 10% plane weight the share cannot
	// reach the cap, but the cap is the spec's sentence, so the display
	// carries it explicitly.
	weekRelay := participationDamped(f.cumSide("out", "relay", 1)) +
		participationDamped(f.cumSide("in", "relay", 1))
	weekRest := participationDamped(f.cumSide("out", "event", 1)) +
		participationDamped(f.cumSide("in", "event", 1)) +
		participationDamped(f.cumSide("out", "blob", 1)) +
		participationDamped(f.cumSide("in", "blob", 1))
	p.RelayHelpBonus = 0
	if weekRest+weekRelay > 0 {
		p.RelayHelpBonus = math.Min(weekRelay/(weekRest+weekRelay), 0.25)
	}
	return p
}
