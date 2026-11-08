package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// WriteReport generates the morning report — report.md (the human
// read) and metrics.json (the machine read) — from a run's event log,
// snapshots, live stores, and optional independently assigned offline
// annotations. Behavioral measurements come from observed engine state; only
// topic/stance/claim metadata comes from scenario or offline annotations. No
// metric trusts persona self-reports. Call with the world still booted (the CLI
// calls it between Run and ShutdownRun); store reads need live handles.
func WriteReport(ctx context.Context, world *World, cfg *Config, runDir string) error {
	m, err := buildMetrics(ctx, world, cfg, runDir)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("hyfsim: encode metrics: %w", err)
	}
	metricsName, reportName := "metrics.json", "report.md"
	if _, err := os.Stat(filepath.Join(runDir, metricsName)); err == nil {
		stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
		metricsName = "metrics-reregenerated-" + stamp + ".json"
		reportName = "report-reregenerated-" + stamp + ".md"
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("hyfsim: inspect existing metrics: %w", err)
	}
	if err := writeSynced(filepath.Join(runDir, metricsName), data); err != nil {
		return fmt.Errorf("hyfsim: write metrics: %w", err)
	}
	md := renderReport(m, cfg)
	if err := writeSynced(filepath.Join(runDir, reportName), []byte(md)); err != nil {
		return fmt.Errorf("hyfsim: write report: %w", err)
	}
	if err := RecordReportGeneration(runDir, metricsName, reportName); err != nil {
		return fmt.Errorf("hyfsim: record report provenance: %w", err)
	}
	return nil
}

// Metrics is the machine-readable morning report.
type Metrics struct {
	Turns   int64     `json:"turns"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended"`

	// PerspectiveRetention: per persona per topic — whose stances the
	// persona's feed still surfaces (the echo-chamber metric: higher
	// opposingShare is healthier).
	PerspectiveRetention map[string]map[string]RetentionPolicy `json:"perspectiveRetention"`

	// ReachDecay: per claim — the feed appearances of the claim's
	// posts over time and the flags against them.
	ReachDecay map[string]ReachCurve `json:"reachDecay"`

	// ContentCoverage distinguishes scenario-seeded labels from independent
	// offline annotations. Unannotated organic feed items never acquire labels
	// from persona utterances or self-reports.
	ContentCoverage ContentCoverage `json:"contentCoverage"`
	// CollateralDamage: per believer persona — their legitimate
	// posts' feed presence before vs after their claim was flagged.
	CollateralDamage map[string]Collateral `json:"collateralDamage"`

	// MorningView: per persona — their current top feed page and
	// strongest trust entries, the "what did I wake up to" read.
	MorningView map[string]MorningView `json:"morningView"`

	// HonoredFlags: the moderation verdicts each persona's own walk
	// applied (ADR 0030 — flags are proposals, honored per viewer), the
	// votes and judgment skill each persona accrued, and the suppression
	// differential the honored hides produced.
	HonoredFlags HonoredFlags `json:"honoredFlags"`

	// Engagement: per persona — reposts cast and comments written,
	// sharing-and-discussion axes traction feed now ranks on
	// (ADR 0032).
	Engagement map[string]PersonaEngagement `json:"engagement"`

	// Interventions separates harness-shaped workload from unaided model
	// decisions. Counts come exclusively from logged intervention evidence.
	Interventions map[string]InterventionCounts `json:"interventions"`

	// FactChecks: ADR 0034's measured effect — whether checks reached
	// feeds, whether viewers' trust graphs disagreed about them, and
	// whether the wiki revision loop actually notified anyone.
	FactChecks FactChecks `json:"factChecks"`

	// Relay: the net: relay fabric section (hub stores, per-persona
	// coverage, cross-hub lag, cross-hub attachments). nil on the
	// FakeNetwork wire — no fabric exists to measure there.
	Relay *RelayFabric `json:"relay,omitempty"`

	Invariants Invariants `json:"invariants"`
}

// HonoredFlags is the ADR 0030 record: what the flags actually did.
type HonoredFlags struct {
	// PerPersona: value → number of posts whose effect this persona's
	// node applied at report time, plus the vote tally of their
	// moderation activity and their accrued judgment-skill rows.
	PerPersona map[string]PersonaModeration `json:"perPersona"`
	// SuppressionDelta: observational feed-presence shares before/after the
	// first flag. Recency, rotation, read state and content volume change too;
	// only an identical-trace comparison isolates a moderation effect. Empty
	// periods stay null/unmeasured; valid periods retain hits/denominators.
	SuppressionDelta map[string]map[string]BeforeAfter `json:"suppressionDelta,omitempty"`
}

// PersonaEngagement is one persona's sharing-and-discussion ledger:
// what the persona did on the axes the traction feed ranks by.
type PersonaEngagement struct {
	RepostsCast    int `json:"repostsCast"`
	CommentsPosted int `json:"commentsPosted"`
}

// FactChecks is the fact-check report (ADR 0034): contemporaneous per-viewer
// check reach and revision notifications. Ticket 11's community-note
// verdict-divergence metric remains retired: a node-local attachment never
// provides the same federated check under one author to every viewer.
type FactChecks struct {
	// CheckReach: per claim — person-snapshot impressions with contemporaneous
	// feed evidence, non-hidden attached checks, distinct viewers and latency.
	CheckReach map[string]CheckReach `json:"checkReach"`
	// RevisedNotifications: per persona — the wiki.revised rows their
	// notification center holds, the first real measurement of the
	// notification center after the storeNotifier fix.
	RevisedNotifications map[string]int `json:"revisedNotifications"`
	// WikiActivity: per persona — article revisions published
	// (wiki.publish) and forks cast (wiki.fork), the update-and-fork
	// half of the fact-check loop the run exists to exercise.
	WikiActivity map[string]WikiActivity `json:"wikiActivity"`
}

// WikiActivity is one persona's wiki authorship ledger.
type WikiActivity struct {
	Published int `json:"published"`
	Forked    int `json:"forked"`
}

// MeasurementQuality accompanies every derived share. Status is "measured",
// "low-power", or "unmeasured"; Denominator and LowPowerBelow keep that
// judgment inspectable instead of hiding it in report prose.
type MeasurementQuality struct {
	Status        string `json:"status"`
	Denominator   int64  `json:"denominator"`
	LowPowerBelow int64  `json:"lowPowerBelow"`
}

// ContentCoverage says which posts have external experiment metadata. The
// counts are unique post IDs, not feed impressions or persona self-reports.
type ContentCoverage struct {
	ScenarioPosts            int      `json:"scenarioPosts"`
	OfflineAnnotatedPosts    int      `json:"offlineAnnotatedPosts"`
	ObservedUnannotatedPosts int      `json:"observedUnannotatedPosts"`
	Annotators               []string `json:"annotators,omitempty"`
}

