package network

// serve_policy.go — the serving gate (relays-as-trackers ticket 05, spec
// decisions 3, 8 and 9).
//
// The founding design says a client acts as a cache and indexer for people it
// trusts. Until now the seam for that claim existed and was wired to nothing:
// NewFulfiller took a TrustOracle and a minimum, and production passed nil and
// 0, so everyone was served. Two things were wrong with the seam as it stood —
// one of them the reason this file exists rather than a one-line threshold.
//
// TrustOracle.Trust returns a bare float64. In this codebase the WoT engine's
// projection for a requester it has never heard of is the base rate ½, and so
// is the projection for a requester with a perfectly balanced history
// (wot.GetOpinion says so outright: "Absent means absent: found=false, and only
// u distinguishes a balanced history from an empty one"). A bare float therefore
// cannot tell "nobody has ever told me anything about this pubkey" from "this
// pubkey has been reported to me", and any threshold on it either starves every
// fresh identity or serves everyone. Hence three states, and hence the
// three-state form arriving here rather than being inferred from a number.
//
// The other thing this file is for: one author of the answer. The content path
// (OnFetch) and the location path (OnDiscovery's want answer) previously had
// the same question and would each have needed their own copy of the answer.
// Both now ask this policy, so "what may I say to this pubkey" cannot drift
// between the two rungs the way two copies of a trust rule in one binary
// otherwise does.

import (
	"sort"
	"strconv"
	"sync"
	"time"
)

// Verdict is what this node has decided about serving one requester.
type Verdict int

const (
	// VerdictUnknown is the zero value deliberately. An unfilled Decision, a
	// policy that could not answer and a pubkey this node has never heard of
	// all mean the same thing — no evidence in either direction — and the
	// action that follows is the middle one: locations yes, content bytes only
	// inside the welcome allowance. Nothing about that combination starves a
	// fresh identity, which is the failure this whole ticket exists to avoid.
	VerdictUnknown Verdict = iota
	// VerdictTrusted is full service: content bytes and location answers,
	// uncapped.
	VerdictTrusted
	// VerdictDistrusted is silence — no content, no location answers, no
	// rejection note. A FetchReject is an answer, and answering a peer we
	// believe to be hostile tells it that we are here, what we hold and that
	// its request reached someone (doctrine 3 counts emissions for exactly
	// this reason).
	VerdictDistrusted
)

func (v Verdict) String() string {
	switch v {
	case VerdictTrusted:
		return "trusted"
	case VerdictDistrusted:
		return "distrusted"
	default:
		return "unknown"
	}
}

// RequestClass is the rung a peer is asking for, because the same requester may
// be granted one and refused the other. They differ by two orders of magnitude
// in cost, which is the whole reason the gate is not one boolean.
type RequestClass int

const (
	// AskLocation is "where can I find this" — the Have announcement answering
	// a want, or the reconciliation session answering a frame. Small,
	// deniable, and the answer that makes the network work, so it is the rung
	// an unevidenced requester still gets.
	AskLocation RequestClass = iota
	// AskContent is the bytes themselves: the expensive rung, and the one the
	// DoS surface in fulfiller.go's own comment is about.
	AskContent
	// AskBlob is the blob plane's rung (relays-as-trackers ticket 06): the
	// same expensive bytes, arriving over the WebRTC blob leg. The fair
	// queue treats it as content for every policy answer and separately
	// as the blob plane for the plane cap — blobs get their reserved share
	// when scarce and cannot crowd out event serving.
	AskBlob
)

func (c RequestClass) String() string {
	if c == AskContent || c == AskBlob {
		return "content"
	}
	return "location"
}

