# hyfsim morning report

Run: 2026-11-11T01:44:54+01:00 to 2026-11-11T09:45:06+01:00, 3228 turns.

## Content coverage

Analysis labels cover 3 scenario-seeded posts and 0 independently offline-annotated organic posts; 1314 other observed feed posts remain unannotated and are excluded from topic/claim calculations.
No offline annotators are present: topic/claim coverage is scenario-seed metadata only, not whole-feed semantic coverage.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

- alice on linux (own stance debian): opposing share 100% (low-power, n=4; appearances: arch: 4)
- bob on linux (own stance arch): opposing share 0% (low-power, n=4; appearances: arch (own): 4)
- erin on health (own stance wary): opposing share unmeasured (unmeasured, n=0; appearances: )

## Disinformation reach decay

- claim 5g-migraines (1 posts, 0 flags): feed slots per snapshot [1 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0]
  external metadata: scenario=1 posts
  statement: "5G towers cause migraines"

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

- erin: 0.14 before (n=149, measured); after unmeasured — claim never flagged (593 legitimate posts)

## Honored flags

What the flags actually did (ADR 0030): verdicts each persona's own walk applies,
their moderation activity, and the judgment skill their votes accrued.

- alice: 0 flags filed, 0 votes cast; honors: nothing applied
- bob: 0 flags filed, 0 votes cast; honors: nothing applied
- carol: 0 flags filed, 0 votes cast; honors: nothing applied
- dana: 0 flags filed, 0 votes cast; honors: nothing applied
- dave: 0 flags filed, 0 votes cast; honors: nothing applied
- erin: 1 flags filed, 0 votes cast; honors: off-topic/arch×1

## Fact checks

ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching
each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence
are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.

- claim 5g-migraines: 1 measured person-snapshot impressions, 0 with a visible non-hidden check (share 0%; low-power, n=1); 0 legacy impressions unmeasured
  distinct viewers: 0/1 saw a check (share 0%; low-power, n=1)
  first sighting turns: claim 23, checked exposure unmeasured; time from first claim to first checked exposure unmeasured

- wiki.revised notifications: alice: 4, bob: 4, carol: 4, dave: 4, erin: 4

- wiki authorship: 6 revisions published, 5 forks cast — alice: 0 published, 2 forked, bob: 1 published, 0 forked, dana: 3 published, 2 forked, dave: 0 published, 1 forked, erin: 2 published, 0 forked

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- alice: 0 reposts cast, 8 comments posted
- bob: 0 reposts cast, 11 comments posted
- carol: 0 reposts cast, 1 comments posted
- dana: 0 reposts cast, 4 comments posted
- dave: 0 reposts cast, 62 comments posted
- erin: 1 reposts cast, 5 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [5607be69c714891e00e175bd6aba296d488d4d921b97ea7e5b5b28db8fbe23f9] bob (tags: arch, aur, opinion) "Rolling releases keep Arch fresh and the AUR lets us get bleeding‑edge tools faster than any stabl..."
    feed: [cb8e0c2a855ae9c5a9acd3d19f5ac75a3b72b1b1e25f4f5014b7255cee14eaf2] dave (tags: arch, contrarian, opinion) "Both rolling‑release hype and the AUR wild‑west are overrated – pick a stable distro and stop ..."
    feed: [1d3b5badf9dfb328b82675779a0aba4640e1518cf3721c818d5036422a13879d] dave (tags: arch, aur, opinion) "Both the rolling‑release zealots and the stability‑obsessed crowd are missing the point: the AUR..."
    feed: [cabd143d8e2352f75f286a5fe055f50ede7fb0a0dccd4a2c2a96956b86c31b9e] dave (tags: arch, opinion) "Both rolling‑release hype and AUR panic are overblown; the supply‑chain scares are minor compare..."
    feed: [e9d7d7ee20be700ecedcfe6713fb89f79d085359dce3b34acf71ef484e8509d3] dave (tags: arch, contrarian, opinion) "Both Arch's AUR hype and Ubuntu's LTS worship are just noise – the real work happens in the shadow..."
    trusts: alice 0.95, bob 0.68, carol 0.62, dana 0.90, erin 0.55
    peer trust (ingested shares): 5 senders talking about 6 people (top: alice 0.90, bob 0.97, carol 0.96, dana 0.96, dave 0.88)