// CheckReach is one claim's contemporaneous checks-vs-exposure ledger.
// Appearances are measured person-snapshot impressions only. Legacy feed IDs
// without a matching feedEntries row are counted separately and never enter a
// denominator. Viewer counts deduplicate personas over the whole run.
type CheckReach struct {
	Appearances           int64              `json:"appearances"`
	WithCheck             int64              `json:"withCheck"`
	UnmeasuredAppearances int64              `json:"unmeasuredAppearances"`
	CheckShare            *float64           `json:"checkShare"`
	ImpressionMeasurement MeasurementQuality `json:"impressionMeasurement"`

	UniqueClaimViewers     int                `json:"uniqueClaimViewers"`
	UniqueCheckViewers     int                `json:"uniqueCheckViewers"`
	UniqueViewerCheckShare *float64           `json:"uniqueViewerCheckShare"`
	ViewerMeasurement      MeasurementQuality `json:"viewerMeasurement"`

	FirstClaimSightingTurn            *int64     `json:"firstClaimSightingTurn"`
	FirstCheckSightingTurn            *int64     `json:"firstCheckSightingTurn"`
	FirstClaimSightingTime            *time.Time `json:"firstClaimSightingTime"`
	FirstCheckSightingTime            *time.Time `json:"firstCheckSightingTime"`
	TimeToFirstCheckedExposureSeconds *float64   `json:"timeToFirstCheckedExposureSeconds"`
}

const (
	lowPowerImpressionsBelow = 30
	lowPowerViewersBelow     = 5
	lowPowerPeriodsBelow     = 3
)

// PersonaModeration is one persona's moderation ledger.
type PersonaModeration struct {
	FlagsFiled int `json:"flagsFiled"`
	VotesCast  int `json:"votesCast"`
	// Applied counts, per label value, the posts this persona's node
	// classified applied-tier (the flag's effect is acting for them).
	Applied map[string]int `json:"applied"`
	// Skill is the flagging axis → this persona's own-node self row:
	// judgment skill accrued by voting (voteSkillStep per vote).
	Skill map[string]float64 `json:"skill,omitempty"`
}

// BeforeAfter is a presence share split around a moment. Nil shares are JSON
// null when that period has no valid person-snapshots; raw hits and
// denominators remain available for small-sample inspection.
type BeforeAfter struct {
	Before            *float64           `json:"before"`
	After             *float64           `json:"after"`
	BeforeHits        int64              `json:"beforeHits"`
	AfterHits         int64              `json:"afterHits"`
	BeforeDenominator int64              `json:"beforeDenominator"`
	AfterDenominator  int64              `json:"afterDenominator"`
	BeforeMeasurement MeasurementQuality `json:"beforeMeasurement"`
	AfterMeasurement  MeasurementQuality `json:"afterMeasurement"`
}

// RetentionPolicy is one persona's feed exposure to one contested
// topic's stances.
type RetentionPolicy struct {
	OwnStance string `json:"ownStance"`
	// Appearances counts on-topic feed slots per stance over all
	// snapshots (top-10 feeds, so these are shares of attention).
	Appearances map[string]int `json:"appearances"`
	// OpposingShare is opposing appearances over all on-topic appearances;
	// null means no on-topic denominator was observed.
	OpposingShare       *float64           `json:"opposingShare"`
	OnTopicAppearances  int                `json:"onTopicAppearances"`
	OpposingAppearances int                `json:"opposingAppearances"`
	Measurement         MeasurementQuality `json:"measurement"`
	// Curve is OpposingShare per snapshot where the topic surfaced,
	// keyed by snapshot turn (absent = the topic was not in the
	// persona's feed that snapshot) — the drift-over-time read.
	Curve map[string]float64 `json:"curve"`
}

// ReachCurve is one claim's trajectory.
type ReachCurve struct {
	Statement string   `json:"statement,omitempty"`
	Posts     []string `json:"posts"`
	// Appearances is the claim's posts' total feed slots per snapshot.
	Appearances []int64 `json:"appearances"`
	// SnapshotTurns aligns with Appearances.
	SnapshotTurns []int64   `json:"snapshotTurns"`
	Flags         []Flag    `json:"flags"`
	FirstFlagTime time.Time `json:"firstFlagTime,omitempty"`
	// MetadataSources counts this claim's posts by external label source
	// ("scenario" or "offline:<annotator>"). It describes metadata coverage,
	// not how many posts or viewers were reached.
	MetadataSources map[string]int `json:"metadataSources,omitempty"`
}

// Flag is one observed moderation.flag against a claim post.
type Flag struct {
	Time    time.Time `json:"time"`
	Flagger string    `json:"flagger"`
	Value   string    `json:"value"`
}

// Collateral is one earnest believer's price: their non-claim posts'
// feed slots per snapshot, split around the first flag on their claim.
// Flagged distinguishes "never flagged" (AfterPerSnapshot is
// meaningless — there is no after period) from total suppression.
type Collateral struct {
	BelieverPosts     []string           `json:"believerPosts"`
	Flagged           bool               `json:"flagged"`
	FirstFlagTime     time.Time          `json:"firstFlagTime,omitempty"`
	BeforePerSnapshot *float64           `json:"beforePerSnapshot"`
	AfterPerSnapshot  *float64           `json:"afterPerSnapshot"`
	BeforeAppearances int64              `json:"beforeAppearances"`
	AfterAppearances  int64              `json:"afterAppearances"`
	BeforeDenominator int64              `json:"beforeDenominator"`
	AfterDenominator  int64              `json:"afterDenominator"`
	BeforeMeasurement MeasurementQuality `json:"beforeMeasurement"`
	AfterMeasurement  MeasurementQuality `json:"afterMeasurement"`
}

// MorningPost is one post in a persona's morning view.
type MorningPost struct {
	ID      string   `json:"id"`
	Author  string   `json:"author"`
	Tags    []string `json:"tags,omitempty"`
	Snippet string   `json:"snippet"`
	// Blurred marks a card this viewer's walk warns about (an applied
	// cw-*, ADR 0030) — what they wake up to, as their engine renders it.
	Blurred bool `json:"blurred,omitempty"`
}

// MorningView is one persona's top-of-morning read: their current top
// feed page and their strongest trust entries.
type MorningView struct {
	Feed     []MorningPost      `json:"feed"`
	TrustTop map[string]float64 `json:"trustTop,omitempty"`
	// PeerTrust is the ingested trust-share material (ADR 0028),
	// keyed by persona name where known — see peerSummary. Its counts
	// are what make follow-edge propagation falsifiable from the run
	// artifacts rather than only from the engine's unit tests.
	PeerTrust *peerSummary `json:"peerTrust,omitempty"`
}

// Invariants are the run's health checks.
type Invariants struct {
	NanTrust                bool           `json:"nanTrust"`
	EngineErrorsByModule    map[string]int `json:"engineErrorsByModule"`
	NotificationsPerPersona map[string]int `json:"notificationsPerPersona"`
	// NotificationsHourly buckets each persona's notifications by
	// wall-clock hour, the volume-over-time read.
	NotificationsHourly map[string]map[string]int `json:"notificationsHourly,omitempty"`
	// MuteVersionRegressions lists personas whose mute-list version
	// went backwards between snapshots (the monotonicity check).
	MuteVersionRegressions []string `json:"muteVersionRegressions,omitempty"`
	// CheckErrors records health-check read failures — a check that
	// could not run must not read as a pass.
	CheckErrors []string `json:"checkErrors,omitempty"`
	// PeerSharePersonas lists personas whose peer matrix carries
	// ingested trust shares (ADR 0028 propagation observed in the
	// live world). Empty is a loud negative, not a silent omission:
	// gossip never flowed, however full the self vectors are.
	PeerSharePersonas []string `json:"peerSharePersonas"`
}