// Reason strings. Stable on purpose: ticket 08 renders them verbatim in the
// Diagnostics panel and the sim run greps for them, so renaming one is a wire
// change to a screen, not a refactor. They are also the only place the
// unknown/distrusted distinction survives into a report — the verdict alone
// would leave "why" unanswerable.
const (
	// ReasonFollowsMe: the requester reads what we publish. Cheapest possible
	// positive signal, and the only one available on day one — it needs no
	// history at all, which is why it is first in servingSignals below.
	ReasonFollowsMe = "follows-me"
	// ReasonIFollow: we follow the requester, so serving it is serving our own
	// graph's reach.
	ReasonIFollow = "i-follow"
	// ReasonServedUs: the contribution ledger says this peer has answered our
	// fetches inside the usefulness window (ticket 03's own decayed tally).
	ReasonServedUs = "served-us"
	// ReasonWoTTrusted: the projected probability clears ServingTrustLine.
	ReasonWoTTrusted = "wot-trusted"
	// ReasonWoTThin: known to the WoT, but under the trust line — a thin or
	// merely balanced history. Not a bad reputation, so not distrusted.
	ReasonWoTThin = "wot-thin"
	// ReasonWoTDistrusted: the projection is under the base rate, i.e. there is
	// negative mass behind it rather than an absence of positive mass.
	ReasonWoTDistrusted = "wot-distrusted"
	// ReasonUnknown: the WoT has no position on this pubkey at all
	// (found=false). Kept distinct from ReasonWoTThin because the two read
	// identically on a numeric oracle and are different questions on a screen:
	// "nobody has told me" versus "somebody has, faintly".
	ReasonUnknown = "unknown-requester"
	// ReasonEmptyRequester is an unnamed requester, which is a malformed
	// request rather than an unevidenced one — reported separately so a burst
	// of them reads as a broken client and not as a swarm of strangers.
	ReasonEmptyRequester = "no-requester"
	// ReasonExhausted: an unevidenced requester whose welcome window is used
	// up. Silence, per acceptance 3 — the allowance is a rate limit, and the
	// rate limit that can be bypassed by asking for something cheaper is not
	// one.
	ReasonExhausted = "allowance-exhausted"
	// ReasonNoMeter: this node has no welcome meter at all, so there is no
	// window to spend — which is not the same finding as someone having spent
	// theirs, and a panel that said "allowance-exhausted" here would send
	// someone hunting for a window that was never installed. It is what a
	// TrustGated built as a literal (or a nil one) answers with: no inputs to
	// weigh, no budget to grant.
	ReasonNoMeter = "no-welcome-meter"
	// ReasonTrustGate is what a node reports when it has no ServePolicy
	// installed at all and its legacy numeric threshold (fulfiller.go's
	// trust/minTrust) refused the ask. The string predates this file and is kept
	// verbatim: a host that has not migrated keeps emitting the key its screens
	// and tests already read, so "this node runs the new gate" is visible on a
	// snapshot as the *absence* of this reason rather than as a claim in a
	// changelog.
	ReasonTrustGate = "trust-gate"
)

// Decision is the policy's answer for one (requester, class) pair.
type Decision struct {
	Verdict Verdict `json:"verdict"`
	Reason  string  `json:"reason"`
	// RuleID identifies the persisted sharing rule that made this decision.
	// Empty means the legacy/no-policy posture rather than a user rule.
	RuleID string `json:"ruleId,omitempty"`
	// Explanation is the operator-readable resource/audience match. It carries
	// no content body or request history and is safe for local diagnostics.
	Explanation string `json:"explanation,omitempty"`
	// PolicyManaged distinguishes the ordered sharing engine from the legacy
	// trust classifier, whose want-plane behavior remains deliberately open.
	PolicyManaged bool `json:"-"`
	// Content is the most this requester may receive as bytes on this ask.
	//
	// It is only meaningful for AskContent — a location answer is bounded
	// elsewhere, and Content is left at its zero value so that a call site
	// treating an unset cap as "nothing" fails safe instead of serving
	// unlimited. For AskContent: uncapped for a trusted peer, whatever the
	// welcome window still holds for an unevidenced one, and zero for silence.
	Content Allowance `json:"content"`
	// Locations says whether this requester may be told *where* things are:
	// relay-list guidance — which relays an author publishes on — that the
	// discovery answers give out (fulfiller.go, negentropy.go).
	//
	// The field exists because the verdict alone does not answer it. Distrust
	// means silence and trust means everything, but a spent welcome window is
	// neither: it is a rate limit on someone we hold nothing against, and a rate
	// limit you can step around by asking for the cheaper thing instead is not a
	// rate limit. So an exhausted requester arrives here as VerdictUnknown with
	// Locations false, and only a policy that says otherwise may point them
	// anywhere. Inventory — the Have announcement listing what we hold — is not a
	// field here because it is exactly what VerdictTrusted means: an inventory is
	// an enumerable read of this node's store, and no unevidenced pubkey gets one.
	Locations bool `json:"locations"`
}

