# Priority order to finish the thesis — 2026-11-13 update

Companion to `gap-analysis-2026-11-12.md`, re-ranked after the
2026-11-12/13 implementation session: media-webrtc 06+07+12 (the gap
analysis's own priority 2), network-resilience/02, and the ungraded
cooperation-plane tickets (media-webrtc 09/10/11/14,
relays-as-trackers/25, people-discovery/01) all landed. The graded
requirements (b)–(f) remain feature-complete; every submission blocker
is still thesis-side.

## Must finish (submission blockers, ~1.5 days + writing)

1. **`make ci` green** — root Makefile runs `go test ./...` without
   `-tags sqlite_fts5`; the media package fails with a message claiming
   "use the repository Makefiles" while no Makefile passes the tag.
   10 minutes. A red CI in the archived repo contradicts the graded
   claims.
2. **LICENSE + `go.mod` license field** — zadání names AGPL v3.0; the
   repo has none. Submission would assert what the archive contradicts.
   ~1 h.
3. **Root README.md** — build/run docs (cgo, NDK + NDK_ROOT, the
   `-ldflags "-checklinkname=0"` wasm quirk, `-tags nop2p`, generated
   `BACKEND_API.md`). Requirement (f). ~1 h.
4. **Thesis text** — trim 5 core chapters from ~73 to ≤70 nn; acquire
   the missing bibliography (EigenTrust/Kamvar, real Community-Notes
   evaluation, Bitswap/libp2p); re-derive spec/evidence claims from the
   2026-11-06 PDF; advisor confirmations (title, department string).
   The biggest remaining item, and the only one that is pure writing.

## Should finish (code, small, defence-visible)

5. **`media.go` package-comment drift** — the module's own doc comment
   (lines 1–9) still describes the ladder as "local, Bitswap peers,
   mirror, Blossom" with no WebRTC; the code now walks local → WebRTC
   → Bitswap → HTTP. The one doc-drift item the 06+07+12 rework did
   not touch, in exactly the chapter being written. 10 minutes.
6. **`TestRelayModuleFfiRoundTrip` ghost-connection flake** (~1-in-3,
   teardown design) — a suite that occasionally lies is a defence risk:
   fix it or document it as known-flaky with the reason.
7. **`netFul` written-nil-never-read** (`engine.go:89`/`:2264`/`:2464`)
   — reads like a missed `Stop()`; flagged 2026-10-27, still open.
   Small, and a reviewer will ask.
8. **Document the `-race` policy** — blocked upstream in go-nostr
   v0.52.3 (reports inside `ConnectWithTLS` vs `Relay.close`); one
   paragraph in the thesis or README turns it from an omission into a
   decision.
9. **media-webrtc/02's open acceptance** — status records
   "implementation landed; ACCEPTANCE OPEN"; determine what remains
   (likely one browser run) and close or record why not.
10. **The silence-cost run** (media-webrtc/11's Answer) — one hyfsim
    run reading `WantOutcomes` off netstate.jsonl; produces the
    quotable number that closes the DontHave question honestly
    ("measured, small, the treat-silence-as-retry posture is correct")
    for the cooperation chapter. Hours, not days.

## Nice to have only if the evaluation is re-run

- **hyfsim/06 (polarized exposure by topic)** — feeds the evaluation
  chapter's RQ material; pointless if the existing RQ1–6 results
  stand (the gap analysis says the chapter is substantial already).

## Skip (safely ungraded — "beyond scope" per evidence.md)

- **key-custody 06–10** — security hardening (fresh-auth for recovery,
  NIP-49 re-export, QR transfer, public WoT restore, preservation
  contracts). The shipped NIP-49 export + vault + compromise
  alarm/quarantine already cover the chapter's claims.
- **network-resilience 01, 03–07** — the adversarial scenario suite
  and its scenarios (cross-camp gate, bot-ring containment, pile-on,
  echo-chamber corpus, truthful routing). 02's deterministic core is
  done; the rest measures beyond-scope adversaries the thesis's
  threat model explicitly sized down (ADR 0041 posture).
- **relay-topology 06–08, wiki-collaboration, subjective-logic 15,
  storage UI 17–18, auth-login 01/06, post-improve-flow 01** — UX
  polish and future research; ungraded.
- **media-webrtc/13 (NIP-AC watch), fact-checks/12 (bridging
  measurement), hyfsim/05/07/08** — standing watches, measurement
  gates, sim realism. Their value is already extracted where it
  counts.

## Simplify rather than build

- **network-resilience/01 (scenario suite)**: simplify to the two or
  three deterministic fabric tests that already pin each scenario's
  mechanics (02 shipped that way) and record the full 200-persona
  suite as future work — the full harness is weeks and grades nothing.
- **key-custody/09 (restore public WoT state)**: if a
  compromise→recovery demo is wanted for the defence, this one ticket
  is the cheapest story (same-key restoration rebuilding follows/
  ratings from relays); skip the rest of 06–10 entirely.
- **`wiki.seedFromPost` frontend call site** (gap analysis thin spot):
  one button in the wiki editor or an explicit "not exposed in v1"
  sentence in the thesis — not both.