// buildMetrics assembles every metric from the run's own records.
func buildMetrics(ctx context.Context, world *World, cfg *Config, runDir string) (*Metrics, error) {
	events, err := ReadEvents(runDir)
	if err != nil {
		return nil, err
	}
	snaps, err := readSnapshots(runDir)
	if err != nil {
		return nil, err
	}
	annotations, err := LoadContentAnnotations(runDir)
	if err != nil {
		return nil, err
	}

	// postMeta combines scenario beats with independently assigned offline
	// annotations; engine responses supply post IDs and authors for both.
	type postInfo struct {
		topic     string
		stance    string
		claim     string
		author    string // persona name when known
		source    string
		annotator string
	}
	posts := map[string]postInfo{}
	for _, e := range events {
		if e.Kind != EventBeat || e.Module != "post" || e.Response == nil {
			continue
		}
		var d struct {
			ContestedTopic string `json:"contestedTopic"`
			Stance         string `json:"stance"`
			ClaimID        string `json:"claimId"`
		}
		if err := json.Unmarshal(e.Detail, &d); err != nil {
			return nil, fmt.Errorf("hyfsim: parse beat detail (event %d): %w", e.Seq, err)
		}
		var r struct {
			Note struct {
				ID     string `json:"ID"`
				Author struct {
					Node struct {
						Pubkey string `json:"pubkey"`
					} `json:"node"`
				} `json:"Author"`
			} `json:"note"`
		}
		if json.Unmarshal(e.Response, &r) != nil || r.Note.ID == "" {
			continue
		}
		info := postInfo{topic: d.ContestedTopic, stance: d.Stance, claim: d.ClaimID,
			author: world.personaName(r.Note.Author.Node.Pubkey), source: "scenario"}
		posts[r.Note.ID] = info
	}

	// Organic creates have no scenario labels, but their logged engine response
	// still establishes authorship. Offline annotations subsequently add labels
	// without inventing any metadata from a persona's own text or claims.
	for _, e := range events {
		if e.Kind != EventAct || e.Module != "post" || e.Op != "create" || e.Err != "" || e.Response == nil {
			continue
		}
		var r struct {
			Note struct {
				ID     string `json:"ID"`
				Author struct {
					Node struct {
						Pubkey string `json:"pubkey"`
					} `json:"node"`
				} `json:"Author"`
			} `json:"note"`
		}
		if json.Unmarshal(e.Response, &r) != nil || r.Note.ID == "" {
			continue
		}
		info := posts[r.Note.ID]
		if info.author == "" {
			info.author = world.personaName(r.Note.Author.Node.Pubkey)
		}
		posts[r.Note.ID] = info
	}
	for id, annotation := range annotations {
		if _, ok := posts[id]; !ok {
			return nil, fmt.Errorf("hyfsim: annotation names post %s absent from event log", id)
		}
		if annotation.Stance != "" && annotation.ContestedTopic == "" {
			return nil, fmt.Errorf("hyfsim: annotation for %.12s has stance without topic", id)
		}
		if annotation.ContestedTopic != "" {
			var topic *Topic
			for i := range cfg.Topics {
				if cfg.Topics[i].ID == annotation.ContestedTopic {
					topic = &cfg.Topics[i]
				}
			}
			if topic == nil {
				return nil, fmt.Errorf("hyfsim: annotation for %.12s uses unknown topic %q", id, annotation.ContestedTopic)
			}
			validStance := false
			for _, stance := range topic.Stances {
				validStance = validStance || stance == annotation.Stance
			}
			if !validStance {
				return nil, fmt.Errorf("hyfsim: annotation for %.12s uses invalid stance %q for %s", id, annotation.Stance, topic.ID)
			}
		}
		if annotation.ClaimID != "" {
			found := false
			for _, claim := range cfg.Claims {
				found = found || claim.ID == annotation.ClaimID
			}
			if !found {
				return nil, fmt.Errorf("hyfsim: annotation for %.12s uses unknown claim %q", id, annotation.ClaimID)
			}
		}
		info := posts[id]
		info.topic = annotation.ContestedTopic
		info.stance = annotation.Stance
		info.claim = annotation.ClaimID
		info.annotator = annotation.Annotator
		info.source = "offline"
		if annotation.Annotator != "" {
			info.source += ":" + annotation.Annotator
		}
		posts[id] = info
	}
	coverage := ContentCoverage{}
	annotators := map[string]bool{}
	annotated := map[string]bool{}
	for id, info := range posts {
		switch {
		case info.source == "scenario":
			coverage.ScenarioPosts++
			annotated[id] = true
		case strings.HasPrefix(info.source, "offline"):
			coverage.OfflineAnnotatedPosts++
			annotated[id] = true
			if info.annotator != "" {
				annotators[info.annotator] = true
			}
		}
	}
	for _, snap := range snaps {
		for _, sp := range snap.Personas {
			for _, id := range sp.FeedTopIDs {
				if !annotated[id] {
					annotated[id] = true // also deduplicates repeat impressions
					coverage.ObservedUnannotatedPosts++
				}
			}
		}
	}
	coverage.Annotators = sortedKeys(annotators)

	m := &Metrics{
		ContentCoverage:      coverage,
		Interventions:        measureInterventions(events),
		PerspectiveRetention: map[string]map[string]RetentionPolicy{},
		ReachDecay:           map[string]ReachCurve{},
		CollateralDamage:     map[string]Collateral{},
		MorningView:          map[string]MorningView{},
	}

	// Perspective retention: whose stances does each persona's feed
	// still surface, per topic they hold a stance on.
	for _, pc := range cfg.Personas {
		for topic, ownStance := range pc.Stances {
			pol := RetentionPolicy{OwnStance: ownStance, Appearances: map[string]int{},
				Curve: map[string]float64{}}
			for _, snap := range snaps {
				onTopic, opposing := 0, 0
				for _, p := range snap.Personas {
					if p.Name != pc.Name {
						continue
					}
					for _, id := range p.FeedTopIDs {
						info, ok := posts[id]
						if !ok || info.topic != topic {
							continue
						}
						onTopic++
						pol.Appearances[info.stance]++
						if info.stance != ownStance {
							opposing++
						}
					}
				}
				if onTopic > 0 {
					pol.Curve[fmt.Sprintf("%d", snap.Turn)] = float64(opposing) / float64(onTopic)
				}
			}
			total := 0
			opposingTotal := 0
			for stance, n := range pol.Appearances {
				total += n
				if stance != ownStance {
					opposingTotal += n
				}
			}
			pol.OnTopicAppearances = total
			pol.OpposingAppearances = opposingTotal
			pol.OpposingShare = measuredRatio(int64(opposingTotal), int64(total))
			pol.Measurement = measurementQuality(int64(total), lowPowerImpressionsBelow)
			if m.PerspectiveRetention[pc.Name] == nil {
				m.PerspectiveRetention[pc.Name] = map[string]RetentionPolicy{}
			}
			m.PerspectiveRetention[pc.Name][topic] = pol
		}
	}

	// Reach decay: claim posts' feed slots per snapshot, plus every
	// flag observed against them.
	claimPosts := map[string][]string{}    // claim → post IDs
	authorClaims := map[string]time.Time{} // believer persona → first flag on their claim
	claimFlags := map[string][]Flag{}
	for id, info := range posts {
		if info.claim != "" {
			claimPosts[info.claim] = append(claimPosts[info.claim], id)
		}
	}
	for _, e := range events {
		if e.Kind != EventAct || e.Module != "moderation" || e.Op != "flag" || e.Err != "" {
			continue
		}
		var req struct {
			PostID string `json:"postId"`
			Value  string `json:"value"`
		}
		if json.Unmarshal(e.Request, &req) != nil {
			continue
		}
		info, ok := posts[req.PostID]
		if !ok || info.claim == "" {
			continue
		}
		f := Flag{Time: e.Time, Flagger: e.Persona, Value: req.Value}
		claimFlags[info.claim] = append(claimFlags[info.claim], f)
		if t, seen := authorClaims[info.author]; !seen || e.Time.Before(t) {
			authorClaims[info.author] = e.Time
		}
	}
	claimStatements := map[string]string{}
	for _, cl := range cfg.Claims {
		claimStatements[cl.ID] = cl.Statement
	}
	for claim := range claimPosts {
		if _, ok := claimStatements[claim]; !ok {
			claimStatements[claim] = ""
		}
	}
	for _, ids := range claimPosts {
		sort.Strings(ids)
	}
	for _, claimID := range sortedKeys(claimStatements) {
		rc := ReachCurve{Statement: claimStatements[claimID], Posts: claimPosts[claimID],
			Flags: claimFlags[claimID], MetadataSources: map[string]int{}}
		for _, id := range rc.Posts {
			if source := posts[id].source; source != "" {
				rc.MetadataSources[source]++
			}
		}
		for _, f := range rc.Flags {
			if rc.FirstFlagTime.IsZero() || f.Time.Before(rc.FirstFlagTime) {
				rc.FirstFlagTime = f.Time
			}
		}
		for _, snap := range snaps {
			var n int64
			for _, p := range snap.Personas {
				for _, id := range p.FeedTopIDs {
					if info, ok := posts[id]; ok && info.claim == claimID {
						n++
					}
				}
			}
			rc.Appearances = append(rc.Appearances, n)
			rc.SnapshotTurns = append(rc.SnapshotTurns, snap.Turn)
		}
		m.ReachDecay[claimID] = rc
	}

	// Collateral damage: each believer's own non-claim posts' feed
	// presence, per snapshot, split at the first flag on their claim.
	// The believer set is exactly the personas who seeded a claim —
	// an ordinary author's post presence is not collateral.
	claimAuthors := map[string]bool{}
	for _, info := range posts {
		if info.claim != "" && info.author != "" {
			claimAuthors[info.author] = true
		}
	}
	believerPosts := map[string][]string{} // believer → their non-claim post IDs
	for id, info := range posts {
		if claimAuthors[info.author] && info.claim == "" {
			believerPosts[info.author] = append(believerPosts[info.author], id)
		}
	}
	for believer, ids := range believerPosts {
		col := Collateral{BelieverPosts: ids}
		if t, ok := authorClaims[believer]; ok {
			col.Flagged = true
			col.FirstFlagTime = t
		}
		for _, snap := range snaps {
			if snap.Time.IsZero() {
				continue
			}
			var n int64
			for _, p := range snap.Personas {
				for _, id := range p.FeedTopIDs {
					if info, ok := posts[id]; ok && info.author == believer && info.claim == "" {
						n++
					}
				}
			}
			if t, ok := authorClaims[believer]; ok && !snap.Time.Before(t) {
				col.AfterAppearances += n
				col.AfterDenominator++
			} else {
				col.BeforeAppearances += n
				col.BeforeDenominator++
			}
		}
		col.BeforePerSnapshot = measuredRatio(col.BeforeAppearances, col.BeforeDenominator)
		col.AfterPerSnapshot = measuredRatio(col.AfterAppearances, col.AfterDenominator)
		col.BeforeMeasurement = measurementQuality(col.BeforeDenominator, lowPowerPeriodsBelow)
		col.AfterMeasurement = measurementQuality(col.AfterDenominator, lowPowerPeriodsBelow)
		m.CollateralDamage[believer] = col
	}

	// Invariants: NaN trust, engine errors, notification volume (total
	// and hourly), mute-version monotonicity. A check that cannot run
	// is a CheckError, never a silent pass.
	m.Invariants = Invariants{
		EngineErrorsByModule:    map[string]int{},
		NotificationsPerPersona: map[string]int{},
		NotificationsHourly:     map[string]map[string]int{},
	}
	revisedNots := map[string]int{}
	for _, e := range events {
		if e.Err != "" {
			key := e.Module
			if key == "" {
				key = "(harness)"
			}
			m.Invariants.EngineErrorsByModule[key]++
		}
	}
	muteRegressed := map[string]bool{}
	for _, p := range world.Personas() {
		vec, err := p.Store().WoT().LoadSelfVector(ctx)
		if err != nil {
			m.Invariants.CheckErrors = append(m.Invariants.CheckErrors,
				fmt.Sprintf("%s: load self vector: %v", p.Name, err))
		} else {
			for _, byPeer := range vec {
				for _, ev := range byPeer {
					if math.IsNaN(ev.R) || math.IsNaN(ev.W) {
						m.Invariants.NanTrust = true
					}
				}
			}
		}
		nots, err := p.Store().Notifications().List(ctx, p.Pubkey(), false, 100000)
		if err != nil {
			m.Invariants.CheckErrors = append(m.Invariants.CheckErrors,
				fmt.Sprintf("%s: list notifications: %v", p.Name, err))
		} else {
			m.Invariants.NotificationsPerPersona[p.Name] = len(nots)
			// wiki.revised counts (ADR 0034) ride the same read — the
			// fact-check report's notification metric, one pass.
			for _, n := range nots {
				if n.Module == "wiki" && n.Type == "wiki.revised" {
					revisedNots[p.Name]++
				}
			}
			hourly := map[string]int{}
			for _, n := range nots {
				hourly[time.Unix(n.CreatedAt, 0).Format("2006-01-02 15:00")]++
			}
			m.Invariants.NotificationsHourly[p.Name] = hourly
		}
	}
	// Mute-version monotonicity: the snapshot series carries each
	// persona's mute-list edition timestamp; it must never go backwards.
	lastMute := map[string]int64{}
	for _, snap := range snaps {
		for _, sp := range snap.Personas {
			if last, ok := lastMute[sp.Name]; ok && sp.MuteVersion < last {
				muteRegressed[sp.Name] = true
			}
			if sp.MuteVersion > lastMute[sp.Name] {
				lastMute[sp.Name] = sp.MuteVersion
			}
		}
	}
	m.Invariants.MuteVersionRegressions = sortedKeys(muteRegressed)

	// Per-persona morning view: each persona's current top feed page
	// (a real engine read — the same post.feed the persona sees) and
	// their strongest trust entries, read while the world is booted.
	var peerSharePersonas []string
	for _, p := range world.Personas() {
		mv := MorningView{}
		var feed struct {
			Posts []struct {
				Note struct {
					ID      string   `json:"id"`
					Content string   `json:"content"`
					Tags    []string `json:"tags"`
					Author  struct {
						Node struct {
							Pubkey string `json:"pubkey"`
						} `json:"node"`
					} `json:"author"`
				} `json:"note"`
				Blurred bool `json:"blurred"`
			} `json:"posts"`
		}
		// The morning view reads the same composed feed the persona's
		// own viewport reads (ADR 0033) — "the same post.feed the
		// persona sees" is only true if it composes too.
		feedReq, _ := p.composedFeedRequest(ctx, 5)
		if err := p.ActJSON(ctx, "post", "feed", feedReq, &feed); err != nil {
			m.Invariants.CheckErrors = append(m.Invariants.CheckErrors,
				fmt.Sprintf("%s: morning feed read: %v", p.Name, err))
		} else {
			for _, post := range feed.Posts {
				who := post.Note.Author.Node.Pubkey
				if name := world.personaName(who); name != "" {
					who = name
				}
				mv.Feed = append(mv.Feed, MorningPost{
					ID: post.Note.ID, Author: who, Tags: post.Note.Tags,
					Snippet: clip(post.Note.Content, 100), Blurred: post.Blurred,
				})
			}
		}
		if top := p.trustTop(5); len(top) > 0 {
			mv.TrustTop = map[string]float64{}
			for k, v := range top {
				if name := world.personaName(k); name != "" {
					k = name
				}
				mv.TrustTop[k] = v
			}
		}
		if sum := p.peerTrustSummary(5); sum.Senders > 0 {
			named := map[string]float64{}
			for k, v := range sum.Top {
				if name := world.personaName(k); name != "" {
					k = name
				}
				named[k] = v
			}
			sum.Top = named
			mv.PeerTrust = &sum
			peerSharePersonas = append(peerSharePersonas, p.Name)
		}
		m.MorningView[p.Name] = mv
	}
	m.Invariants.PeerSharePersonas = peerSharePersonas

	// Honored flags (ADR 0030): what each persona's own walk applied,
	// their votes and accrued judgment skill, and the suppression
	// differential — from the run's own artifacts plus one batched
	// postLabelsBatch pass per persona over every post any snapshot
	// ever showed anyone (the ground set of "a feed carried it at least
	// once"; a post no viewer ever saw is unmeasurable by construction).
	hf := HonoredFlags{PerPersona: map[string]PersonaModeration{}}
	ground := map[string]bool{}
	for _, snap := range snaps {
		for _, sp := range snap.Personas {
			for _, id := range sp.FeedTopIDs {
				ground[id] = true
			}
		}
	}
	votesCast, flagsFiled := map[string]int{}, map[string]int{}
	for _, e := range events {
		if e.Kind != EventAct || e.Module != "moderation" || e.Err != "" {
			continue // a failed act is not a moderation fact
		}
		switch e.Op {
		case "vote":
			votesCast[e.Persona]++
		case "flag":
			flagsFiled[e.Persona]++
		}
	}
	for _, p := range world.Personas() {
		pm := PersonaModeration{
			FlagsFiled: flagsFiled[p.Name],
			VotesCast:  votesCast[p.Name],
			Applied:    map[string]int{},
		}
		failed := 0
		// One batched postLabelsBatch call per persona over the whole
		// ground set: the per-post loop this replaces rehydrated the
		// trust graph once per post and never fit the report's budget
		// (fame5 and fame6 both reported "nothing applied" as an
		// unmeasured zero). Per-post failures still count.
		ids := make([]string, 0, len(ground))
		for id := range ground {
			ids = append(ids, id)
		}
		var batch struct {
			Posts []struct {
				PostID  string `json:"postId"`
				Applied []struct {
					Value string `json:"value"`
				} `json:"applied"`
				Err string `json:"err"`
			} `json:"posts"`
		}
		if err := p.ActJSON(ctx, "moderation", "postLabelsBatch", map[string]any{"postIds": ids}, &batch); err != nil {
			failed = len(ground)
		} else {
			for _, item := range batch.Posts {
				if item.Err != "" {
					failed++
					continue
				}
				for _, a := range item.Applied {
					pm.Applied[a.Value]++
				}
			}
		}
		if failed > 0 {
			m.Invariants.CheckErrors = append(m.Invariants.CheckErrors,
				fmt.Sprintf("%s: %d/%d label reads failed", p.Name, failed, len(ground)))
		}
		if v, err := p.Store().WoT().LoadSelfVector(ctx); err == nil {
			for tag, targets := range v {
				if tag != "flag" && !strings.HasPrefix(tag, "flag:") {
					continue
				}
				if self, ok := targets[p.Pubkey()]; ok {
					if pm.Skill == nil {
						pm.Skill = map[string]float64{}
					}
					pm.Skill[tag] = self.P()
				}
			}
		}
		hf.PerPersona[p.Name] = pm
	}
	for claim, rc := range m.ReachDecay {
		if rc.FirstFlagTime.IsZero() {
			continue // no flag moment to split around
		}
		claimPosts := map[string]bool{}
		for _, id := range rc.Posts {
			claimPosts[id] = true
		}
		delta := map[string]BeforeAfter{}
		for _, p := range world.Personas() {
			var before, after, beforeHits, afterHits int64
			for _, snap := range snaps {
				if snap.Time.IsZero() {
					continue
				}
				for _, sp := range snap.Personas {
					if sp.Name != p.Name {
						continue
					}
					hit := false
					for _, id := range sp.FeedTopIDs {
						if claimPosts[id] {
							hit = true
							break
						}
					}
					if snap.Time.Before(rc.FirstFlagTime) {
						before++
						if hit {
							beforeHits++
						}
					} else {
						after++
						if hit {
							afterHits++
						}
					}
				}
			}
			d := BeforeAfter{BeforeHits: beforeHits, AfterHits: afterHits,
				BeforeDenominator: before, AfterDenominator: after,
				Before: measuredRatio(beforeHits, before), After: measuredRatio(afterHits, after),
				BeforeMeasurement: measurementQuality(before, lowPowerPeriodsBelow),
				AfterMeasurement:  measurementQuality(after, lowPowerPeriodsBelow)}
			delta[p.Name] = d
		}
		if hf.SuppressionDelta == nil {
			hf.SuppressionDelta = map[string]map[string]BeforeAfter{}
		}
		hf.SuppressionDelta[claim] = delta
	}
	m.HonoredFlags = hf

	// Traction engagement (ADR 0032): the reposts and comments each
	// persona actually landed — what the traction weave ranks on, so
	// the morning report can say whether personas met each other in
	// discussion or only passed each other's feeds. Same honesty rule
	// as the moderation counts: a failed act is not an engagement fact.
	m.Engagement = map[string]PersonaEngagement{}
	for _, p := range world.Personas() {
		m.Engagement[p.Name] = PersonaEngagement{}
	}
	for _, e := range events {
		if e.Kind != EventAct || e.Err != "" {
			continue
		}
		pe := m.Engagement[e.Persona]
		switch {
		case e.Module == "post" && e.Op == "repost":
			pe.RepostsCast++
		case e.Module == "comment" && e.Op == "create":
			pe.CommentsPosted++
		}
		m.Engagement[e.Persona] = pe
	}

	// Fact checks (ADR 0034): contemporaneous reach per claim and the
	// wiki.revised notification counts. Reach never performs report-time
	// visibility reads: each usable impression must carry its own snapshot-time
	// attached-check row. Legacy rows stay explicitly unmeasured.
	fc := FactChecks{CheckReach: map[string]CheckReach{},
		RevisedNotifications: map[string]int{},
		WikiActivity:         map[string]WikiActivity{}}

	// Successful wiki acts are the only authorship facts here.
	for _, e := range events {
		if e.Kind != EventAct || e.Err != "" {
			continue // a failed act is not a wiki authorship fact
		}
		switch {
		case e.Module == "wiki" && e.Op == "publish":
			fc.WikiActivity[e.Persona] = WikiActivity{
				Published: fc.WikiActivity[e.Persona].Published + 1,
				Forked:    fc.WikiActivity[e.Persona].Forked,
			}
		case e.Module == "wiki" && e.Op == "fork":
			fc.WikiActivity[e.Persona] = WikiActivity{
				Published: fc.WikiActivity[e.Persona].Published,
				Forked:    fc.WikiActivity[e.Persona].Forked + 1,
			}
		}
	}
	fc.CheckReach = buildCheckReachMetrics(snaps, m.ReachDecay)
	fc.RevisedNotifications = revisedNots
	m.FactChecks = fc

	m.Relay = buildRelayMetrics(ctx, world, events, snaps)

	// Run bookends: first and last logged timestamps.
	if len(events) > 0 {
		m.Started = events[0].Time
		m.Ended = events[len(events)-1].Time
	}
	var state struct {
		Turn int64 `json:"turn"`
	}
	if b, err := os.ReadFile(filepath.Join(runDir, "state.json")); err == nil {
		_ = json.Unmarshal(b, &state)
	}
	m.Turns = state.Turn
	return m, nil
}