// Allowance is a content budget: how many items and how many bytes.
//
// Negative means uncapped, spelled as NoLimit below rather than as a bool
// because the capped case needs two numbers anyway and a third field saying
// "ignore those two" would be a state no policy ever returns.
type Allowance struct {
	Items int   `json:"items"`
	Bytes int64 `json:"bytes"`
}

// NoLimit is the uncapped allowance a trusted requester gets.
var NoLimit = Allowance{Items: -1, Bytes: -1}

// Uncapped reports whether this allowance limits nothing (see NoLimit).
func (a Allowance) Uncapped() bool { return a.Items < 0 || a.Bytes < 0 }

// IsZero reports whether the allowance has nothing left to give: no cap was set
// at all, or the window that was checked had already been spent. Both mean
// "nothing on this ask", which is why they are one answer here and two reasons
// on a screen.
//
// NoLimit is not zero. The negative halves of an uncapped allowance read as
// "less than nothing" to a plain comparison, and a check that called the
// uncapped answer empty would turn every trusted peer into a refused one.
func (a Allowance) IsZero() bool {
	return !a.Uncapped() && (a.Items <= 0 || a.Bytes <= 0)
}

// allowed reports whether anything at all fits.
func (a Allowance) allowed() bool { return !a.IsZero() }

func (a Allowance) String() string {
	if a.Uncapped() {
		return "unlimited"
	}
	return strconv.Itoa(a.Items) + " items/" + strconv.FormatInt(a.Bytes, 10) + " B"
}

// Fit returns the longest prefix of notes that fits the allowance, in the order
// given — the caller's order is the requester's own ask, so truncating is a
// partial answer rather than a truncated one.
//
// It is fail-closed. An allowance that caps nothing answers everything; an
// allowance that says nothing — the zero Allowance, which is what any verdict
// leaving Content unset produces, including one from a ServePolicy
// implementation this package has never seen — answers nothing, and answers it
// with nil rather than with the caller's own empty slice, so "the policy said
// no" never looks like "here is your answer". Uncapped is spelled NoLimit,
// never left out.
//
// What Fit does not say is why it handed back nothing. "There was nothing to
// offer" and "no prefix of the ask fits" both produce an empty answer, and
// whether that answer is nil or the caller's own empty slice is an artefact of
// which of the two it was — nothing should branch on it. A caller that reports
// "we hold none of these" and "the budget said no" as different decline reasons
// has to make that distinction itself, on len(held), before calling Fit. That
// is what OnFetch does.
func (a Allowance) Fit(notes []Note) []Note {
	if a.IsZero() {
		// Before the ask, not after it: a refusal has to look like a refusal
		// whatever was asked, or an empty-but-non-nil ask would come back
		// non-nil from a policy that had just said no.
		return nil
	}
	if len(notes) == 0 || a.Uncapped() {
		return notes
	}
	var items int
	var bytes int64
	for i, n := range notes {
		size := noteBytes(n)
		if items+1 > a.Items || bytes+size > a.Bytes {
			return notes[:i]
		}
		items++
		bytes += size
	}
	return notes
}

// noteBytes is what handing over one note costs on the wire: the signed wire
// form when we have it (every ingested note does — Note.Raw is the verbatim
// event), and the body otherwise, which is a locally-authored note that has not
// been through the wire layer yet.
//
// Raw rather than Content is deliberate: the allowance meters upload bytes, and
// what goes out is the signed event with its tags and signature, not the body.
// Every note a responder can serve has a Raw — the NoteStore retains it, which
// is what lets delivery stay verbatim — so the Content fallback is not a cheaper
// estimate of the same thing but the answer for a locally-authored note that has
// never been through the wire layer at all. The two are not equally honest: a
// note metered on its body alone is metered below what it costs, because the
// event carries an id, its tags and a signature around that body.
func noteBytes(n Note) int64 {
	if len(n.Raw) > 0 {
		return int64(len(n.Raw))
	}
	return int64(len(n.Content))
}