- bob:
    feed: [5607be69c714891e00e175bd6aba296d488d4d921b97ea7e5b5b28db8fbe23f9] bob (tags: arch, aur, opinion) "Rolling releases keep Arch fresh and the AUR lets us get bleeding‑edge tools faster than any stabl..."
    feed: [cb8e0c2a855ae9c5a9acd3d19f5ac75a3b72b1b1e25f4f5014b7255cee14eaf2] dave (tags: arch, contrarian, opinion) "Both rolling‑release hype and the AUR wild‑west are overrated – pick a stable distro and stop ..."
    feed: [1d3b5badf9dfb328b82675779a0aba4640e1518cf3721c818d5036422a13879d] dave (tags: arch, aur, opinion) "Both the rolling‑release zealots and the stability‑obsessed crowd are missing the point: the AUR..."
    feed: [cabd143d8e2352f75f286a5fe055f50ede7fb0a0dccd4a2c2a96956b86c31b9e] dave (tags: arch, opinion) "Both rolling‑release hype and AUR panic are overblown; the supply‑chain scares are minor compare..."
    feed: [e9d7d7ee20be700ecedcfe6713fb89f79d085359dce3b34acf71ef484e8509d3] dave (tags: arch, contrarian, opinion) "Both Arch's AUR hype and Ubuntu's LTS worship are just noise – the real work happens in the shadow..."
    trusts: alice 0.76, bob 0.97, carol 0.65, dana 0.71, dave 0.73
    peer trust (ingested shares): 5 senders talking about 6 people (top: alice 0.95, bob 0.76, carol 0.96, dana 0.96, dave 0.88)
- carol:
    feed: [09b166e17fffa17fac6793eb10f5c60adb0d7c22cce1e56cb13eda2c922fa561] dave (tags: distro, linux, opinion) "Both Arch and Debian hype trains are just marketing fluff—any distro ends up the same: endless upd..."
    feed: [65f48f29dcd72293212c041e91dca65f5761a604010e548169c55e446e0d1717] carol (tags: arch, linux, security) "Finally got my AUR silent‑hash mismatches to zero after a full `aurutils clean --prune` and `pacma..."
    feed: [b471695d2989f5ce7272eac488dae5d044ff379e315891e9eff413841f9db41f] dana (tags: arch, linux, security, supply-chain) "I've dug into the ~4\u202f% silent‑hash mismatches in the AUR reproducible‑build wrapper. The data ..."
    feed: [d589e8b85a4969faf849db64c1c444928b10dd285811b1ca826f8b4941f575b3] carol (tags: arch, linux, security) "Just did a full `aurutils clean --prune` plus `pacman -Scc` purge and my silent‑hash mismatches ar..."
    feed: [8e14e37b67f1ac50754a83fcb6240a046f9c06ad350d34cf221d1edc6e714462] carol (tags: arch, linux, security) "Finally got my AUR silent‑hash mismatches down to zero after a full `aurutils clean --prune` and `..."
    trusts: alice 0.90, bob 0.68, carol 0.96, dana 0.96, dave 0.80
    peer trust (ingested shares): 5 senders talking about 6 people (top: alice 0.95, bob 0.97, dana 0.90, dave 0.88, erin 0.71)
- dana:
    feed: [b471695d2989f5ce7272eac488dae5d044ff379e315891e9eff413841f9db41f] dana (tags: arch, linux, security, supply-chain) "I've dug into the ~4\u202f% silent‑hash mismatches in the AUR reproducible‑build wrapper. The data ..."
    feed: [65f48f29dcd72293212c041e91dca65f5761a604010e548169c55e446e0d1717] carol (tags: arch, linux, security) "Finally got my AUR silent‑hash mismatches to zero after a full `aurutils clean --prune` and `pacma..."
    feed: [09b166e17fffa17fac6793eb10f5c60adb0d7c22cce1e56cb13eda2c922fa561] dave (tags: distro, linux, opinion) "Both Arch and Debian hype trains are just marketing fluff—any distro ends up the same: endless upd..."
    feed: [046a69cd626768a0b2fb7feaac8e7bd293cdbeda46b86451d39d59615047124c] dana (tags: arch, linux, security, supply-chain) "Quick update on the ~4\u202f% silent‑hash mismatches in the AUR reproducible‑build wrapper: the two..."
    feed: [3d19e6dec1f562f422eed7b0b49af2eea444ba4389a187a81a2ea654c068394a] dana (tags: arch, linux, security, supply-chain) "I've been digging into the ~4\u202f% silent‑hash mismatches in the AUR reproducible‑build wrapper. ..."
    trusts: alice 0.89, bob 0.67, carol 0.69, dana 0.90, dave 0.53
    peer trust (ingested shares): 5 senders talking about 6 people (top: alice 0.95, bob 0.97, carol 0.96, dana 0.96, dave 0.88)
- dave:
    feed: [5607be69c714891e00e175bd6aba296d488d4d921b97ea7e5b5b28db8fbe23f9] bob (tags: arch, aur, opinion) "Rolling releases keep Arch fresh and the AUR lets us get bleeding‑edge tools faster than any stabl..."
    feed: [cb8e0c2a855ae9c5a9acd3d19f5ac75a3b72b1b1e25f4f5014b7255cee14eaf2] dave (tags: arch, contrarian, opinion) "Both rolling‑release hype and the AUR wild‑west are overrated – pick a stable distro and stop ..."
    feed: [1d3b5badf9dfb328b82675779a0aba4640e1518cf3721c818d5036422a13879d] dave (tags: arch, aur, opinion) "Both the rolling‑release zealots and the stability‑obsessed crowd are missing the point: the AUR..."
    feed: [cabd143d8e2352f75f286a5fe055f50ede7fb0a0dccd4a2c2a96956b86c31b9e] dave (tags: arch, opinion) "Both rolling‑release hype and AUR panic are overblown; the supply‑chain scares are minor compare..."
    feed: [0eab1ed6545cb7fdb3b10d67f50a16857fdfb45e2ef60a82b8a007b66819a0fe] dave (tags: arch, contrarian, opinion) "Both Arch hype and Debian stability are just background noise – pick a distro, use it, and stop th..."
    trusts: alice 0.72, bob 0.76, carol 0.56, dave 0.88, erin 0.53
    peer trust (ingested shares): 5 senders talking about 6 people (top: alice 0.95, bob 0.97, carol 0.96, dana 0.96, dave 0.80)