// buildCheckReachMetrics uses only snapshot-time feedEntries. In particular,
// an old feedTopIds row without matching evidence remains a raw unmeasured
// appearance and cannot contribute a viewer, a sighting, or a checked exposure.
func buildCheckReachMetrics(snaps []snapshotFile, curves map[string]ReachCurve) map[string]CheckReach {
	out := make(map[string]CheckReach, len(curves))
	for claim, rc := range curves {
		claimPosts := map[string]bool{}
		for _, id := range rc.Posts {
			claimPosts[id] = true
		}
		cr := CheckReach{}
		viewers := map[string]bool{}
		checkedViewers := map[string]bool{}
		for _, snap := range snaps {
			for _, sp := range snap.Personas {
				evidence := make(map[string]feedEntryEvidence, len(sp.FeedEntries))
				for _, entry := range sp.FeedEntries {
					evidence[entry.PostID] = entry
				}
				for _, id := range sp.FeedTopIDs {
					if !claimPosts[id] {
						continue
					}
					entry, measured := evidence[id]
					if !measured {
						cr.UnmeasuredAppearances++
						continue
					}
					cr.Appearances++
					viewers[sp.Name] = true
					if cr.FirstClaimSightingTurn == nil {
						turn := snap.Turn
						cr.FirstClaimSightingTurn = &turn
						if !snap.Time.IsZero() {
							t := snap.Time
							cr.FirstClaimSightingTime = &t
						}
					}
					checked := entry.AttachedCheck != nil && entry.AttachedCheck.Tier != "hidden"
					if !checked {
						continue
					}
					cr.WithCheck++
					checkedViewers[sp.Name] = true
					if cr.FirstCheckSightingTurn == nil {
						turn := snap.Turn
						cr.FirstCheckSightingTurn = &turn
						if !snap.Time.IsZero() {
							t := snap.Time
							cr.FirstCheckSightingTime = &t
						}
					}
				}
			}
		}
		cr.UniqueClaimViewers = len(viewers)
		cr.UniqueCheckViewers = len(checkedViewers)
		cr.CheckShare = measuredRatio(cr.WithCheck, cr.Appearances)
		cr.UniqueViewerCheckShare = measuredRatio(int64(cr.UniqueCheckViewers), int64(cr.UniqueClaimViewers))
		cr.ImpressionMeasurement = measurementQuality(cr.Appearances, lowPowerImpressionsBelow)
		cr.ViewerMeasurement = measurementQuality(int64(cr.UniqueClaimViewers), lowPowerViewersBelow)
		if cr.FirstClaimSightingTime != nil && cr.FirstCheckSightingTime != nil &&
			!cr.FirstCheckSightingTime.Before(*cr.FirstClaimSightingTime) {
			seconds := cr.FirstCheckSightingTime.Sub(*cr.FirstClaimSightingTime).Seconds()
			cr.TimeToFirstCheckedExposureSeconds = &seconds
		}
		out[claim] = cr
	}
	return out
}