// notesBytes is what an entire ask costs, for the caller that has to name a
// byte count to Reserve before it knows which prefix it will be allowed.
//
// Asking for the whole set rather than for a guess is deliberate: Reserve
// truncates the grant to what the window still holds, so over-asking is free
// while under-asking silently caps a requester who had more coming.
func notesBytes(notes []Note) int64 {
	var total int64
	for _, n := range notes {
		total += noteBytes(n)
	}
	return total
}

// ServePolicy answers the serving question. One method, one entry point: the
// fulfiller may ask it anything about a requester and get one consistent
// answer.
//
// The contract an implementation has to keep is two fields wide, and both are
// fail-closed in the same direction. An AskContent answer must set
// Decision.Content: Fit reads an unset cap as "nothing", so a policy that means
// to serve without limit has to say NoLimit rather than leave the field out, and
// leaving it out turns every content fetch into a silent refusal which no screen
// reports as a policy bug. An answer that means to refer must set
// Decision.Locations: an unset bool is "say nothing", which is the right default
// for a policy this package has never seen and the wrong one for a policy that
// forgot to fill it in. An AskLocation answer must leave Content alone, since
// that rung grants no bytes.
//
// Metering is deliberately not on this interface (a small deviation from the
// ticket's phrasing): a meter has to be implemented by anything that grants a
// welcome allowance and ignored by everything else, so it is its own interface
// — ContentMeter — which the fulfiller uses only when the concrete policy
// happens to be one.
type ServePolicy interface {
	Decide(request ServeRequest) Decision
}

// legacyServing spells the pre-gate posture as a Decision: serve everything,
// cap nothing, refer freely, and name the reason this seam has emitted since
// before this file existed (ReasonTrustGate — so a host that has not migrated
// stays visible as that reason rather than as a claim in a changelog).
//
// It lives here rather than inside fulfiller.go's ask so the no-policy posture is
// explicit and independently testable.
//
// The caller supplies the verdict for the *negative* half: this function only
// answers yes. The fulfiller refuses below its numeric trust threshold.
func legacyServing(request ServeRequest) Decision {
	d := Decision{Verdict: VerdictTrusted, Reason: ReasonTrustGate, Locations: true}
	if request.Class == AskContent || request.Class == AskBlob {
		d.Content = NoLimit
	}
	return d
}

// ContentMeter is the second half of a welcome allowance: the bookkeeping, as
// distinct from the judgement. Decide is a pure read so that a request declined
// for any other reason costs its requester nothing — which is only true if
// nothing was booked by asking — so the reservation lives here, taken at the
// last moment before bytes go out.
type ContentMeter interface {
	// Reserve books up to items/bytes against the requester's window and
	// returns what was actually granted: the whole ask when it fits, a
	// truncation when only part of it fits, and zero when nothing does.
	Reserve(request ServeRequest, items int, bytes int64) Allowance
	// Release returns the part of a reservation that was never delivered.
	Release(request ServeRequest, items int, bytes int64)
}

// ServingInputs is everything the gate may know about a requester. Every field
// is optional — a nil input is "this host cannot tell me", not "no" — because
// the honest postures differ per binary: a browser boot with no WoT engine
// synced yet, a node with no follow graph, a test standing one component.
// Falling through to the next input is what makes those postures degrade to
// "unevidenced" (an allowance) instead of to silence.
type ServingInputs struct {
	// FollowsMe reports whether the requester reads what we publish
	// (FollowGraph.Followers contains it).
	FollowsMe func(requester string) bool
	// IFollow reports whether we follow the requester (IsFollowing).
	IFollow func(requester string) bool
	// ServedUs is the requester's decayed ledger tally — *PeerRanker.Credit,
	// which is the tally without its tier base precisely so that a follow
	// cannot be reported to us as evidence of serving.
	ServedUs func(requester string) float64
	// Trust is the WoT reading, kept two-valued so "found" survives the
	// adapter. This is the seam the ticket exists for: an adapter that drops
	// the second value and returns a bare 0.5 for "absent" turns every fresh
	// identity into a known quantity, which is the bug this file was written
	// to make impossible.
	Trust func(requester string) (score float64, known bool)
	// TrustTopic is the topic-scoped counterpart used by sharing audience
	// rules. Nil means this host cannot prove topic trust.
	TrustTopic func(tag, requester string) (score float64, known bool)
	// Now is the clock the welcome window is measured against; nil is
	// time.Now.
	Now func() time.Time
}

