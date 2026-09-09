# Prior art: distributed trust propagation algorithms

Type: research
Status: resolved

## Question

[The WoT model](02-wot-model.md) settled the axes and where ratings attach, but exposed a tension neither side of which should be picked by instinct.

**The tension.** Trust is meant to spread by exchanging trust tables with *direct friends only*, converging over repeated rounds. Two incompatible framings of what gets exchanged:

- **Own opinions only** — loop-free (your own view can never return to you through a friend and reinforce itself), but attributed: your friend sees exactly what you think of whom.
- **Aggregates** — anonymizes contributors, which was named as a deliberate design goal, but creates a feedback path. Repeated exchange of computed scores is power iteration on the trust matrix; without normalization it diverges or collapses rather than converging, and cycles (A→B→C→A) reinforce.

Additional constraint from the same ticket: scores must end up **bounded and comparable across users**, since the UI shows 1–5 stars and wiki synthesis compares scores across authors.

**Research this properly.** This is a well-studied problem. Cover at least:

- **EigenTrust** — designed for exactly this: distributed reputation in P2P, normalized local trust, transitive aggregation, convergence via power iteration, pre-trusted peers for sybil resistance.
- **PageRank damping** — how the damping factor guarantees convergence over cyclic graphs.
- **Advogato trust metric** and **Appleseed** — attack-resistant trust metrics from the same lineage as web-of-trust.
- **SybilGuard / SybilRank** — what social-graph structure buys against sybils.
- Anything current in the Nostr or decentralized-social space doing trust propagation in production.

For each: does it converge over cycles and why; is the output bounded and comparable across observers; what does each node have to exchange (raw opinions, normalized vectors, aggregates); does it preserve contributor anonymity; what does it cost to compute and store at ~10 users and at ~10,000; what sybil resistance does it offer.

**Deliverable**: a recommendation on whether anonymity and loop-safety can be reconciled — e.g. leave-one-out aggregation, provenance sets, or damping that simply tolerates cycles — and which algorithm best fits a friend-to-friend exchange model where trust is **per-tag** and there are **two axes**, one of them signed.

Findings go to `.scratch/common-vision/research/14-trust-propagation.md`.

## Answer

Full findings: [14-trust-propagation.md](../research/14-trust-propagation.md) (~97 KB, five primary-source clusters).

**(a) Anonymity and loop-safety are not reconcilable — and the framing was wrong.** Aggregation does not anonymize at n≈10 regardless of loops: additive aggregates are invertible (Pavlov, iTrust'04, Lemma 1) — a friend's damped aggregate is one known linear transform away from your raw opinions, and repeated exchange leaks per-round deltas which *are* the raw opinions. Separately, personalization requires per-observer streams not to merge, while anonymity requires them unlabelled — structurally contradictory (Das Sarma et al.: anonymous ⇒ global). Of the three candidate mechanisms: **leave-one-out is rejected** — RFC 1058 §2.2.2 names exactly the A→B→C→A cycle as what split-horizon cannot stop. **Provenance/bloom is rejected** — in BGP the loop test *is* the attribution, and a bloom filter is dictionary-attackable over Hyfae's ~10 enumerable pubkeys anyway. **Damping is accepted** — the only one of the three that is a theorem (second eigenvalue ≤ damping factor, independent of both graph and seed).

The loop problem is self-inflicted: raw signed statements are idempotent (re-receiving one changes nothing), which is exactly why SSB and Freenet both gossip raw edges rather than aggregates.

**(b) Damped weighted-average propagation, seeded at the observer (personalized-PageRank shape), per tag — on the quality axis only.** The signed axis (agreement) breaks every standard propagation algorithm: EigenTrust deletes negative trust outright, and Guha et al. show multiplicative propagation over signed edges can make a user distrust *himself* through a cycle. So agreement must take **one signed hop weighted by propagated quality, and never iterate** — Guha's one-step trust propagation was the best of 81 schemes they tested. **This directly contradicts ADR 0016's assumption that both axes run the same algorithm** — they cannot. Per-tag scoping also breaks precomputation: the literature's per-topic trust systems handle 16–1,524 curated topics; Hyfae's tag vocabulary is open-ended.

**(c) Concrete recommendation for now, without a scaling corner:**

- Keep `friendship.ShareTrustData` as the wire mechanism — it is already loop-free (own opinions only). Fix the dropped `Agreement` field found in the WoT audit.
- Keep exactly 2 hops.
- Normalize v3's unnormalized sum into a genuine weighted **average** (not sum); rename its `W2·W3` product to a single damping factor α for clarity.
- Add a GrapeRank-style confidence term, so a score also carries how much evidence backs it.
- One table pair with an axis discriminator, not two separate schemas.
- **No sybil defence for now** — nothing in this literature is non-vacuous below roughly 10⁴ nodes; building one at 10 users would be pure cost.
- No scaling corner: the fixed 2-hop formula is a truncated Neumann series for personalized PageRank, so going deeper later is adding terms, not rearchitecting, and Andersen-Chung-Lang local push is the O(1/εα) mechanism that makes it cheap at ~10,000 nodes.