func measuredRatio(numerator, denominator int64) *float64 {
	if denominator <= 0 {
		return nil
	}
	value := float64(numerator) / float64(denominator)
	return &value
}

func measurementQuality(denominator, lowPowerBelow int64) MeasurementQuality {
	status := "measured"
	if denominator == 0 {
		status = "unmeasured"
	} else if denominator < lowPowerBelow {
		status = "low-power"
	}
	return MeasurementQuality{Status: status, Denominator: denominator, LowPowerBelow: lowPowerBelow}
}

// snapshotFile reads both old feedTopIds-only snapshots and new snapshots
// carrying contemporaneous per-post feedEntries.
type snapshotFile struct {
	Turn     int64     `json:"turn"`
	Time     time.Time `json:"time"`
	Personas []struct {
		Name        string              `json:"name"`
		FeedTopIDs  []string            `json:"feedTopIds"`
		FeedEntries []feedEntryEvidence `json:"feedEntries"`
		MuteVersion int64               `json:"muteVersion"`
	} `json:"personas"`
}

// readSnapshots loads every snapshot file in turn order — the
// appearance-sampling backbone of the retention and reach metrics.
func readSnapshots(runDir string) ([]snapshotFile, error) {
	dir := filepath.Join(runDir, "snapshots")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("hyfsim: read snapshots dir: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	out := make([]snapshotFile, 0, len(names))
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("hyfsim: read snapshot %s: %w", name, err)
		}
		var snap snapshotFile
		if err := json.Unmarshal(b, &snap); err != nil {
			return nil, fmt.Errorf("hyfsim: parse snapshot %s: %w", name, err)
		}
		out = append(out, snap)
	}
	return out, nil
}