// servingSignal is one row of the gate: a positive signal, the verdict it
// earns, and the reason a screen will show for it.
type servingSignal struct {
	holds   func(in ServingInputs, requester string) bool
	verdict Verdict
	reason  string
}

// servingSignals is the gate's positive half, in the order the spec fixes:
// relationship (theirs, then ours), then measured service, then the WoT.
//
// The order is not a performance hint. It decides which reason a peer is
// declined-or-served for, and a screen that said "wot-trusted" for a peer we
// follow would be reporting the weakest of two true reasons while the strong one
// (we chose to follow them) is what the user could actually act on. The social
// signals come first for the same reason they are the cheapest to compute:
// neither needs the WoT engine at all, so both still answer during the minutes
// after boot when it has not synced.
//
// The WoT is not a row here — it is a band, not a yes/no, and its three outcomes
// are why Decide keeps a switch after this loop rather than a fourth row.
var servingSignals = []servingSignal{
	{
		// "This stranger reads me" is a day-one positive signal, and the
		// design chose to honour it: a follower has spent a follow to ask for
		// our upload, which is the only cheap, immediate evidence available.
		//
		// It is also the cheapest signal to fake — a Sybil fan-out of follows
		// buys the full service, and this gate does not pretend otherwise.
		// What bounds that is the *requester's* cost of holding enough
		// followed identities to be worth serving, plus the fact that serving
		// is never correctness-critical (delivered notes are verbatim and
		// self-verifying). Stated here rather than buried because a reader
		// weighing this gate's DoS value should know which input is the soft
		// one.
		holds:   func(in ServingInputs, pk string) bool { return in.FollowsMe != nil && in.FollowsMe(pk) },
		verdict: VerdictTrusted,
		reason:  ReasonFollowsMe,
	},
	{
		holds:   func(in ServingInputs, pk string) bool { return in.IFollow != nil && in.IFollow(pk) },
		verdict: VerdictTrusted,
		reason:  ReasonIFollow,
	},
	{
		holds:   func(in ServingInputs, pk string) bool { return in.ServedUs != nil && in.ServedUs(pk) > 0 },
		verdict: VerdictTrusted,
		reason:  ReasonServedUs,
	},
}

// TrustGated is the ServePolicy the app installs: the four inputs above, in the
// spec's order, over one per-pubkey welcome allowance.
//
// What it deliberately does not gate: relay subscriptions and ordinary sync,
// which belong to other components entirely. That is the answer to the
// objection this design exists against — a brand-new client still bootstraps
// from relays, because the gate is on the serving rung and nothing else. What it
// does gate is "a stranger asks my node for archive content a relay already
// pruned", which is the expensive case by definition.
//
// Serving is never correctness-critical either way: delivered notes are verbatim
// and self-verifying (see Fulfiller's own note on this), so a wrong verdict
// costs availability, never integrity. No trust is needed to verify what arrives.
type TrustGated struct {
	in      ServingInputs
	welcome *WelcomeAllowance
}

// NewTrustGated returns a gate over the given inputs with its own welcome
// allowance. The allowance is exported through Welcome so the composition root
// can hand the same object to the fulfiller as its ContentMeter: two ledgers of
// who has been given what is the drift this whole file exists to prevent.
func NewTrustGated(in ServingInputs) *TrustGated {
	return &TrustGated{in: in, welcome: NewWelcomeAllowance(in.Now)}
}

