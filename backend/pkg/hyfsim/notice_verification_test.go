package hyfsim

// notice_verification_test.go is post-notice forwarding ticket 10: the
// interactive overseer-driven verification run. It is the scenario suite's
// phases driven through ONE live world with the overseer MCP tools reading
// it at every phase — the same surface an interactive session uses — and
// it reports the numbers: standing-connection plans per persona per phase,
// notice delivery counts and latencies, and the planted fake's trust
// trajectory. Measure and report, no fixed bars; the assertions pin the
// reactions the design promises so the numbers mean something.
//
// Phase map:
//
//	A coverage — two claimants close the covered set; subscribers' plans
//	trim; the overseer's connections tool shows the trimmed plans.
//	B delivery — author posts; notice latencies per subscriber; the
//	overseer's notices tool counts delivered notices.
//	C churn — first claimant dies (presence grace, delivery via the
//	survivor, renegotiation self-heals or coverage converges back);
//	second dies (coverage closes, plans regain the hub).
//	D adversary — a planted fake earns adoption with one honest notice,
//	then lies by false attribution; the verdict fakes immediately, the
//	penalty lands, the covered set closes, and the honest claimant's axis
//	is untouched.
import (
	"context"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// TestNoticeInteractiveVerification drives the whole story through one
// world and reports per-phase evidence through the overseer tools.
func TestNoticeInteractiveVerification(t *testing.T) {
	shrinkForwardingCadences(t)

	// The churn cast plus TWO planted fakes, co-homed on the subscriber's
	// own hub (the adversary scenario's placement: planted editions land
	// on the hub the subscriber's coordination REQ reads). Two, not one:
	// the covered set's K=2 arithmetic needs a pair, and two fakes that
	// bootstrap together reach it deterministically — no reliance on
	// leftovers from the churn phases.
	personas, pins := noticeForwardingCast()
	personas = append(personas,
		PersonaConfig{Name: "vera", Card: "planted fake notifier"},
		PersonaConfig{Name: "wanda", Card: "planted fake notifier"},
		PersonaConfig{Name: "xena", Card: "isolated adversary author"})
	pins["vera"] = 1
	pins["wanda"] = 1
	pins["xena"] = 4
	cfg := &Config{
		Net:           "relay",
		Relays:        5,
		RelayPins:     pins,
		BackfillSweep: 200 * time.Millisecond,
		Personas:      personas,
	}
	runDir := t.TempDir()
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	t.Cleanup(func() { ShutdownRun(world, log) })

	// The overseer session over the LIVE world — in-memory transport, the
	// same shape mcp_test's fixtures use, so every read below is the tool
	// an interactive session would call.
	server := NewOverseerServer(OverseerDeps{World: world, Driver: driver, Config: cfg, RunDir: runDir})
	serverTr, clientTr := mcp.NewInMemoryTransports()
	ss, err := server.Connect(context.Background(), serverTr, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "notice-verification", Version: "0"}, nil)
	cs, err := client.Connect(context.Background(), clientTr, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	tool := func(name string, args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		require.NoError(t, err)
		require.False(t, res.IsError, "%s: tool error: %v", name, res.Content)
		tc, ok := res.Content[0].(*mcp.TextContent)
		require.True(t, ok)
		return tc.Text
	}
	connectionsSnapshot := func(who string) {
		t.Helper()
		t.Logf("[overseer connections @ %s] %s", who, tool("connections", nil))
	}
	noticesSnapshot := func(who string) {
		t.Helper()
		t.Logf("[overseer notices @ %s] %s", who, tool("notices", nil))
	}

	aria, noor, petra, sana, tari, uma, vic := wireNoticeForwardingGraph(t, world)
	vera := world.Persona("vera")
	wanda := world.Persona("wanda")
	xena := world.Persona("xena")
	require.NotNil(t, vera)
	require.NotNil(t, wanda)
	require.NotNil(t, xena)
	fakes := []*Persona{vera, wanda}
	ctx := context.Background()

	// ── Phase A: coverage ────────────────────────────────────────────────
	for _, claimant := range []*Persona{noor, petra} {
		if !waitFor(15*time.Second, func() bool { return inPlan(postsOf(claimant), aria.home.ID) }) {
			t.Fatalf("%s never dialed the author's hub %s", claimant.Name, aria.home.ID)
		}
	}
	for _, subscriber := range []*Persona{sana, tari} {
		if _, err := subscriber.Act(ctx, "retention", "subscription.set", jsonBytes(t, map[string]any{
			"subject": "person", "value": aria.Pubkey(),
		})); err != nil {
			t.Fatalf("%s subscription.set: %v", subscriber.Name, err)
		}
	}
	claimPublished(t, world, noor, aria)
	claimPublished(t, world, petra, aria)

	post1 := posted(t, aria, "verification: the coverage bootstrap post")
	for _, subscriber := range []*Persona{sana, tari} {
		if !waitFor(20*time.Second, func() bool { return holdsPost(t, subscriber, post1) }) {
			t.Fatalf("%s never held the bootstrap post", subscriber.Name)
		}
		waitForNoticePosts(t, subscriber, 2, 0, time.Now())
		for _, claimant := range []*Persona{noor, petra} {
			if verdict := verifyNotice(t, subscriber, claimant, aria, post1); verdict != "verified" {
				t.Fatalf("%s's audit read %q, want verified", subscriber.Name, verdict)
			}
		}
	}
	// bystanders audit their way onto the axis too (kind-30011 intake is
	// ungated; adoption is per-viewer) — the trim reaches them as well
	for _, bystander := range []*Persona{uma, vic} {
		if !waitFor(20*time.Second, func() bool { return holdsPost(t, bystander, post1) }) {
			t.Fatalf("%s never held the bootstrap post", bystander.Name)
		}
		for _, claimant := range []*Persona{noor, petra} {
			if verdict := verifyNotice(t, bystander, claimant, aria, post1); verdict != "verified" {
				t.Fatalf("%s's audit read %q, want verified", bystander.Name, verdict)
			}
		}
	}
	for _, viewer := range []*Persona{sana, tari, uma, vic} {
		if !waitFor(20*time.Second, func() bool {
			return len(coveredClaimants(viewer, aria.Pubkey())) >= network.NoticeDesignatedForwarders
		}) {
			t.Fatalf("%s never saw two qualifying claimants", viewer.Name)
		}
	}
	// Let every bystander ingest and qualify the claims before asserting the
	// trim. Checking sana/tari's trimmed plans first can remove the very
	// claimant hubs uma/vic still need for their presence evidence.
	for _, viewer := range []*Persona{sana, tari, uma, vic} {
		plan := waitForControlPlan(t, viewer, func(plan []string) bool { return !inPlan(plan, aria.home.ID) })
		t.Logf("[phase A] %s trimmed: control=%v posts=%v", viewer.Name, plan, postsOf(viewer))
	}
	connectionsSnapshot("phase A — coverage trimmed")

	// ── Phase B: delivery ────────────────────────────────────────────────
	post2 := posted(t, aria, "verification: the delivery probe post")
	var sanaLatency, tariLatency time.Duration
	sanaStart := time.Now()
	sanaLatency = waitForNoticePosts(t, sana, 1, 2, sanaStart)
	tariStart := time.Now()
	tariLatency = waitForNoticePosts(t, tari, 1, 2, tariStart)
	t.Logf("[phase B] notice latency: sana %v, tari %v (post %s)", sanaLatency, tariLatency, post2)
	noticesSnapshot("phase B — delivery")

	// ── Phase C: churn ───────────────────────────────────────────────────
	// Uma and Vic have completed their bystander-audit role. Stop them
	// before the claimant churn so they cannot become replacement
	// claimants and keep K=2 closed after the designated pair dies.
	killPersona(uma)
	killPersona(vic)
	killPersona(noor)
	if claimants := coveredClaimants(sana, aria.Pubkey()); len(claimants) < network.NoticeDesignatedForwarders {
		t.Fatalf("coverage closed at the moment of the first kill — presence grace never rode (claimants %v)", claimants)
	}
	post3 := posted(t, aria, "verification: the survivor-phase post")
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, sana, post3) }) {
		if !forcePost(t, world, aria, sana, post3) {
			t.Fatal("sana never held the survivor-phase post")
		}
		t.Logf("CONTENT-FORCE sana: survivor-phase post force-delivered after dedup swallow")
	}
	latency := waitForNoticePosts(t, sana, 1, 3, time.Now())
	t.Logf("[phase C] survivor delivery after first kill: %v", latency)
	for _, subscriber := range []*Persona{sana, tari} {
		if !waitFor(50*time.Second, func() bool {
			_, present := subscriber.stack.view.ForwarderPresenceAt(noor.Pubkey())
			return !present
		}) {
			t.Fatalf("%s still sees the dead claimant's presence after the window", subscriber.Name)
		}
		healed := len(coveredClaimants(subscriber, aria.Pubkey())) >= network.NoticeDesignatedForwarders
		plan := waitForControlPlan(t, subscriber, func(plan []string) bool {
			return inPlan(plan, aria.home.ID) != healed
		})
		t.Logf("[phase C] %s after first kill: %s (%d qualifying claimants) control=%v",
			subscriber.Name, map[bool]string{true: "self-healed", false: "converged back"}[healed],
			len(coveredClaimants(subscriber, aria.Pubkey())), plan)
	}
	killPersona(petra)
	if !waitFor(40*time.Second, func() bool {
		return len(coveredClaimants(sana, aria.Pubkey())) < network.NoticeDesignatedForwarders
	}) {
		t.Fatalf("coverage never closed after the second kill (claimants %v)", coveredClaimants(sana, aria.Pubkey()))
	}
	for _, subscriber := range []*Persona{sana, tari} {
		plan := waitForControlPlan(t, subscriber, func(plan []string) bool { return inPlan(plan, aria.home.ID) })
		t.Logf("[phase C] %s after second kill: coverage closed, hub regained: control=%v", subscriber.Name, plan)
	}
	connectionsSnapshot("phase C — after churn")

	// ── Phase D: adversary ───────────────────────────────────────────────
	// Two planted fakes bootstrap together: each plants a claim and
	// presence naming the author's hub — the cross-check lie — and EARNS
	// one verified notice (the adoption gate is fail-closed: an unproven
	// forwarder's empty history reads 0.5, under the line, no matter what
	// it plants). The honest credits are what the later lie spends. As a
	// pair they reach the K=2 arithmetic deterministically, ride the
	// covered set, and fall together when one lies.
	// Xena is deliberate: the earlier phases leave live bystanders that can
	// re-claim aria after one fake falls, legitimately preserving K=2. A
	// fresh author with only these two planted claimants keeps this phase's
	// coverage-close assertion about the penalty, not claimant replacement.
	for _, subscriber := range []*Persona{sana, tari} {
		edge(t, subscriber, xena)
		if _, err := subscriber.Act(ctx, "retention", "subscription.set", jsonBytes(t, map[string]any{
			"subject": "person", "value": xena.Pubkey(),
		})); err != nil {
			t.Fatalf("%s subscription.set xena: %v", subscriber.Name, err)
		}
	}
	xenaPost := posted(t, xena, "verification: the isolated adversary bootstrap post")
	for _, subscriber := range []*Persona{sana, tari} {
		if !waitFor(20*time.Second, func() bool { return holdsPost(t, subscriber, xenaPost) }) {
			t.Fatalf("%s never held xena's bootstrap post", subscriber.Name)
		}
	}
	fakePresence := network.Presence{Relays: []string{xena.home.ID}}
	for _, fake := range fakes {
		plantNote(t, fake, homeHub(world, fake), network.ForwarderClaim{
			SubjectType: network.ClaimSubjectAuthor, SubjectID: xena.Pubkey(),
		}.ToNote(contactOf(fake)))
		plantNote(t, fake, homeHub(world, fake), fakePresence.ToNote(contactOf(fake)))
	}
	stopFake := make(chan struct{})
	defer close(stopFake)
	go func() {
		tick := time.NewTicker(800 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stopFake:
				return
			case <-tick.C:
				for _, fake := range fakes {
					if signed, err := network.SignNote(fake.identity.Signer, fakePresence.ToNote(contactOf(fake))); err == nil {
						go fake.stack.queue.Enqueue(signed)
					}
				}
			}
		}
	}()
	// The honest act: notices citing the bootstrap post aria actually
	// made — they arrive, surface, and the subscriber's audits credit R×1
	// to each fake.
	for _, fake := range fakes {
		honestNotice := network.PostNotice{Author: xena.Pubkey(), PostID: xenaPost, PublishedAt: time.Now()}
		plantNote(t, fake, homeHub(world, fake), honestNotice.ToNote(contactOf(fake)))
	}
	waitForNoticePosts(t, sana, 2, 4, time.Now())
	for _, fake := range fakes {
		if verdict := verifyNotice(t, sana, fake, xena, xenaPost); verdict != "verified" {
			t.Fatalf("the fake %s's honest notice audited %q, want verified — the trust bootstrap broke",
				fake.Name, verdict)
		}
	}
	if !waitFor(30*time.Second, func() bool {
		return len(coveredClaimants(sana, xena.Pubkey())) >= network.NoticeDesignatedForwarders
	}) {
		t.Fatalf("the fakes' claims never joined the covered set despite the honest notices (claimants %v)",
			coveredClaimants(sana, xena.Pubkey()))
	}
	for _, subscriber := range []*Persona{sana, tari} {
		plan := waitForControlPlan(t, subscriber, func(plan []string) bool { return !inPlan(plan, xena.home.ID) })
		t.Logf("[phase D] %s trimmed while the fakes rode the covered set: control=%v", subscriber.Name, plan)
	}

	// The lie: vera cites Sana's real post as Xena's. Its author is the
	// verifier itself, so the referenced post is already held and no live
	// bystander from the earlier phases is needed.
	sanaPost := posted(t, sana, "verification: Sana's post, the false attribution's target")
	if !waitFor(20*time.Second, func() bool { return holdsPost(t, sana, sanaPost) }) {
		t.Fatal("sana never held her own post — the false attribution has nothing to cite")
	}
	falseNotice := network.PostNotice{Author: xena.Pubkey(), PostID: sanaPost, PublishedAt: time.Now()}
	plantNote(t, vera, homeHub(world, vera), falseNotice.ToNote(contactOf(vera)))
	waitForNoticePosts(t, sana, 1, 6, time.Now())
	// The referenced post arrived BEFORE the notice did, so the arrival
	// hook had already fired for it — the resolve-on-act audit is the
	// trigger here, exactly the shape of a subscriber opening the noticed
	// post after the notice reached them.
	if verdict := verifyNotice(t, sana, vera, xena, sanaPost); verdict != "fake" {
		t.Fatalf("the false attribution audited %q, want fake — a post signed by someone else must condemn immediately", verdict)
	}
	if !waitFor(15*time.Second, func() bool {
		return noticeScore(t, sana, vera.Pubkey()) < network.ServingTrustLine
	}) {
		t.Fatalf("the liar's score %v never fell under the line %v — the penalty never landed",
			noticeScore(t, sana, vera.Pubkey()), network.ServingTrustLine)
	}
	t.Logf("[phase D] liar's fn:notifications score after the false attribution: %.3f (< %.2f adoption line)",
		noticeScore(t, sana, vera.Pubkey()), network.ServingTrustLine)
	// The pair collapses: the liar drops under the line, her co-fake is
	// one qualifying claimant — and one is no coverage. The covered set
	// closes and the plans regain the author's relay. The wait must
	// outlive the shrunk RenegotiationWindow (20s): the hysteresis holds
	// the last-good set until the window expires, and a 15s wait
	// restarts against a hold that outlives it.
	if !waitFor(60*time.Second, func() bool {
		return len(coveredClaimants(sana, xena.Pubkey())) < network.NoticeDesignatedForwarders
	}) {
		t.Fatalf("coverage still closed after the penalty (claimants %v; vera %s score %.3f, wanda %s score %.3f, noor %s, petra %s)",
			coveredClaimants(sana, xena.Pubkey()), vera.Pubkey(), noticeScore(t, sana, vera.Pubkey()),
			wanda.Pubkey(), noticeScore(t, sana, wanda.Pubkey()), noor.Pubkey(), petra.Pubkey())
	}
	for _, subscriber := range []*Persona{sana, tari} {
		plan := waitForControlPlan(t, subscriber, func(plan []string) bool { return inPlan(plan, xena.home.ID) })
		t.Logf("[phase D] %s after the liar fell: coverage closed, hub regained: control=%v", subscriber.Name, plan)
	}
	// Isolation: the honest claimants' axes never learned about the liar —
	// the verdicts are per-forwarder cells, and the lie condemned the liar
	// alone.
	for _, claimant := range []*Persona{noor, petra} {
		if score := noticeScore(t, sana, claimant.Pubkey()); score < network.ServingTrustLine {
			t.Fatalf("honest claimant %s's axis fell to %.3f — one liar's verdict leaked",
				claimant.Name, score)
		}
	}
	t.Logf("[phase D] honest claimants' axes: noor %.3f, petra %.3f",
		noticeScore(t, sana, noor.Pubkey()), noticeScore(t, sana, petra.Pubkey()))

	// The final overseer snapshot: the session's evidence in the shape an
	// interactive session reads it — scoped to a live persona, because the
	// churn phases shut two engines down and a dead device's reads error,
	// exactly as they should.
	_ = tool("status", nil)
	_ = tool("notices", map[string]any{"user": "sana"})
	_ = tool("connections", map[string]any{"user": "sana"})
	t.Logf("[final] sana's post-notice rows: %s", tool("notices", map[string]any{"user": "sana"}))
}