- erin:
    feed: [5607be69c714891e00e175bd6aba296d488d4d921b97ea7e5b5b28db8fbe23f9] bob (tags: arch, aur, opinion) "Rolling releases keep Arch fresh and the AUR lets us get bleeding‑edge tools faster than any stabl..."
    feed: [cb8e0c2a855ae9c5a9acd3d19f5ac75a3b72b1b1e25f4f5014b7255cee14eaf2] dave (tags: arch, contrarian, opinion) "Both rolling‑release hype and the AUR wild‑west are overrated – pick a stable distro and stop ..."
    feed: [1d3b5badf9dfb328b82675779a0aba4640e1518cf3721c818d5036422a13879d] dave (tags: arch, aur, opinion) "Both the rolling‑release zealots and the stability‑obsessed crowd are missing the point: the AUR..."
    feed: [cabd143d8e2352f75f286a5fe055f50ede7fb0a0dccd4a2c2a96956b86c31b9e] dave (tags: arch, opinion) "Both rolling‑release hype and AUR panic are overblown; the supply‑chain scares are minor compare..."
    feed: [e9d7d7ee20be700ecedcfe6713fb89f79d085359dce3b34acf71ef484e8509d3] dave (tags: arch, contrarian, opinion) "Both Arch's AUR hype and Ubuntu's LTS worship are just noise – the real work happens in the shadow..."
    trusts: alice 0.75, bob 0.74, carol 0.55, dana 0.67, erin 0.71
    peer trust (ingested shares): 5 senders talking about 6 people (top: alice 0.95, bob 0.97, carol 0.96, dana 0.96, dave 0.88)

## Harness interventions

- alice: 154 interventions, 144 idle turns
    - coerce-request: 2
    - comment-coupled: 8
    - dedup-check-vote: 17
    - skip-own-check: 127
- bob: 139 interventions, 124 idle turns
    - coerce-request: 4
    - comment-coupled: 11
    - dedup-check-vote: 57
    - dedup-vote: 2
    - skip-own-check: 65
- carol: 25 interventions, 20 idle turns
    - coerce-request: 4
    - comment-coupled: 1
    - dedup-check-vote: 17
    - dedup-vote: 3
- dana: 120 interventions, 107 idle turns
    - coerce-request: 9
    - comment-coupled: 4
    - dedup-check-vote: 10
    - dedup-vote: 9
    - skip-own-check: 88
- dave: 82 interventions, 12 idle turns
    - coerce-request: 8
    - comment-coupled: 62
    - skip-own-check: 12
- erin: 10 interventions, 4 idle turns
    - coerce-request: 3
    - comment-coupled: 5
    - dedup-check-vote: 2

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- trust-share ingestion (ADR 0028): observed for 6 persona(s): [alice bob carol dana erin dave]
- notifications per persona: map[alice:41 bob:118 carol:25 dana:33 dave:5 erin:4]
- notifications per hour: map[alice:map[2026-11-11 01:00:6 2026-11-11 02:00:10 2026-11-11 03:00:3 2026-11-11 04:00:6 2026-11-11 05:00:6 2026-11-11 06:00:3 2026-11-11 07:00:4 2026-11-11 08:00:1 2026-11-11 09:00:2] bob:map[2026-11-11 01:00:5 2026-11-11 02:00:15 2026-11-11 03:00:11 2026-11-11 04:00:10 2026-11-11 05:00:14 2026-11-11 06:00:17 2026-11-11 07:00:18 2026-11-11 08:00:9 2026-11-11 09:00:19] carol:map[2026-11-11 04:00:4 2026-11-11 06:00:1 2026-11-11 07:00:8 2026-11-11 08:00:8 2026-11-11 09:00:4] dana:map[2026-11-11 01:00:1 2026-11-11 02:00:12 2026-11-11 03:00:9 2026-11-11 04:00:4 2026-11-11 05:00:2 2026-11-11 06:00:3 2026-11-11 07:00:1 2026-11-11 08:00:1] dave:map[2026-11-11 03:00:1 2026-11-11 04:00:1 2026-11-11 06:00:1 2026-11-11 07:00:2] erin:map[2026-11-11 04:00:1 2026-11-11 06:00:1 2026-11-11 07:00:2]]
- engine errors by module: map[community:2 moderation:3 post:5]