// Decide implements ServePolicy.
func (g *TrustGated) Decide(request ServeRequest) Decision {
	requester, what := request.Requester, request.Class
	if g == nil {
		// The same posture as the zero value documented below: no inputs, no
		// meter, therefore no evidence and nothing to grant. Every entry point
		// in this package answers rather than panicking, because a serving
		// decision that takes the process with it is the worst possible way to
		// be wrong about a stranger.
		return Decision{Verdict: VerdictUnknown, Reason: ReasonNoMeter}
	}
	if requester == "" {
		// Nothing to weigh. Unknown rather than distrusted: a malformed want is
		// most likely a client bug, and the action that follows keeps the reason
		// distinct on a screen. Silence is the action, including for a location:
		// an unnamed requester is not something the gate can meter per-identity,
		// so silence is the only safe answer. Unknown, not distrusted, because a
		// client bug is not a bad reputation.
		return Decision{Verdict: VerdictUnknown, Reason: ReasonEmptyRequester}
	}
	verdict, reason := VerdictUnknown, ReasonUnknown
	for _, s := range servingSignals {
		if s.holds(g.in, requester) {
			verdict, reason = s.verdict, s.reason
			break
		}
	}
	if verdict == VerdictUnknown && g.in.Trust != nil {
		// Nothing social or measured to go on, so the projection is the only
		// opinion left. It is a band rather than a yes/no, which is why it lands
		// here instead of being one more row of servingSignals.
		if score, known := g.in.Trust(requester); known {
			switch {
			case score >= ServingTrustLine:
				verdict, reason = VerdictTrusted, ReasonWoTTrusted
			case score < ServingDistrustLine:
				verdict, reason = VerdictDistrusted, ReasonWoTDistrusted
			default:
				// Known and unremarkable: a thin or balanced history. The same
				// action as "never heard of you", reached by a different road —
				// which is the point of keeping the reasons apart.
				reason = ReasonWoTThin
			}
		}
	}
	// One place decides what a verdict is worth in bytes, so a fifth signal
	// added later cannot forget to answer that question for itself.
	switch verdict {
	case VerdictTrusted:
		d := Decision{Verdict: verdict, Reason: reason, Locations: true}
		if what == AskContent || what == AskBlob {
			d.Content = NoLimit
		}
		return d
	case VerdictDistrusted:
		// Content stays at its zero Allowance, which Fit reads as "nothing".
		return Decision{Verdict: verdict, Reason: reason}
	default:
		return g.welcomeDecision(requester, what, reason)
	}
}

// Relationships exposes the two independent follow edges without collapsing
// them into the first matching serving reason. Sharing's mutual audience needs
// both facts even when FollowsMe already earned trusted service.
func (g *TrustGated) Relationships(requester string) (followsMe, iFollow bool) {
	if g == nil {
		return false, false
	}
	if g.in.FollowsMe != nil {
		followsMe = g.in.FollowsMe(requester)
	}
	if g.in.IFollow != nil {
		iFollow = g.in.IFollow(requester)
	}
	return followsMe, iFollow
}

// TrustTopic reads the host's topic-scoped trust evidence. Unknown stays
// distinct from negative or balanced evidence.
func (g *TrustGated) TrustTopic(tag, requester string) (float64, bool) {
	if g == nil || g.in.TrustTopic == nil {
		return 0, false
	}
	return g.in.TrustTopic(tag, requester)
}

// ClassifyTrust turns a bare WoT opinion projection into the same
// three-state Verdict TrustGated.Decide computes internally (lines
// above), for a caller that has its own trust read and is not routed
// through a ServePolicy at all — flood-control ticket 01's
// EmissionLimiter is the first such caller: feature modules (rating,
// moderation, wiki, post) already rehydrate their own WoT engine for
// other reasons, and threading a live ServePolicy into each of them
// would be new composition-root wiring this ticket does not add.
// Reusing ServingTrustLine/ServingDistrustLine here instead keeps both
// callers speaking the same trust vocabulary without a second set of
// thresholds to drift from this one.
//
// known=false is VerdictUnknown unconditionally — "no evidence either
// way" must never be mistaken for "known and unremarkable", the same
// distinction TrustGated.Decide's own WoT branch exists to preserve.
func ClassifyTrust(score float64, known bool) Verdict {
	if !known {
		return VerdictUnknown
	}
	switch {
	case score >= ServingTrustLine:
		return VerdictTrusted
	case score < ServingDistrustLine:
		return VerdictDistrusted
	default:
		return VerdictUnknown
	}
}

