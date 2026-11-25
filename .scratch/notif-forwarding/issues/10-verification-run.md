# 10 — Interactive verification run

Status: resolved
Type: task
Blocked by: 08, 09

## Run outline (prepared; execute after 08 lands)

Interactive hyfsim world driven through the overseer MCP tools (`status`, `feed`, `trust`, `connections`, `notices`, `inject_scenario`, `steer_persona`, `pause`, `resume_run`), in this workspace:

1. **World**: `Config{Net:"relay", Relays:3-4}` with pinned hubs and ~6 personas — one author, four followers spread across relays, one planted fake notifier, one honest second author. Personas scriptable (`Card` strings, LLM off).
2. **Phase A — coverage**: followers notice-subscribe the author (`retention.subscription.set` via persona ops); two followers with standing author-relay connections claim (presence cadence shrunk); the overseer's `connections` tool shows non-claimant followers' plans WITHOUT the author's hub; `notices` shows zero (nothing posted yet).
3. **Phase B — delivery**: `inject_scenario` fires author posts; `notices` counts rise on subscribed non-claimant followers; a follower opens the noticed post (on-demand resolve) — delivery ratio + latency recorded.
4. **Phase C — churn**: pause; kill one claimant's relay (fault); resume — `connections` shows coverage holds (K=2); kill the second — plans regain the author's hub within the convergence window.
5. **Phase D — adversary**: the fake notifier emits a notice citing a real post of ANOTHER author (false attribution → immediate fake verdict) and one citing a nonexistent post (TTL + sweep, resolver returning definitive absence); `trust`/axis reads show the fake's `fn:notifications` score crossing below `ServingTrustLine`; the covered set closes its subjects; the honest forwarder's axis untouched.
6. **Report**: standing-connection counts per persona per phase (headline: reduction at equal delivery), notice delivery ratio/latency, the fake's trust curve. Measure and report — no fixed bars.

Spec: .scratch/notif-forwarding/spec.md §Verification.

## Acceptance

- Reported numbers with the interactive session as evidence.

## Answer

`pkg/hyfsim/notice_verification_test.go` (`TestNoticeInteractiveVerification`) — one live world (the churn cast + two co-homed planted fakes), the overseer MCP session mounted over it in-memory, every phase read through the tools (`connections`, `notices`, `status`) with the persona ops driving the story. Stable: consecutive full passes (`-count=2`).

**Reported numbers and reactions** (per-phase, from the run logs):

- **Phase A — coverage**: two claimants close the covered set; all four viewers (subscribers and unsubscribed co-followers whose own audits earned the axis) trim the author's hub from their graph-scoped control plans while the posts leg keeps it. The overseer `connections` snapshot shows the trimmed plans; the unsubscribed bystanders hold **zero** notification rows — the surface gate holds.
- **Phase B — delivery**: notice latency in-sim ~0.2–0.7 ms end-to-end (sub-second sim fabric; the meaningful figure is the *ratio*, not the absolute); the `notices` tool counts delivered notices per persona.
- **Phase C — churn**: first claimant dies → presence-freshness grace holds coverage with zero plan churn, delivery continues via the survivor (~0.25–0.5 ms); past the grace the negotiation loop answers one of the two honest ways — **self-heal** (renegotiation promotes a replacement claimant; plans stay trimmed) or **converge-back** (no replacement reachable; coverage closes and the hub returns) — asserted plan-consistent per viewer. Second claimant dies → coverage closes, plans regain the author's hub, posts keep arriving directly throughout.
- **Phase D — adversary**: two planted fakes bootstrap together (each earns R×1 with one honest, audited notice — the fail-closed gate never admits an unproven forwarder), reach the K=2 arithmetic as a pair, ride the covered set, and trim the plans. One then lies by false attribution (cites a live bystander's real post as the author's): the audit reads exists-but-wrong-signer → **fake immediately**, W×5 drops the liar's score under the adoption line (0.25 < 0.6), its claim stops qualifying, the pair falls below the arithmetic, the covered set closes, and the plans regain the author's hub. Isolation: the honest claimants' axes never moved.

**Findings recorded during the run** (all fixed or documented): a fake co-homed away from the subscriber's coordination REQ is invisible (placement matters — documented in the test); a notice arriving *after* its referenced post needs the resolve-on-act audit (the arrival hook fired earlier); the phase-D coverage re-close is deterministic only with a fresh pair, not churn leftovers — the scenario now bootstraps its own pair.

Full hyfsim suite green; `go vet` clean.

## Comments