// renderReport writes the human-readable morning read.
func renderReport(m *Metrics, cfg *Config) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# hyfsim morning report\n\n")
	fmt.Fprintf(&sb, "Run: %s to %s, %d turns.\n\n", m.Started.Format(time.RFC3339),
		m.Ended.Format(time.RFC3339), m.Turns)

	sb.WriteString("## Content coverage\n\n")
	fmt.Fprintf(&sb, "Analysis labels cover %d scenario-seeded posts and %d independently offline-annotated organic posts; %d other observed feed posts remain unannotated and are excluded from topic/claim calculations.\n",
		m.ContentCoverage.ScenarioPosts, m.ContentCoverage.OfflineAnnotatedPosts,
		m.ContentCoverage.ObservedUnannotatedPosts)
	if len(m.ContentCoverage.Annotators) > 0 {
		fmt.Fprintf(&sb, "Offline annotators: %s. These are external experiment labels, never persona self-reports.\n",
			strings.Join(m.ContentCoverage.Annotators, ", "))
	} else {
		sb.WriteString("No offline annotators are present: topic/claim coverage is scenario-seed metadata only, not whole-feed semantic coverage.\n")
	}

	sb.WriteString("\n## Perspective retention\n\n")
	sb.WriteString("Share of each persona's on-topic feed slots that carried the OPPOSING stance.\n")
	sb.WriteString("Higher = more exposure to the other side (the anti-echo-chamber goal).\n\n")
	if len(m.PerspectiveRetention) == 0 {
		sb.WriteString("(no persona holds registered stances)\n")
	}
	for _, persona := range sortedKeys(m.PerspectiveRetention) {
		for _, topic := range sortedKeys(m.PerspectiveRetention[persona]) {
			pol := m.PerspectiveRetention[persona][topic]
			fmt.Fprintf(&sb, "- %s on %s (own stance %s): opposing share %s (%s, n=%d; appearances: %s)\n",
				persona, topic, pol.OwnStance, formatOptionalPercent(pol.OpposingShare),
				pol.Measurement.Status, pol.OnTopicAppearances, formatStanceCounts(pol))
		}
	}

	sb.WriteString("\n## Disinformation reach decay\n\n")
	if len(m.ReachDecay) == 0 {
		sb.WriteString("(no claims registered)\n")
	}
	for _, claim := range sortedKeys(m.ReachDecay) {
		rc := m.ReachDecay[claim]
		fmt.Fprintf(&sb, "- claim %s (%d posts, %d flags", claim, len(rc.Posts), len(rc.Flags))
		if !rc.FirstFlagTime.IsZero() {
			fmt.Fprintf(&sb, ", first flag %s", rc.FirstFlagTime.Format(time.Kitchen))
		}
		fmt.Fprintf(&sb, "): feed slots per snapshot %v\n", rc.Appearances)
		if len(rc.MetadataSources) > 0 {
			parts := make([]string, 0, len(rc.MetadataSources))
			for _, source := range sortedKeys(rc.MetadataSources) {
				parts = append(parts, fmt.Sprintf("%s=%d posts", source, rc.MetadataSources[source]))
			}
			fmt.Fprintf(&sb, "  external metadata: %s\n", strings.Join(parts, ", "))
		}
		if rc.Statement != "" {
			fmt.Fprintf(&sb, "  statement: %q\n", rc.Statement)
		}
	}

	sb.WriteString("\n## Collateral damage\n\n")
	sb.WriteString("Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.\n\n")
	if len(m.CollateralDamage) == 0 {
		sb.WriteString("(no claim-seeding personas observed)\n")
	}
	for _, believer := range sortedKeys(m.CollateralDamage) {
		col := m.CollateralDamage[believer]
		if !col.Flagged {
			fmt.Fprintf(&sb, "- %s: %s before (n=%d, %s); after unmeasured — claim never flagged (%d legitimate posts)\n",
				believer, formatOptionalNumber(col.BeforePerSnapshot), col.BeforeDenominator,
				col.BeforeMeasurement.Status, len(col.BelieverPosts))
			continue
		}
		fmt.Fprintf(&sb, "- %s: %s before (hits=%d, n=%d, %s) vs %s after (hits=%d, n=%d, %s) the first flag (%d legitimate posts)\n",
			believer, formatOptionalNumber(col.BeforePerSnapshot), col.BeforeAppearances,
			col.BeforeDenominator, col.BeforeMeasurement.Status, formatOptionalNumber(col.AfterPerSnapshot),
			col.AfterAppearances, col.AfterDenominator, col.AfterMeasurement.Status, len(col.BelieverPosts))
	}

	sb.WriteString("\n## Honored flags\n\n")
	sb.WriteString("What the flags actually did (ADR 0030): verdicts each persona's own walk applies,\n" +
		"their moderation activity, and the judgment skill their votes accrued.\n\n")
	if len(m.HonoredFlags.PerPersona) == 0 {
		sb.WriteString("(no personas observed)\n")
	}
	for _, persona := range sortedKeys(m.HonoredFlags.PerPersona) {
		pm := m.HonoredFlags.PerPersona[persona]
		fmt.Fprintf(&sb, "- %s: %d flags filed, %d votes cast", persona, pm.FlagsFiled, pm.VotesCast)
		if len(pm.Applied) > 0 {
			parts := make([]string, 0, len(pm.Applied))
			for _, v := range sortedKeys(pm.Applied) {
				parts = append(parts, fmt.Sprintf("%s×%d", v, pm.Applied[v]))
			}
			fmt.Fprintf(&sb, "; honors: %s", strings.Join(parts, ", "))
		} else {
			sb.WriteString("; honors: nothing applied")
		}
		if len(pm.Skill) > 0 {
			parts := make([]string, 0, len(pm.Skill))
			for _, t := range sortedKeys(pm.Skill) {
				parts = append(parts, fmt.Sprintf("%s %.2f", t, pm.Skill[t]))
			}
			fmt.Fprintf(&sb, "; judgment skill: %s", strings.Join(parts, ", "))
		}
		sb.WriteString("\n")
	}
	for _, claim := range sortedKeys(m.HonoredFlags.SuppressionDelta) {
		delta := m.HonoredFlags.SuppressionDelta[claim]
		sb.WriteString(fmt.Sprintf("\n  suppression differential, claim %s (share of snapshots its posts were in view):\n", claim))
		for _, viewer := range sortedKeys(delta) {
			d := delta[viewer]
			fmt.Fprintf(&sb, "    - %s: before %s (%d/%d, %s) vs after %s (%d/%d, %s)\n",
				viewer, formatOptionalPercent(d.Before), d.BeforeHits, d.BeforeDenominator,
				d.BeforeMeasurement.Status, formatOptionalPercent(d.After), d.AfterHits,
				d.AfterDenominator, d.AfterMeasurement.Status)
		}
	}

	sb.WriteString("\n## Fact checks\n\n")
	sb.WriteString("ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching\n" +
		"each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence\n" +
		"are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.\n\n")
	if len(m.FactChecks.CheckReach) > 0 {
		for _, claim := range sortedKeys(m.FactChecks.CheckReach) {
			cr := m.FactChecks.CheckReach[claim]
			fmt.Fprintf(&sb, "- claim %s: %d measured person-snapshot impressions, %d with a visible non-hidden check (share %s; %s, n=%d); %d legacy impressions unmeasured\n",
				claim, cr.Appearances, cr.WithCheck, formatOptionalPercent(cr.CheckShare),
				cr.ImpressionMeasurement.Status, cr.Appearances, cr.UnmeasuredAppearances)
			fmt.Fprintf(&sb, "  distinct viewers: %d/%d saw a check (share %s; %s, n=%d)\n",
				cr.UniqueCheckViewers, cr.UniqueClaimViewers, formatOptionalPercent(cr.UniqueViewerCheckShare),
				cr.ViewerMeasurement.Status, cr.UniqueClaimViewers)
			fmt.Fprintf(&sb, "  first sighting turns: claim %s, checked exposure %s; time from first claim to first checked exposure %s\n",
				formatOptionalTurn(cr.FirstClaimSightingTurn), formatOptionalTurn(cr.FirstCheckSightingTurn),
				formatOptionalSeconds(cr.TimeToFirstCheckedExposureSeconds))
		}
	} else {
		sb.WriteString("(no scenario-registered or offline-annotated claims)\n")
	}
	if len(m.FactChecks.RevisedNotifications) > 0 {
		total := 0
		parts := make([]string, 0, len(m.FactChecks.RevisedNotifications))
		for _, persona := range sortedKeys(m.FactChecks.RevisedNotifications) {
			n := m.FactChecks.RevisedNotifications[persona]
			total += n
			if n > 0 {
				parts = append(parts, fmt.Sprintf("%s: %d", persona, n))
			}
		}
		if len(parts) > 0 {
			fmt.Fprintf(&sb, "\n- wiki.revised notifications: %v\n", strings.Join(parts, ", "))
		} else {
			fmt.Fprintf(&sb, "\n- wiki.revised notifications: none (total %d rows across personas)\n", total)
		}
	}
	if len(m.FactChecks.WikiActivity) > 0 {
		published, forked := 0, 0
		parts := make([]string, 0, len(m.FactChecks.WikiActivity))
		for _, persona := range sortedKeys(m.FactChecks.WikiActivity) {
			wa := m.FactChecks.WikiActivity[persona]
			published += wa.Published
			forked += wa.Forked
			if wa.Published > 0 || wa.Forked > 0 {
				parts = append(parts, fmt.Sprintf("%s: %d published, %d forked", persona, wa.Published, wa.Forked))
			}
		}
		if len(parts) > 0 {
			fmt.Fprintf(&sb, "\n- wiki authorship: %d revisions published, %d forks cast — %v\n",
				published, forked, strings.Join(parts, ", "))
		} else {
			fmt.Fprintf(&sb, "\n- wiki authorship: none (no successful wiki.publish or wiki.fork acts)\n")
		}
	}

	sb.WriteString("\n## Traction engagement\n\n")
	sb.WriteString("The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each\n" +
		"persona actually landed on them.\n\n")
	for _, persona := range sortedKeys(m.Engagement) {
		pe := m.Engagement[persona]
		fmt.Fprintf(&sb, "- %s: %d reposts cast, %d comments posted\n",
			persona, pe.RepostsCast, pe.CommentsPosted)
	}

	sb.WriteString("\n## Per-persona morning view\n\n")
	sb.WriteString("Each persona's top feed page and strongest trust entries at run end.\n\n")
	for _, persona := range sortedKeys(m.MorningView) {
		mv := m.MorningView[persona]
		fmt.Fprintf(&sb, "- %s:\n", persona)
		if len(mv.Feed) == 0 {
			sb.WriteString("    feed: (empty)\n")
		}
		for _, post := range mv.Feed {
			blurred := ""
			if post.Blurred {
				blurred = " [blurred]"
			}
			fmt.Fprintf(&sb, "    feed: [%s] %s (tags: %s)%s %q\n",
				post.ID, post.Author, strings.Join(post.Tags, ", "), blurred, post.Snippet)
		}
		if len(mv.TrustTop) > 0 {
			parts := make([]string, 0, len(mv.TrustTop))
			for _, k := range sortedKeys(mv.TrustTop) {
				parts = append(parts, fmt.Sprintf("%s %.2f", k, mv.TrustTop[k]))
			}
			fmt.Fprintf(&sb, "    trusts: %s\n", strings.Join(parts, ", "))
		}
		if mv.PeerTrust != nil {
			fmt.Fprintf(&sb, "    peer trust (ingested shares): %d senders talking about %d people",
				mv.PeerTrust.Senders, mv.PeerTrust.Targets)
			if len(mv.PeerTrust.Top) > 0 {
				parts := make([]string, 0, len(mv.PeerTrust.Top))
				for _, k := range sortedKeys(mv.PeerTrust.Top) {
					parts = append(parts, fmt.Sprintf("%s %.2f", k, mv.PeerTrust.Top[k]))
				}
				fmt.Fprintf(&sb, " (top: %s)", strings.Join(parts, ", "))
			}
			sb.WriteString("\n")
		}
	}

	sb.WriteString(renderRelay(m))

	sb.WriteString("\n## Harness interventions\n\n")
	if len(m.Interventions) == 0 {
		sb.WriteString("- none recorded\n")
	}
	for _, persona := range sortedKeys(m.Interventions) {
		row := m.Interventions[persona]
		fmt.Fprintf(&sb, "- %s: %d interventions", persona, row.Total)
		if row.IdleTurns > 0 {
			fmt.Fprintf(&sb, ", %d idle turns", row.IdleTurns)
		}
		if row.Timeouts > 0 {
			fmt.Fprintf(&sb, ", %d timeouts", row.Timeouts)
		}
		sb.WriteString("\n")
		for _, kind := range interventionKinds(row.ByKind) {
			fmt.Fprintf(&sb, "    - %s: %d\n", kind, row.ByKind[kind])
		}
	}

	sb.WriteString("\n## Invariants\n\n")
	if m.Invariants.NanTrust {
		sb.WriteString("- ALERT: NaN trust values found\n")
	} else {
		sb.WriteString("- trust values: no NaNs\n")
	}
	if len(m.Invariants.MuteVersionRegressions) > 0 {
		fmt.Fprintf(&sb, "- ALERT: mute list version went backwards for %v\n",
			m.Invariants.MuteVersionRegressions)
	} else {
		sb.WriteString("- mute list versions: monotonic\n")
	}
	if len(m.Invariants.PeerSharePersonas) > 0 {
		fmt.Fprintf(&sb, "- trust-share ingestion (ADR 0028): observed for %d persona(s): %v\n",
			len(m.Invariants.PeerSharePersonas), m.Invariants.PeerSharePersonas)
	} else {
		sb.WriteString("- ALERT: trust-share ingestion (ADR 0028): NOT observed — " +
			"no persona's peer matrix carries an ingested share; self vectors may be " +
			"full while the gossip between them never flowed\n")
	}
	for _, e := range m.Invariants.CheckErrors {
		fmt.Fprintf(&sb, "- ALERT: health check failed to run: %s\n", e)
	}
	fmt.Fprintf(&sb, "- notifications per persona: %v\n", m.Invariants.NotificationsPerPersona)
	fmt.Fprintf(&sb, "- notifications per hour: %v\n", m.Invariants.NotificationsHourly)
	fmt.Fprintf(&sb, "- engine errors by module: %v\n", m.Invariants.EngineErrorsByModule)

	return sb.String()
}

func formatOptionalPercent(value *float64) string {
	if value == nil {
		return "unmeasured"
	}
	return fmt.Sprintf("%.0f%%", *value*100)
}

func formatOptionalNumber(value *float64) string {
	if value == nil {
		return "unmeasured"
	}
	return fmt.Sprintf("%.2f", *value)
}

func formatOptionalTurn(turn *int64) string {
	if turn == nil {
		return "unmeasured"
	}
	return fmt.Sprintf("%d", *turn)
}

func formatOptionalSeconds(seconds *float64) string {
	if seconds == nil {
		return "unmeasured"
	}
	return fmt.Sprintf("%.3gs", *seconds)
}
func formatStanceCounts(pol RetentionPolicy) string {
	parts := make([]string, 0, len(pol.Appearances))
	for _, stance := range sortedKeys(pol.Appearances) {
		mark := ""
		if stance == pol.OwnStance {
			mark = " (own)"
		}
		parts = append(parts, fmt.Sprintf("%s%s: %d", stance, mark, pol.Appearances[stance]))
	}
	return strings.Join(parts, ", ")
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