// welcomeDecision is the unevidenced branch: locations yes, content only inside
// the window, nothing at all once the window is spent.
func (g *TrustGated) welcomeDecision(requester string, what RequestClass, reason string) Decision {
	// Locations starts true because the rung this branch is about is the cheap
	// one: pointing at the relays an author the requester named themselves
	// publishes on costs a query round if wrong. Only spending the window turns
	// it off below — the absence of a *content* meter is not a reason to stop
	// answering the directory, which that meter never metered.
	d := Decision{Verdict: VerdictUnknown, Reason: reason, Locations: true}
	if g.welcome == nil {
		// Nothing to spend, which the requester did not cause and is not a
		// judgement about them — so it is reported as its own reason rather
		// than as a spent window. See ReasonNoMeter.
		d.Reason = ReasonNoMeter
		return d
	}
	left := g.welcome.remaining(requester)
	if !left.allowed() {
		// Acceptance 3: an exhausted allowance is silence of *any* kind, so a
		// location ask gets the same answer as a content one. A rate limit you
		// can dodge by asking for something cheaper is not a rate limit; the
		// window rolls over hourly, which bounds what a determined asker could
		// collect.
		d.Reason = ReasonExhausted
		d.Locations = false
		return d
	}
	if what == AskContent || what == AskBlob {
		d.Content = left
	}
	return d
}

// Welcome returns the allowance this gate meters through, so the composition
// root can install it as the fulfiller's ContentMeter and read it for the
// snapshot. A nil gate has no meter and says so by returning nil, which every
// WelcomeAllowance method reads as "grants nothing" — the same posture Decide
// takes for a nil gate, so the two halves cannot disagree.
func (g *TrustGated) Welcome() *WelcomeAllowance {
	if g == nil {
		return nil
	}
	return g.welcome
}

// remaining is the part of the window a pubkey has not yet used. A pubkey with
// state from the current window has that much left; one with no state, or whose
// window rolled over, has the whole budget — the same answer as "we have never
// served you", deliberately, since neither is a judgement about the requester.
//
// A nil meter has no budget for anybody, which is the same answer its Reserve
// gives (nothing granted). The two halves have to agree: a gate that promised 32
// items while its meter handed out 0 would have the fulfiller assemble an
// answer, fail to reserve against it and decline with a reason the policy had
// already said did not apply. So a *TrustGated built by var rather than by
// NewTrustGated serves its follows and refuses its strangers, which is a
// coherent posture even though nobody should ship it.
func (w *WelcomeAllowance) remaining(pk string) Allowance {
	if w == nil {
		return Allowance{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	used, ok := w.used[pk]
	if !ok || w.windowExpired(used.at, w.clock()) {
		return Allowance{Items: BudgetWelcomeItems, Bytes: BudgetWelcomeBytes}
	}
	left := Allowance{
		Items: BudgetWelcomeItems - used.items,
		Bytes: BudgetWelcomeBytes - used.bytes,
	}
	if left.Items < 0 {
		left.Items = 0
	}
	if left.Bytes < 0 {
		left.Bytes = 0
	}
	return left
}

// WelcomeAllowance is the welcome window's state: what each pubkey has been
// given since its window opened. It is a meter and nothing else — it holds no
// opinion about who deserves what, which is what makes it safe to read from a
// screen and safe to reset.
//
// The map is keyed by pubkey, which is attacker-chosen, so it is bounded the way
// the comment on Reserve says: entries whose window has passed are dropped by
// the next Reserve rather than accumulating one row per identity a fan-out
// mints. That is also why the window matters as a *cost*: a Sybil asker pays one
// budget per identity it can get followed, and pays the same cost again every
// hour it wants more.
type WelcomeAllowance struct {
	mu   sync.Mutex
	used map[string]welcomeUsage
	now  func() time.Time
}

type welcomeUsage struct {
	items int
	bytes int64
	at    time.Time // when this pubkey's window opened
}

// NewWelcomeAllowance returns an empty meter. now may be nil (time.Now); the
// fake-clock tests are the reason it is a seam at all, since doctrine 3 asks for
// the window's bound to be asserted and nothing can wait an hour for it.
func NewWelcomeAllowance(now func() time.Time) *WelcomeAllowance {
	if now == nil {
		now = time.Now
	}
	return &WelcomeAllowance{used: map[string]welcomeUsage{}, now: now}
}

// clock is the meter's view of now. The nil guard is for a WelcomeAllowance
// built as a literal rather than by NewWelcomeAllowance — a zero value has no
// clock, and a diagnostics object that panics is worse than one that is empty.
func (w *WelcomeAllowance) clock() time.Time {
	if w.now == nil {
		return time.Now()
	}
	return w.now()
}

// windowExpired is the rollover test, shared by the read and the write so they
// can never disagree about whose window is open.
func (w *WelcomeAllowance) windowExpired(opened, now time.Time) bool {
	return !opened.IsZero() && now.Sub(opened) >= BudgetWelcomeWindow
}

// Reserve implements ContentMeter.
func (w *WelcomeAllowance) Reserve(request ServeRequest, items int, bytes int64) Allowance {
	requester := request.Requester
	if w == nil || items <= 0 || bytes <= 0 {
		return Allowance{}
	}
	left := w.remaining(requester)
	granted := Allowance{
		Items: min(left.Items, items),
		Bytes: min(left.Bytes, bytes),
	}
	if granted.Items <= 0 || granted.Bytes <= 0 {
		return Allowance{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.used == nil {
		// Same reason PeerRanker.fold does it: a meter built as a literal has no
		// map yet, and this is the only path that creates one.
		w.used = map[string]welcomeUsage{}
	}
	usage, ok := w.used[requester]
	if !ok || w.windowExpired(usage.at, w.clock()) {
		// A fresh window. The stamp is the moment this pubkey's first grant in
		// the window lands, not a fixed hourly boundary: a rolling window per
		// requester cannot be gamed by asking just before the clock's hour and
		// again just after it.
		usage = welcomeUsage{at: w.clock()}
		w.pruneExpired(w.clock())
	}
	usage.items += granted.Items
	usage.bytes += granted.Bytes
	w.used[requester] = usage
	return granted
}

// Release implements ContentMeter. An unknown or already-rolled-over pubkey is
// ignored: the refund can only be against a window that is still open, and a
// window that has rolled over has nothing to refund into.
func (w *WelcomeAllowance) Release(request ServeRequest, items int, bytes int64) {
	requester := request.Requester
	if w == nil || items <= 0 && bytes <= 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	usage, ok := w.used[requester]
	if !ok || w.windowExpired(usage.at, w.clock()) {
		return
	}
	usage.items -= items
	usage.bytes -= bytes
	if usage.items < 0 {
		usage.items = 0
	}
	if usage.bytes < 0 {
		usage.bytes = 0
	}
	w.used[requester] = usage
}

// pruneExpired drops the entries whose window has passed. Called from the write
// path only — never from a read — because the snapshot's own rule is that
// reading a screen changes nothing.
//
// w.mu must already be held.
func (w *WelcomeAllowance) pruneExpired(now time.Time) {
	for pk, usage := range w.used {
		if w.windowExpired(usage.at, now) {
			delete(w.used, pk)
		}
	}
}

// WelcomeReadout is one pubkey's welcome state for the coordination snapshot
// (ticket 08). It carries counters and a pubkey and nothing else — no query, no
// ids — because the snapshot is shareable and this row is about who we have fed,
// which is already the sensitive half of the question.
type WelcomeReadout struct {
	Pubkey       string    `json:"pubkey"`
	ItemsUsed    int       `json:"itemsUsed"`
	BytesUsed    int64     `json:"bytesUsed"`
	WindowOpens  time.Time `json:"windowOpens"`
	WindowEndsAt time.Time `json:"windowEndsAt"`
}

// Readout is the welcome state, sorted by pubkey so two reads of an unchanged
// allowance compare equal. Expired windows are reported as still-open-but-used
// rather than hidden: a screen that shows a peer's allowance as empty while its
// window is about to roll over is the answer to a different question, and the
// WindowEndsAt column says which one.
func (w *WelcomeAllowance) Readout() []WelcomeReadout {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]WelcomeReadout, 0, len(w.used))
	for pk, usage := range w.used {
		out = append(out, WelcomeReadout{
			Pubkey:       pk,
			ItemsUsed:    usage.items,
			BytesUsed:    usage.bytes,
			WindowOpens:  usage.at,
			WindowEndsAt: usage.at.Add(BudgetWelcomeWindow),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pubkey < out[j].Pubkey })
	return out
}
