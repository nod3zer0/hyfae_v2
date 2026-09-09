# Prior art: distributed trust propagation algorithms

Research for `.scratch/common-vision/issues/14-trust-propagation-prior-art.md`.
Date: 2026-09-09. Every algorithmic claim below comes from the original paper or from the
implementation's own source tree, read directly; URLs are given per claim. Where a primary
source was paywalled and a substitute was used, that is flagged inline.

---

## TL;DR verdict

| The ticket asks | Answer | Why |
| --- | --- | --- |
| Can anonymity and loop-safety be reconciled? | **No — and it doesn't matter, because aggregation does not anonymize at n=10 anyway.** | Personalization requires streams not to merge; anonymity-by-aggregation requires them not to be labelled. Directly contradictory. Separately, additive aggregates are invertible (Pavlov Lemma 1) and repeated publication leaks the per-round deltas, which *are* the raw opinions. |
| Leave-one-out aggregation? | **Reject.** | RFC 1058 §2.2.2, verbatim: split horizon prevents loops between *two* nodes and cannot stop A→B→C→A. It is a 2-cycle fix, nothing more. |
| Provenance sets / bloom filters? | **Reject.** | In BGP the loop test *is* the attribution — same property. Bloom compression keeps the fail-safe error direction but is not privacy: the pubkey space is enumerable, so a dictionary attack reads the filter. |
| Tolerate cycles with damping? | **Accept. This is the only one of the three that is a theorem.** | `\|λ₂\| ≤ α` for `G = αS + (1−α)ev^T`, independent of the graph *and* of the personalization vector (Haveliwala & Kamvar, Thm 1–2). A cycle of length L returns at most `α^L`. Cycles are *priced*, not prevented. |
| Best algorithm for per-tag, two-axis, friend-to-friend? | **Damped weighted-average propagation seeded at the observer** — i.e. personalized PageRank / Appleseed / TrustRank with a singleton self-seed, per tag, **on the quality axis only**. | Converges over cycles by contraction; bounded; personalized by construction; the 2-hop formula v3 already has is literally its first two terms. |
| The signed axis? | **It must not run the same algorithm.** Agreement propagates **zero or one** hop, never transitively. | Two independent primary sources converge: Ziegler gags distrusted nodes entirely; Guha et al. propagate distrust exactly one step, applied last, and that was the best of 81 schemes on 131k nodes. Multiplicative signed propagation around a cycle makes a user distrust *himself*. |
| Sybil resistance at 10 users? | **Build none.** | SybilLimit's constant is 10–20 sybils per attack edge, *flat from n=100 to n=10⁶*. At n=10 a single attack edge admits 1–2× the entire honest population. Friendship is already bilateral, consented and out-of-band — that satisfies Douceur's escape conditions directly, which no algorithm can. |
| Does anyone do this in production? | **No.** Nobody anywhere gossips trust *aggregates* friend-to-friend. | Everyone is either central over a globally-visible graph (Primal, Vertex, Brainstorm, OpenRank, Pubky) or does trivial hop-counting over raw follow/mute lists (Amethyst, Coracle, Nostrudel, SSB). The two systems that genuinely compute per-node (SSB, Freenet WoT) gossip **raw signed edges** and recompute locally. |

**The headline.** *The loop problem is manufactured entirely by the decision to gossip aggregates.*
Raw signed statements are **idempotent** — receiving the same signed rating twice, by two paths,
is a set-union no-op. There is no cycle to reinforce, no damping needed, no provenance needed.
That is why the only two production systems that compute trust per-node (Scuttlebutt, Freenet)
both chose it. Hyfae already implements this wire format (`friendship.ShareTrustData` →
`wot.UpsertFriendTrust`); what it lacks is any computation on top. The recommendation is to keep
the wire as-is and fix the arithmetic.

---

## 0. What Hyfae has today, for grounding

Read from the tree, not from the tickets:

- **`backend/pkg/v3/wot/wot.go`** — `S[a] = W1·t[a] + W2·W3·Σₙ(t[n]·M[n][a])`. A fixed 2-hop
  **unnormalized sum** with `W1=1.0, W2=W3=0.5`. No iteration, no normalization, no damping,
  no negative values (`selfVector` is documented `∈ [0,1]`). Prunes edges below `Threshold=0.1`.
  Gatekeeps ingest on `IngestThreshold`. Imported by nothing.
- **`backend/pkg/wot/friend_trust.go`** — the wire type is
  `Entry{SubjectPub, Tag, Weight}`. **`Agreement` is not on the wire at all** — `MyEntries`
  drops it. So the two-axis model is already half-unimplemented at the transport layer.
- **`backend/pkg/friendship/sharing.go`** — `ShareTrustData` sends `wot.MyEntries` (the local
  user's **own** evaluations, raw and attributed) NIP-44-encrypted inside a NIP-59 gift wrap to
  one accepted friend. `handleIncomingTrustShare` rejects non-friends and upserts into
  `friend_trust`. **This is already the loop-free own-opinions design.**
- **`backend/pkg/wot/wot.go`** (live) — `Score = Weight × 5.0`; `Overall` is an unweighted mean
  across tag rows; `FriendTrustFor` has zero call sites.
- **`backend/pkg/wiki/synthesis.go`** — the only genuine WoT consumer. Calls `wot.Overall` per
  author and compares across authors *within one reader's view*, plus a bounded ±1.0 endorsement
  nudge. Note this carefully: it is a **within-observer** comparison. See §8.3.

---

## 1. EigenTrust

Kamvar, Schlosser, Garcia-Molina, WWW 2003.
[nlp.stanford.edu/pubs/eigentrust.pdf](http://nlp.stanford.edu/pubs/eigentrust.pdf) ·
[ACM](https://dl.acm.org/doi/10.1145/775152.775242)

### 1.1 What it computes

Raw local trust `s_ij = sat(i,j) − unsat(i,j)` (Eq. 1), then the normalization that defines the
algorithm (Eq. 2):

```
c_ij = max(s_ij, 0) / Σ_j max(s_ij, 0)
```

`max(s,0)` **deletes the entire negative half of the rating scale**, and the paper says so, and
says why — for arithmetic convenience, not for any modelling reason:

> "There are some drawbacks to normalizing in this manner. For one, **the normalized trust values
> do not distinguish between a peer with whom peer i did not interact and a peer with whom peer i
> has had poor experience.** … We choose to normalize the local trust values in this manner
> because it allows us to perform the computation that we describe below **without renormalizing
> the global trust values at each iteration** (which is prohibitively costly in a large
> distributed environment) and leads to an elegant probabilistic model."

Aggregation is `t = (C^T)ⁿ c_i`, converging to the left principal eigenvector of `C`. Damped form
(Eq. 5):

```
t^(k+1) = (1 − a)·C^T·t^(k) + a·p
```

### 1.2 Convergence — and why, exactly

`C` is row-stochastic by construction (Eq. 2). The `a·p` term makes the operator **irreducible and
aperiodic**, i.e. primitive. The paper states both roles in one sentence:

> "This is equivalent to setting the opinion vector for all peers to be `c_i = (1−a)c_i + a·p`,
> **breaking collectives** by having each peer place at least some trust in the peers P that are
> not part of a collective. … Notice that this also **makes the matrix C irreducible and aperiodic,
> guaranteeing that the computation will converge.**"

And, load-bearing for anyone building on it:

> "**It should be emphasized that the pre-trusted peers are essential to this algorithm, as they
> guarantee convergence and break up malicious collectives.**"

Empirically: `< 10` iterations on 1000 peers (§4.7), which the paper attributes to the `|λ₂| ≤ a`
result in §2 below.

### 1.3 Bounded and comparable?

Bounded, yes — the vector is a probability distribution. **Comparable across observers: the
question is void, because EigenTrust is not per-observer.** From §4.2: "if n is large, the trust
vector `t_i` will converge to **the same vector for every peer i**." It is a global reputation, not
a personalized one. That is a *feature* for a file-sharing network and a *mismatch* for Hyfae,
where Alice's trust in Carol must legitimately differ from Bob's.

The seam that fixes it: set `p = e_self`. Then `a·p` is a self-restart rather than a pre-trust
injection, and you have **personalized PageRank**. Same convergence proof, per-observer output,
and no hard-wired seed. This is the recommendation in §8.

### 1.4 On the wire

Algorithm 3, verbatim:

```
Each peer i do {
  Query all peers j ∈ A_i for t_j(0) = p_j;
  repeat
    Compute t_i(k+1) = (1−a)(c_1i t_1(k) + … + c_ni t_n(k)) + a p_i;
    Send c_ij t_i(k+1) to all peers j ∈ B_i;
    Compute δ = |t_i(k+1) − t_i(k)|;
    Wait for all peers j ∈ A_i to return c_ji t_j(k+1);
  until δ < ε;
}
```

**One scalar per directed edge per iteration, each way.** `A_i` = peers who rated i; `B_i` = peers
i rated. Termination is *local* (`δ` is a scalar, not a norm) with no coordination barrier.

### 1.5 Anonymity — no

The paper never analyses rating confidentiality; its "anonymity" design goal is only
pseudonymity ("a peer's reputation should be associated with an opaque identifier"). And the
message contents defeat it structurally: peer `i` receives `c_ji·t_j^(k+1)` directly from each
rater `j`, and `t_j` is network-visible, so `c_ji` is recoverable by division. In the secure
variant the score managers receive the full local trust vectors `c_d` verbatim; only the
coordinate→identity mapping is obscured. *(The division argument is a derivation from Algorithm 3's
message list, not a statement in the paper.)*

### 1.6 Cost

No closed-form bound is proved despite §3's claim that "message complexity is provably bounded."
Per iteration, network-wide traffic is Θ(nnz(C)) = Θ(edges in the rating graph); ~10× that in
total. The largest network ever simulated is **1000 peers**; standard settings are 60 good / 42
malicious / **3 pre-trusted**. There is no deployment in the paper.

### 1.7 Sybil resistance — only via pre-trust, and only against collectives

> "The system manages to break up malicious collectives **through the presence of pre-trusted
> peers** … **If pre-trusted peers were not present in the network, forming a malicious collective
> in fact heavily boosts the trust values of malicious nodes.**"

Against sybils proper, nothing. Threat Model E is an explicit, undefended sybil attack:

> "because there is no cost to create a new ID, the adversary can dominate that pool (with ghost
> identities) … this threat scenario can be averted by **imposing a cost to creating a new ID**."

And the majority-vote break point in the secure variant is 40% of the network.

**Verdict on EigenTrust for Hyfae: reject as specified, adopt its skeleton.** The normalization
deletes the signed axis; the global output is the wrong shape; the pre-trusted set is exactly the
hard-wired authority Hyfae is refusing (see Advogato, §3). Swap `p` for the observer and it becomes
the right algorithm.

---

## 2. PageRank damping — the precise convergence argument

Page, Brin, Motwani, Winograd, Stanford 1999-66
([via Wayback](https://web.archive.org/web/2019/http://ilpubs.stanford.edu:8090/422/1/1999-66.pdf)) ·
Langville & Meyer, "Deeper Inside PageRank"
([PDF](http://langvillea.people.cofc.edu/DeeperInsidePR.pdf)) ·
Haveliwala & Kamvar, "The Second Eigenvalue of the Google Matrix"
([PDF](https://nlp.stanford.edu/pubs/secondeigenvalue.pdf))

### 2.1 Rank sinks are the cycle problem, named

From the 1999 report:

> "Consider two web pages that point to each other but to no other page… this loop will accumulate
> rank but never distribute any rank. The loop forms a sort of trap which we call a **rank sink**."

This is precisely the "A→B→C→A reinforces" failure the ticket describes.

### 2.2 Why damping fixes it — the three-step argument

**Step 1 — stochasticity.** Replace zero rows (dangling nodes) with the teleport vector:
`S = H + a·v^T`.

**Step 2 — irreducibility and primitivity.** Langville & Meyer, verbatim:

> "**By its very nature, with probability 1, the Web unaltered creates a reducible Markov chain.**
> … The revised stochastic and irreducible matrix G is `G = αS + (1 − α)ee^T/n` … **This convex
> combination of the stochastic matrix S and a stochastic perturbation matrix E insures that G is
> both stochastic and irreducible.** … **The irreducibility adjustment also insures that G is
> primitive, which implies that the power method will converge to the stationary PageRank vector.**"

And the crucial separation of the two guarantees:

> "The irreducibility of the matrix G … **guarantees the existence of the unique stationary
> distribution vector**. Convergence of the PageRank power method is **governed by the primitivity
> of G**. … A primitive stochastic matrix has only one eigenvalue on the unit circle … **any
> positive probability vector can be used to start the iterative process.**"

**Step 3 — the rate.** Haveliwala & Kamvar, Theorem 1 and 2, verbatim:

> "Let P be an n × n row-stochastic matrix. Let c be a real number such that 0 ≤ c ≤ 1. Let E be
> the n × n rank-one row-stochastic matrix `E = ev^T` … Define `A = [cP + (1 − c)E]^T`. Its second
> eigenvalue **|λ₂| ≤ c**."
> "Further, if P has at least two irreducible closed subsets … **λ₂ = c**."

Langville & Meyer restate it as the full spectrum (their Thm 5.1): if `spec(S) = {1, λ₂, …, λ_n}`
then `spec(G) = {1, αλ₂, …, αλ_n}`.

**The two facts that matter for Hyfae:**

1. **The bound does not depend on `v`.** Every observer's personalized vector converges at the
   same guaranteed rate. Per-observer personalization costs nothing in convergence.
2. **The bound does not depend on the graph.** Not on its cycles, not on its size, not on its
   degree distribution. `α` alone sets the rate: `log₁₀τ / log₁₀α` iterations for tolerance `τ`
   (Langville & Meyer) — ~85 iterations at α=0.85, τ=10⁻⁶. And Haveliwala's ordering result: "**As
   few as 10 iterations produced a good approximate ordering.**" If you only need a ranking — which
   Hyfae does — you need very few rounds.

### 2.3 Damping as a *price* on cycles, not a prohibition

The intuition worth carrying: mass really does traverse every cycle, infinitely often. Each lap is
multiplied by `α^L` for a cycle of length L, so the total cyclic contribution is a convergent
geometric series. **Split horizon forbids the loop; provenance detects the loop; damping admits the
loop and prices it.** Consequently there is no path memory, no TTL, no per-round bookkeeping, and no
leave-one-out state to maintain. At α=0.5 a 2-cycle returns 25% of your own mass to you — real, but
bounded and *part of the correct answer*, not an error.

### 2.4 Boundedness and comparability

L1 = 1 within one computation, so scores are bounded and comparable **across subjects within one
observer's vector**. Across *different* teleport vectors they are not: every PPV is L1-normalized
independently, so 0.001 under `v₁` and 0.001 under `v₂` are fractions of differently-shaped
distributions. Indirect corroboration from the authors themselves — the 1999 report reports
personalized results as **percentiles**, noting "This has the effect of compressing large
differences in PageRank at the top of the range." *(No primary source asserts or denies
cross-vector comparability; this is inference from the L1 constraint.)*

### 2.5 Linearity — why the friend-to-friend recursion is legitimate

Jeh & Widom, "Scaling Personalized Web Search", WWW 2003
([PDF](http://infolab.stanford.edu/~glenj/spws.pdf)). Their **Linearity Theorem**, verbatim:

> "For any preference vectors u₁ and u₂, if v₁ and v₂ are the two corresponding PPV's, then for any
> constants α₁, α₂ ≥ 0 such that α₁ + α₂ = 1,
> `α₁v₁ + α₂v₂ = (1 − c)A(α₁v₁ + α₂v₂) + c(α₁u₁ + α₂u₂)`"

Plus their **Decomposition Theorem**: "the basis vector `r_p` for p is an **average of the basis
vectors `r_i` for its out-neighbors** i."

Read that as the wire protocol Hyfae actually wants:

```
v_me = (1 − α)·e_me  +  α · Σ_j c_mj · v_j
```

**My personalized vector is a damped mixture of my direct friends' personalized vectors plus my own
restart.** That *is* "exchange computed tables with direct friends and iterate." The operator
`T(x) = (1−α)e + αC^T x` is a contraction in L1 with modulus α (since `C^T` is column-stochastic,
`‖αC^T x‖₁ ≤ α‖x‖₁`), so Jacobi iteration converges geometrically from any starting point,
**over arbitrary cycles**. So the user's intended architecture is mathematically sound. What it is
*not* is anonymous — see §7.

### 2.6 Topic-Sensitive PageRank — and where the analogy to per-tag breaks

Haveliwala, WWW 2002
([PDF](http://www-cs-students.stanford.edu/~taherh/papers/topic-sensitive-pagerank.pdf)). Per-topic
vectors are computed **offline, once**, by replacing the uniform teleport with
`v_ji = 1/|T_j|` for URLs in ODP category `c_j`; combined at query time by
`s_qd = Σ_j P(c_j|q')·rank_jd`, which is exactly Jeh–Widom linearity (his Eq. 9, proved in his
Appendix A). Crucial framing:

> "the biasing involves **introducing additional rank to the appropriate nodes in each iteration**
> of the computation. **It is not simply a postprocessing step performed on the standard PageRank
> vector.**"

Cost: **16** topic vectors × 25 power iterations, offline, on ~120M pages.

**The break for Hyfae:** 16 is a small, closed, curated topic set. Farcaster's per-channel
EigenTrust (the only production per-topic trust found anywhere, §6.4) has 1,524 channels, each
seeded by its own moderators. **Hyfae's tag vocabulary is open and user-generated.** You cannot
precompute a vector per tag. The mitigation is laziness plus sparsity — compute per tag on read,
cache, and rely on the fact that most tags have a handful of raters. This is a real constraint that
the standard algorithms do not address, and it is the reason "one engine instance per tag" is a
non-starter as a materialization strategy.

---

## 3. Advogato

Levien.
[trust-metric.html (2004 Wayback)](https://web.archive.org/web/20040806085556id_/http://www.advogato.org/trust-metric.html) ·
[Levien & Aiken, USENIX Security '98](https://www.usenix.org/legacy/publications/library/proceedings/sec98/full_papers/levien/levien.pdf) ·
[thesis draft](http://www.levien.com/thesis/compact.pdf) · [FC'00 draft](http://www.levien.com/fc.ps)

*Note: the PhD thesis at `levien.com/thesis/compact.pdf` is an unfinished draft — its Chapter 3
("Group Trust Metrics") is two sentences and a figure. Levien's own tmetric-HOWTO names `fc.ps` as
"the best writeup", and that is where the theorem and proof live.*

### 3.1 Max-flow, not eigenvector

> "The core of the trust metric is a **network flow** operation. … only a few accounts would be
> accepted from a large nest of bogus accounts, as long as there are only a few certificates from
> the 'good' web to the bogus accounts. **Those certificates represent a bottleneck in the network
> flow.**"

Capacities are on **nodes**, purely a function of BFS distance from the seed:
`cap = {800, 200, 200, 50, 12, 4, 2, 1, 1, …}`. General rule from FC'00: "The capacity of the seed
should be equal to the number of good servers in the network, and the capacity of each successive
level should be the previous level's capacity divided by the average outdegree."

Node splitting: each `x` becomes `x⁻ → x⁺` with capacity `c − 1`, all original edges become
infinite-capacity `s⁺ → t⁻`, and each `x⁻` gets a **unit-capacity edge to a supersink**. Plus the
constraint that makes the theorem work: "if there is flow on the `x⁻` to `x⁺` edge, there must also
be flow on the `x⁻` to supersink edge" — you cannot relay without also being admitted. Satisfied
automatically by always choosing the **shortest** augmenting path in Ford-Fulkerson.

### 3.2 The attack-resistance theorem

FC'00 version (the tighter one):

> **Theorem 1.** The number of bad servers chosen by the metric is bounded by `Σ_{x∈S} (c_x − 1)`,
> where **S is the set of confused servers *chosen***.

> "the number of bad servers accepted depends **only on the number of confused servers, not on the
> number of bad servers**. Thus, spam attacks are frustrated."

Note it is **capacity-weighted**, not a raw count: confusing a distance-6 node (cap 2) buys the
attacker 1 bad node; confusing a seed-adjacent node (cap 200) buys 199.

**Known break.** [Ruderman (2005)](https://www.squarefree.com/2005/05/26/advogato/) observes the
proof bounds trust by the confused nodes' capacities *after* the attack rather than before; since
capacity is a function of BFS distance, an attacker who confuses one high-capacity node and has it
trust many capacity-1 nodes *raises* those nodes' capacities, gaining trust quadratic in attack
cost. Secondary source, but the argument is checkable against the primary proof and holds. No
published rebuttal found.

### 3.3 Boolean, global, fixed-seed

Output is **boolean per node, per level** — "the output of PageRank is a real-valued ranking, while
**Advogato produces a boolean accept/reject value for each node**." Levels (Apprentice / Journeyer /
Master) are three separate max-flow runs on edge-filtered subgraphs; the node's certification is
the maximum level at which it is accepted.

The seed is hard-wired:

> "The computation of the trust metric is performed relative to a **'seed' of trusted accounts**.
> At the time of this writing (22 Feb 2000), the seed consists of **raph, miguel, federico, and
> alan**." … "These are currently configured in the **mod_virgule source, file tmetric.c**."

So Advogato is **global-with-a-fixed-seed**: every observer sees the identical answer, and scores
are trivially comparable *because there is only one observer*. Personalizing it (singleton seed =
the querying agent) is possible and is what Ziegler does — and it destroys comparability
immediately.

### 3.4 Why it cannot be done friend-to-friend — Levien says so himself

This is the sharpest quote in the corpus, from the thesis §5.3.3, written while designing a P2P
name service on top of his own metric:

> "It is tempting to consider only a subset of all trustworthy nodes. Such a design might be
> considerably more efficient … but unfortunately **the security of the group trust metric as
> described in Chapter 3 depends on knowledge of the entire trust graph.**"

The root cause is **non-monotonicity**, which he proves is *necessary* for attack resistance:

> "To achieve attack-resistance, a group trust metric **must sacrifice the monotonicity property**
> — if the algorithm accepts a set of nodes S for graph G, then for a graph consisting of G plus
> additional edges, the set of nodes accepted **may not be a superset of S**."

> "**it is not possible to achieve good attack resistance by verifying a small, local subset of the
> trust edges** comprising the global trust metric."

Adding edges can *remove* nodes from the accepted set. You cannot evaluate on a subgraph and you
cannot merge partial results. And Levien's own distributed design (§6.4) abandons max-flow for the
eigenvector formulation precisely because "the distributed model **eliminates the need for global
knowledge of the trust graph**. Each node need only query its immediate predecessors."

### 3.5 Cost

Ford-Fulkerson with integer capacities; no iteration, nothing to diverge. Neither primary source
gives a big-O. *Derived:* `O(f·(m+n))` where `f` = accepted count ≤ `cap(0) − 1` = 799 — so
**independent of graph size once n > cap(0)**. At n=10 (~50 edges): microseconds. At n=10,000
(~200k edges): ~800 BFS sweeps ≈ 2×10⁸ edge traversals, order 0.1–1 s single-threaded. Advogato ran
exactly this on 1999 hardware inside an Apache module.

Also worth noting (Ziegler's Table 5.1): **Advogato is non-deterministic** — when capacity is
scarce the max-flow tie-break is arbitrary, so "changing the order in which trust assertions are
issued may yield different results."

**Verdict: reject entirely.** Global fixed seed (the hard-wired authority Hyfae exists to avoid),
boolean output (Hyfae needs a scalar), requires the whole graph, non-monotone so it cannot be
computed on a subgraph, non-deterministic, and its one distinguishing asset — the proof — is
broken. Its author points at eigenvector methods for the distributed case.

---

## 4. Appleseed

Ziegler & Lausen, "Propagation Models for Trust and Distrust in Social Networks", *Information
Systems Frontiers* 7(4–5), 2005, [doi:10.1007/s10796-005-4807-3](https://link.springer.com/article/10.1007/s10796-005-4807-3).

*The journal article is closed-access. All quotes and equation numbers below are from Ziegler's PhD
dissertation, "Towards Decentralized Recommender Systems", Freiburg 2005,
[d-nb.info/975319213/34](https://d-nb.info/975319213/34), whose Chapter 5 is the same material by
the same author. This is a primary source.*

### 4.1 Spreading activation

Energy `in₀` is injected at source `s` and spread along out-edges in proportion to normalized edge
weight, with retention factor `1 − d`:

```
in(x)     = d · Σ_{(p,x)∈E} [ in(p) · W(p,x) / Σ_{(p,s)∈E} W(p,s) ]      (5.6)
trust(x) ← trust(x) + (1 − d) · in(x)                                     (5.7)
Σ_{x∈A} energy(x) = in₀                                                   (5.2)
```

Recommended `d = 0.85`. Worked example from the text: `d=0.85`, `in(x)=5.0` ⇒ 4.25 spread, 0.75
retained as rank.

### 4.2 Why it converges over cycles — and a correction

The rank-sink problem is named explicitly (§5.3.2.2): "all energy distributed along edge (a,b)
becomes trapped in a cycle … These nodes will eventually acquire **infinite trust rank** … Similar
issues occur with simplified versions of PageRank, where cycles accumulating infinite rank have
been dubbed 'rank sinks'."

**The convergence mechanism is `d < 1`, not the backward edges.** Proof 1, verbatim:

> "Assume that `f_i` denotes step i's quantity of energy flowing through the network …
> `f_i = in₀ − Σ_{x∈A} trust_i(x)`. Since `d > 0` … the sum of the current trust ranks is
> **strictly increasing** for increasing i. Consequently, `lim_{i→∞} f_i = 0` holds."

Each traversal permanently sequesters `(1−d)·in(x)`. Termination: `∀x: trust_i(x) − trust_{i−1}(x)
≤ T_c` (Eq. 5.8).

The **backward "virtual edge to source"** (`W(x,s) = 1` from every node back to `s`) is a separate
device with three stated motivations — mitigating relative-trust distortion under normalization,
avoiding dead-end energy leakage, and favouring trust proximity. **It is a normalization and
dead-end fix, not the termination fix.** Two independent knobs.

### 4.3 Local, personalized, and explicitly NOT comparable

> "Local trust metrics take **the agent for whom to compute trust as an additional input
> parameter** and are able to operate on **partial trust graph information**." (§5.2.1)

And §5.3.2.8, the money quote:

> "**computed trust ranks may not be interpreted as absolute values, but rather in comparison with
> ranks assigned to all other peers.**"

He *tried* to make them absolute — Algorithm 5.4 inserts a probe node with `W(s,i)=1` and
binary-searches `in₀` until `trust(i) ≈ 1` — and reports:

> "However, when assuming reasonably small ε, **the approach does not succeed.** … a perfect
> alignment of explicit trust ratings with computed ones cannot be accomplished."

**Nobody in this literature delivers cross-observer comparable scores. The one author who tried
published his failure.**

### 4.4 Distrust — the critical section for Hyfae's signed axis

Ziegler argues distrust is not the mirror of trust. Against transitive distrust (Eq. 5.12):

> "`a_i` penalizes `a_k` simply for being trusted by an agent `a_j` that `a_i` distrusts. Obviously,
> this assumption is **not sound and does not reflect expected real-world behavior**. **We assume
> that distrust does not allow for making direct inferences of any kind.**"

Mechanism, with `W: E → [−1, +1]`:

```
e_{x→y} = d·in(x)·sign(W(x,y))·|W(x,y)|^q / Σ_{(x,s)∈E} |W(x,s)|^q      (5.14)
out(x)  = d·in(x)  if in(x) ≥ 0,  else  0                                (5.15)
```

The denominator uses **absolute values** — "Otherwise, the denominator could become negative, or
positive trust statements could become boosted unduly." And the whole trick:

> "Both unwanted effects can be avoided by **not allowing distrusted nodes to distribute any energy
> at all.**"

A distrusted node absorbs negative rank and **forwards nothing**. Distrust is a terminal sink,
propagating **zero** steps.

Convergence still holds (Proof 2) and is in fact *faster*. But the cost is stated plainly:

> "**the overall accorded trust quantity does not equal the initially injected energy anymore.**
> Moreover, in networks dominated by distrust, **the overall trust energy sum may even be
> negative.**"

Eq. 5.2 (conservation) is broken by negative edges. Experiment 3 (623 nodes, distrust fraction
0→100%): total accorded rank drops sharply and goes negative, though "the effects … only marginally
affect the ranking itself."

### 4.5 Attack resistance and cost

Attack resistance is **asserted, not proved** — "Clearly, Appleseed satisfies the bottleneck
property" — with no bound analogous to Advogato's Theorem 1. Given that Advogato's proof was broken,
treat Appleseed's attack resistance as unestablished.

Cost: per-iteration `O(|E'|)` over the *discovered* frontier, bounded by a max-unfolded-nodes cap
`M` and a path-length cap (~3), **not** by network size. Experiment 2 (572 nodes): `in₀=200` → 38
iterations; `in₀=800` → 45. The author's own note: "the actual bottleneck … is **not the Appleseed
metric itself, but downloads of trust resources from the network**."

One trade-off Ziegler concedes (F.2, "eager truster penalization"): all normalization variants
dilute a node's influence as it issues more statements, which Guha argues does not match reality —
"statements of trust do not decrease in value when the user trusts one more person." Advogato does
not have this problem (capacity depends on distance, not local outdegree).

**Verdict: Appleseed is the closest published thing to what Hyfae wants** — local, personalized,
lazily expanded, deterministic, signed-aware, and the one metric ever wired into an SSB-adjacent
system (TrustNet, §6.6, unshipped). Its convergence argument is the same geometric-decay argument as
PageRank damping. Its distrust handling is *more brutal* than necessary; Guha's one-step is better
supported. Read it as the design precedent, not the specification.

---

## 5. Guha, Kumar, Raghavan, Tomkins — propagation of signed trust

WWW 2004. [PDF](https://snap.stanford.edu/class/cs224w-readings/guha04trust.pdf) ·
[ACM](https://dl.acm.org/doi/10.1145/988672.988727). Data: Epinions, **131,829 nodes / 841,372
edges, 85.29% trust / 14.71% distrust**.

**This is the primary source on the signed axis and it should drive Hyfae's design.**

### 5.1 The four atomic propagations and the combination

With `B` the belief matrix (`T`, or `T − D`):

| Propagation | Operator |
| --- | --- |
| Direct | `B` |
| Co-citation | `B^T B` |
| Transpose | `B^T` |
| Trust coupling | `B B^T` |

`C_{B,α} = α₁B + α₂B^T B + α₃B^T + α₄B B^T`, best at **α\* = (0.4, 0.4, 0.1, 0.1)**, K=20.

Three distrust models — note where `(T−D)` sits:

1. **Trust only:** `B = T`, `P^(k) = C^k`
2. **One-step distrust:** `B = T`, **`P^(k) = C_{B,α}^k · (T − D)`** — trust propagates k times,
   then **exactly one** signed step at the very end
3. **Propagated distrust:** `B = T − D`, `P^(k) = C^k`

> "Assume that when a user distrusts somebody, they also discount all judgments made by that person;
> thus, **distrust propagates only a single step, while trust may propagate repeatedly**."

### 5.2 The empirical result

> "we achieve prediction errors as low as **6.4%** … **The best performance is achieved for the
> one-step distrust propagation scheme with EIG iteration and α = (0.4, 0.4, 0.1, 0.1).**"

> "**One-step distrust propagation is the best performer with the EIG type of iteration for each of
> the nine cases** … **We can consistently recommend one-step distrust in this case.** … **direct
> propagation is the only situation in which distrust actually hurts** … in all other cases we
> recommend using one-step distrust as robust, effective, and easy to compute."

81 schemes were compared over 3,250 masked edges. Honest caveat: one-step is only *strictly*
dominant under EIG iteration; under weighted-linear-combination it's a wash.

### 5.3 The theoretical objections — quote these in the ADR

> "the **principal eigenvector of the matrix of trust values need no longer be real**. This is a
> barrier to approaches in which the trust matrix is turned into a Markov chain (**what do negative
> probabilities mean?**)"

> "**Multiplicative trust propagation has some unexpected side-effects: a directed cycle around
> which the trust/distrust values have a negative product imply that iterated propagation will lead
> a user to distrust himself!** Moreover, such iterated propagation will over time generate a final
> belief that **negates and overwhelms the user's explicitly expressed belief.**"

> "by virtue of matrix multiplication, **all our earlier definitions implement the multiplicative
> notion**"

This is the exact failure mode Hyfae would hit if it ran the same damped propagation on the signed
agreement axis that it runs on the unsigned quality axis. It is not a tuning problem.

### 5.4 Two further findings worth banking

- **Depth buys almost nothing.** For the combined `α*`, error is essentially flat from K=1 to K=7
  (0.096 → 0.082) — "the shortest path between most test pairs has length two, so longer iterations
  may fail to help."
- **Rounding matters more than propagation.** "In all cases, **majority clustering beats local
  rounding, which in turn beats global rounding**. To our surprise, this part of the algorithm
  turned out to be **quite critical**." How you turn a continuous score into a displayed
  decision is not an afterthought.

---

## 6. Sybil defence — and why none of it applies at n=10

### 6.1 Douceur's impossibility

[IPTPS 2002](https://www.microsoft.com/en-us/research/wp-content/uploads/2002/01/IPTPS2002.pdf).
Abstract, verbatim:

> "**without a logically centralized authority, Sybil attacks are always possible except under
> extreme and unrealistic assumptions of resource parity and coordination among entities**."

The three escape conditions: (1) near-identical resource constraints, (2) all identities validated
**simultaneously, coordinated across the system**, (3) vouchers required **exceed system-wide
failures**. And the qualifier that matters enormously here:

> "We claim that in a **large-scale** distributed system, these conditions are neither justifiable
> as assumptions nor practically realizable as system requirements."

**The impossibility is scale-free; the pessimism about the escape is explicitly about large
systems.** At n=10 all three conditions are achievable out-of-band. See §6.7.

### 6.2 SybilGuard / SybilLimit

[SybilGuard, SIGCOMM 2006](https://www.comp.nus.edu.sg/~yuhf/sybilguard-sigcomm06.pdf) ·
[SybilLimit, IEEE S&P 2008](https://www.comp.nus.edu.sg/~yuhf/yuh-sybillimit.pdf)

Both assume a **fast-mixing honest region** and a small **attack-edge** cut. SybilGuard: route
length `w = Θ(√n log n)`, accepts `O(√n log n)` sybils per attack edge, requires
`g = o(√n / log n)`. SybilLimit: `r = Θ(√m)` routes of length `w = Θ(log n)`, intersection on
**edge tails** (because "the stationary distribution on edges is always uniform in any graph"),
plus a **balance condition**; accepts `O(log n)` per attack edge for `g = o(n/log n)`, and this is
within a log factor of the proved `Ω(1)` lower bound.

**The single decisive data point**, from SybilLimit §experiments:

> "we have also performed experiments to investigate SybilLimit's guarantees on much smaller social
> networks with **only 100 nodes**. … the number of sybil nodes accepted per attack edge is **still
> around 10 to 20**."

The constant is **flat from n=100 to n=10⁶**. The defence's entire value comes from `n` growing
while the constant stays fixed.

### 6.3 SybilRank

[NSDI 2012](https://www.usenix.org/system/files/conference/nsdi12/nsdi12-final42_2.pdf). *(Note: the
`nsdi12-final73.pdf` URL commonly cited is a different paper.)*

Early-terminated power iteration — explicitly: "the landing probability of short random walks …
using **early terminated power iteration**." Update is the plain walk operator
`T^(i)(v) = Σ T^(i−1)(u)/deg(u)`, seeded at trusted nodes, run `w = O(log n)` steps, then
**degree-normalized**: `T̂_v = T^(w)(v)/deg(v)`.

Why no teleport: PageRank/EigenTrust/TrustRank all teleport, and "because teleportation shortens
the modified graph's mixing time, early termination after O(log n) steps **cannot improve** those
schemes." The reset is precisely what destroys the mixing-time gap SybilRank exploits.

Degree normalization does two jobs: kills the degree bias ("**the node degree is not a reliable
metric**" — among the 50K lowest-ranked Tuenti users, hundreds had >100 friends) and produces the
bound — **Theorem 1: `O(g log n)` sybils rank above non-sybils**.

**It is a ranking, not a classifier**, deliberately: "due to the high false positives of binary
Sybil/non-Sybil classifiers, **manual inspection needs to be part of the decision process**."

Tuenti deployment: 11,291,486 nodes / 1.42B edges; Louvain → 595 communities, 25 with >100K nodes;
**~100 total manual seed inspections for 11M users**; bottom 2K all fake, first 200K ~90% fake vs
~5% for the abuse-report process — an **18× efficiency gain**. Cost `O(n log n)`.

### 6.4 The critiques

**Mohaisen, Yun, Kim, IMC 2010** ([PDF](https://conferences.sigcomm.org/imc/2010/papers/p383.pdf)):

> "**the mixing time of social graphs is much larger than anticipated, and being used in
> literature**"

And the deepest point: the graphs that mix *fast* (Facebook, wiki-vote) are the ones where "the
social links between nodes are **less meaningful to the context of the Sybil defenses**", while the
graphs implying real face-to-face knowledge (co-authorship, DBLP) are the **slow-mixing** ones.
**Mixing speed and trust strength are anticorrelated.** Also: the degree-trimming preprocessing that
makes these schemes work discarded ~**76% of DBLP's nodes** — "about 75% of nodes are denied joining
the service outright in order to boost the mixing time."

**Viswanath, Post, Gummadi, Mislove, SIGCOMM 2010**
([PDF](https://ccs.neu.edu/home/amislove/publications/Sybil-SIGCOMM.pdf)):

> "existing Sybil defense schemes work by **detecting local communities** … around a trusted node."

> "For Sybil defense schemes to work well, **all non-Sybil nodes need to form a single community**
> … in these networks, it is hard for a trusted node to distinguish Sybils from non-Sybils outside
> its local community. Further, we demonstrate how **Sybils can launch extremely effective attacks
> by establishing just a small number of links to carefully targeted nodes**."

Their forward-looking recommendation, which is the one thing here that transfers cleanly:

> "what we should be concerned with is not necessarily the presence of Sybils, but, rather, the
> **use of Sybils for misbehavior** … a system could aim to instead just **prevent Sybils from
> gaining access to extra privileges** … allows application designers to **sidestep the arms
> race**."

### 6.5 The arithmetic at n=10

Using the papers' own measured constants:

| n | Attack edges before sybils ≈ honest population |
| --- | --- |
| 10⁶ | ~100,000 (SybilLimit's measured figure) |
| 10⁵ | ~5,000 (DBLP) |
| 100 | 5–10 |
| **10** | **&lt; 1 — a single attack edge admits 10–20 sybils, 1–2× the entire network** |

The side conditions say the same: `g = o(√n/log n)` at n=10 is `o(0.95)`; `g = o(n/log n)` with the
constants folded in is `o(1)`. **The permitted number of attack edges at n=10 is zero.**

The mechanisms also degenerate independently. SybilLimit's `w = w₀ log n` with `w₀ ≈ 0.7`
(back-derived from their Table 2) gives **w ≈ 1.7 at n=10** — a 1–2 hop walk on a graph of diameter
~2. Its birthday-paradox argument needs `√m ≪ m`; at m=20 edges, `r ≈ 3.5√20 ≈ 16` tails out of 20
total edges — everyone intersects everyone. SybilRank's `O(log n) ≈ 2–3` iterations is already
near-convergence on a 10-node graph, at which point (by the paper's own statement) the score reduces
to `deg(v)/2m` and degree normalization makes every node identical.

*(The `w₀`/`r₀` back-derivations and the n=10 extrapolations are analysis, not published thresholds.
The empirical floor of this entire literature is n=100.)*

### 6.6 What n=10 can legitimately borrow

1. **Satisfy Douceur's conditions directly instead of approximating a defence.** Ten people can meet
   out-of-band, can coordinate a validation epoch, and can set a voucher quorum above any plausible
   failure count. **Hyfae's friendship protocol already is this** — bilateral, consented,
   gift-wrapped. A mutually-verified allowlist of 10 keys has zero false positives and zero false
   negatives and dominates every scheme above.
2. **The attack-edge invariant as a design rule**, scale-free: one edge to a stranger must never
   yield more than one edge, no matter how many keys they present. One accepted friend request = one
   edge. Make it an explicit human act and make it revocable.
3. **Sybil tolerance over detection** (Viswanath's own recommendation) — bound per-identity leverage
   rather than labelling identities.
4. **Ranking + human review** instead of binary classification. At n=10 this collapses into its
   ideal form: show the user the sorted list.
5. **Behavioural signal over declared edges.** At n=10 the graph carries almost no information;
   rating history carries essentially all of it — which is already Hyfae's model (ratings attach to
   content).

**Do not ship anything whose parameters contain `√n`, `√m`, or `log n` at this scale.** It produces
numbers with no security content and a false impression of rigour.

### 6.7 The reassuring corollary

**Personalization is the sybil defence at this scale.** EigenTrust needs pre-trusted peers to break
collectives precisely because its output is global. When the seed *is* the observer, a sybil ring
that nobody the observer trusts points at receives `α^L` mass — i.e. nothing. Hyfae gets EigenTrust's
collective-breaking property for free, without a hard-wired authority, purely by being personalized.

---

## 7. Loop-safety mechanisms, evaluated against the anonymity goal

### 7.1 Leave-one-out = split horizon, and it provably fixes only 2-cycles

RFC 1058 §2.2.1 ([text](https://www.rfc-editor.org/rfc/rfc1058)) states the leave-one-out rule and
its justification in Hyfae's own terms:

> "The 'simple split horizon' scheme omits routes learned from one neighbor in updates sent to that
> neighbor. 'Split horizon with poisoned reverse' includes such routes in updates, but sets their
> metrics to infinity."

> "If A thinks it can get to D via C, its messages to C should indicate that D is unreachable. …
> **C's route can't possibly go back to A, since that forms a loop.**"

And §2.2.2 — repeated verbatim ten years later in RFC 2453 §3.4.4 — settles the question:

> "**Split horizon with poisoned reverse will prevent any routing loops that involve only two
> gateways. However, it is still possible to end up with patterns in which three gateways are
> engaged in mutual deception. For example, A may believe it has a route through B, B through C,
> and C through A. Split horizon cannot stop such a loop. This loop will only be resolved when the
> metric reaches infinity and the network involved is then declared unreachable.**"

The RFC's own name for the failure mode — "**a pattern of mutual deception**", each node echoing
back a value that is really its own, laundered through a neighbour — is exactly the ticket's
concern. And RIP's real loop bound is not split horizon; it is **infinity = 16**, a TTL, with the
protocol declared impractical above diameter 15.

**A→B→C→A is literally the case the RFC names as unfixable by leave-one-out.** Reject.

Two further strikes: (i) triggered updates don't help either — "**counting to infinity is still
possible**"; (ii) leave-one-out is not even anonymity-preserving in a small network, because
differencing the aggregate you send me against the one you send someone else localizes my
contribution.

The one thing worth keeping from this branch is **Weiss's characterization of the residual error**
(§7.4): if you did run leave-one-out message passing on a cyclic graph, the error is not arbitrary —
the *ordering* is right and the *magnitude* is overconfident, in a known direction, with the error
estimable from the observed convergence rate.

### 7.2 Provenance sets — the safety property *is* the attribution property

RFC 4271 §9.1.2 ([text](https://www.rfc-editor.org/rfc/rfc4271)):

> "**AS loop detection is done by scanning the full AS path … and checking that the autonomous
> system number of the local system does not appear in the AS path.**"

This kills cycles of **any** length, deterministically, because the test inspects the whole path
rather than just the last hop. But §5.1.2:

> "AS_PATH … **identifies the autonomous systems through which routing information carried in this
> UPDATE message has passed.**"

**The self-membership test is only possible because every participant's identifier is in the
message. You cannot keep the test and drop the identifiers — the test is a query over the
identifiers.** Even BGP's mild lossy compression (AS_SET aggregation) immediately decouples the
advertised provenance from the real one (§5.1.6, §9.2.2.2).

**Bloom filters** change the size and the error direction but not the attribution.

- *Error direction is fail-safe, and this is worth knowing.* Bloom filters have no false negatives
  ([Broder & Mitzenmacher §2.1](https://www.eecs.harvard.edu/~michaelm/postscripts/im2005b.pdf):
  "remember, no false negatives!"). Applied to "have I already contributed to this?", if your
  identifier was genuinely OR'd in, all k bits are 1 and the test **must** return true. **A genuine
  loop can never be missed; the only possible error is a spurious "I'm already in the path", which
  drops a legitimate contribution.** Liveness loss, never safety loss. Prior art with this exact
  polarity: Icarus (Whitaker & Wetherall, OPENARCH 2002 — *paywalled, described from three
  independent secondary sources*).
- *Note the opposite polarity trap.* LIPSIN's zFilter
  ([SIGCOMM 2009](https://dl.acm.org/doi/10.1145/1592568.1592592)) is a *permit-list of links*, so a
  false positive **creates** deliveries and can **create** loops: "Without loop prevention, this
  will cause an endless loop of A → B → C → A." Do not carry that failure mode into reasoning about
  visited-set filters.
- *Sizing.* `f = (1 − e^{−kn/m})^k`, optimal `k = ln2·(m/n)`, giving `(0.6185)^{m/n}`. **But Bloom's
  own analysis is optimistic** — Bose et al., IPL 108(4) 2008
  ([preprint](https://cglab.ca/~morin/publications/ds/bloom-submitted.pdf)): "**We show that Bloom's
  analysis is incorrect**", `p^k` is a strict lower bound for k ≥ 2, converging only as m grows.
  Header-sized filters are squarely in the regime where this bites.
- **A Bloom filter is not a privacy mechanism.** Rothenberg et al.
  ([arXiv:0908.3574](https://arxiv.org/pdf/0908.3574v2) §4.3): "**if the attacker has knowledge of
  the complete element space … he/she can certainly try a dictionary attack by testing for presence
  of every element**." Demonstrated at scale on Bitcoin's SPV filters (Gervais et al., ACSAC 2014,
  [eprint 2014/763](https://eprint.iacr.org/2014/763.pdf)): "an SPV client who uses a modest number
  of Bitcoin addresses (e.g., < 20) risks revealing almost all of his addresses." **Hyfae's peer
  space is 10 pubkeys. It is enumerable by inspection.**
- *Silent-breakage caveat if ever adopted:* never delete, reset, resize or re-hash an accumulated
  filter mid-propagation, and pin `m`, `k` and the hash functions network-wide. Any of those
  reintroduces false negatives and destroys loop safety.

**Verdict: provenance works and is honest about what it costs. Bloom compression is a size
optimization, not an anonymity mechanism.**

### 7.3 Push-sum — anonymous *and* loop-safe, but irreducibly global

Kempe, Dobra, Gehrke, FOCS 2003
([PDF](https://www.cs.cornell.edu/johannes/papers/2003/focs2003-gossip.pdf)).

```
Algorithm 1  Protocol Push-Sum
 1: Let {(ŝ_r, ŵ_r)} be all pairs sent to i in round t − 1
 2: Let s_{t,i} := Σ_r ŝ_r ,  w_{t,i} := Σ_r ŵ_r
 3: Choose a target f_t(i) uniformly at random
 4: Send the pair (½ s_{t,i}, ½ w_{t,i}) to f_t(i) and i (yourself)
 5: s_{t,i}/w_{t,i} is the estimate of the average in step t
```

**Mass conservation** (Prop. 2.2): "the sum of all of j's contributions at all nodes i is
`Σ_i v_{t,i,j} = 1`, and hence the sum of all weights is `Σ_i w_{t,i} = n`." The introduction states
why it is load-bearing: "**the average of all sums `s_{t,i}` is always the correct average** … For
many natural protocols violating this property (for instance, Pull-based protocols), it is not
difficult to verify that they cannot converge to the true results."

**Why cycles are harmless: value is SPLIT, not COPIED.** Line 4 sends ½ and keeps ½; the halves sum
to the whole. The global totals are invariants of the dynamics *regardless of who talks to whom*,
including a choice that closes a cycle. Kempe et al. generalize this to arbitrary share matrices
with `Σ_j α_{t,i,j} = 1` — that row-stochasticity constraint **is** the loop-safety mechanism.
Topology affects only the *rate*, never the *fixed point*.

**Anonymity: yes, structurally.** The wire message is two scalars. No originator, no path, no
counter. A receiver summing `{(ŝ_r, ŵ_r)}` cannot decompose the sum. (The paper's fully-attributed
`Push-Vector` variant exists "**solely for the purpose of analysis**".) Convergence:
`O(log n + log 1/ε + log 1/δ)`.

**And here is why it cannot be Hyfae's answer.** It computes an **average over all nodes, converging
to the same value at every node**. The only per-observer knob is the initial weight vector, and the
protocol's entire purpose is to destroy the distinction between initial vectors. It answers "what
does the network think, on average", not "what should *I* think." For a system where Alice's trust
in Carol must legitimately differ from Bob's, push-sum is structurally the wrong shape.

**Fragility, worth knowing regardless.** Message loss is cheap ("if a node detects that its message
was not delivered, it sends the message to itself instead", cost `2/(1−µ)²`), but:

> "**If nodes crash during the computation, then our results do not carry over.**"

Jelasity, Montresor, Babaoglu (ACM TOCS 23(3) 2005,
[PDF](http://www.cs.unibo.it/bison/publications/aggregation-tocs.pdf)) localize it exactly: "if the
message lost is the **response** to an initiated exchange, the global average may change." Their
engineering answers are **epochs** with epoch-tagged messages and periodic restart (§4.1), and
running *t* concurrent instances with a trimmed mean. Convergence factor ρ ≈ 0.303/cycle, verified
at N = 10⁶.

**Design lesson that generalizes: mass conservation buys loop-safety and costs fragility. It
requires the transfer to be atomic; a half-completed exchange silently corrupts the invariant.**

### 7.4 Loopy belief propagation — leave-one-out, formalized

The BP message rule *is* split horizon
([Weiss & Freeman, UCB/CSD-99-1046](http://digitalassets.lib.berkeley.edu/techreports/ucb/text/CSD-99-1046.pdf)):

> `m_VW(w) ← α ∫_v ψ(V=v, W=w) ∏_{Z ∈ N(V)\W} m_ZV(v)`
> "where … **N(V)\W means all nodes neighboring V, except W.**"

Pearl 1988 states the property in prose (p. 180): "**λ_X(u_i) is not affected by π_X(u_i); the two
messages pass along the same arc (in the opposite direction) without interacting.**"

And p. 195 — the verdict:

> "When loops are present … **local propagation schemes will invariably run into trouble** …
> **messages may circulate indefinitely around these loops, and the process may not converge to a
> stable equilibrium** … **However, this asymptotic equilibrium is not coherent, in the sense that
> it does not represent the posterior probabilities of all nodes of the network.**"

**Double counting, named as the exact failure mode** (Weiss, MIT AI Memo 1616,
[handle](https://dspace.mit.edu/handle/1721.1/7249)):

> "**In a loopy graph double counting can not be avoided. Thus B will send A's information to C, but
> in the next iteration, C will send that information back to A.** … Intuitively, the explanation is
> that **although the evidence is 'double counted', all evidence is double counted in equal
> amounts.** Therefore … **the MAP estimates will be correct although the beliefs will be
> numerically wrong.** Furthermore … **the convergence rate of each node's messages tells the node
> something about the amount of double counting.**"

Two results that transfer directly:

- **Single loop** (Weiss, *Neural Computation* 12(1) 2000; quotes from the 1997 memo): the error is
  `p_i − p̃_i = (1 − λ₁/Σλ_j)(q_i − p̃_i)`, so "**the error … is small when the maximum eigenvalue
  dominates the eigenvalue spectrum**". For binary nodes, "**even if p̃ is wrong, the state that
  maximizes p̃ is guaranteed to be the state that maximizes p** … **ordinally correct**." And it is
  self-diagnosing: each node can estimate `|λ₂|/|λ₁|` from its own observed geometric convergence
  rate and correct its belief exactly.
- **Gaussian, arbitrary topology** (Weiss & Freeman, NIPS 1999 / *NC* 13(10) 2001): "**when belief
  propagation converges, it gives the correct posterior means for all graph topologies**", but
  "**the loopy variance is strictly less than the true variance — the loopy estimate is
  overconfident.**"

Their own unification: "In single loop networks with binary nodes, the **mode at each node is
guaranteed to be correct but the confidence in the mode may be incorrect**. In Gaussian networks
with multiple loops the **mean at each node is guaranteed to be correct but the confidence around
that mean will in general be incorrect**."

**Read as a design statement: leave-one-out exchange over cycles gets the *ranking* right and the
*confidence* wrong, in a predictable direction — overconfident.**

Convergence in practice is parameter-dependent, not structure-dependent
([Murphy, Weiss, Jordan, UAI 1999](https://arxiv.org/abs/1301.6725)): PYRAMID, toyQMR and ALARM
"always converged" in 8–15 iterations; QMR-DT never did, oscillating in a period-2 limit cycle. Not
predicted by graph size or loop size — "**the same structure with different parameter values may
oscillate or exhibit stable behavior**."

**Damping**, precisely what is and is not proved (Heskes, NIPS 2002):

> "**The first rather innocent one is a too large step size** … **Straightforwardly damping the
> updates is then sufficient** … **The other more serious reason for non-convergence is inherent
> instability of the fixed point, even in the limit of infinitely small step sizes. In that case,
> loopy belief propagation just does not work.**"

There is no theorem that damped BP converges in general discrete loopy models. (Contrast §2.2, where
`|λ₂| ≤ α` *is* a theorem for the linear PageRank operator — this is a real difference between the
two families, and a reason to prefer the linear one.)

### 7.5 Local push — where mass conservation and personalization coexist

Andersen, Chung, Lang, FOCS 2006
([full version](https://www.cs.cmu.edu/~15859n/RelatedWork/local_partitioning_full.pdf)).

`pr_α(s) = αs + (1−α)pr_α(s)W`. Prop. 1: "The matrix `(I − (1 − α)W)` is **nonsingular, since it is
strictly diagonally dominant**, so this equation has a unique solution." Neumann series:
`pr_α(s) = αs + α Σ_{t≥1} (1−α)^t (sW^t)`, absolutely convergent.

```
push(u):
  1. p′(u) = p(u) + α r(u)
  2. r′(u) = (1 − α) r(u) / 2
  3. For each v with (u,v) ∈ E:  r′(v) = r(v) + (1 − α) r(u) / (2 d(u))
```

**Mass is conserved exactly:** `Δ‖p‖₁ = +α r(u)`; `Δ‖r‖₁ = −α r(u)`; **`Δ(‖p‖₁ + ‖r‖₁) = 0`**. The
`(1−α)` factor does not leak mass — the α fraction is *transferred* from residual to settled, "where
it remains". Lemma 1 (`p = pr_α(s − r) ⟹ p′ = pr_α(s − r′)`) holds **per push, in any order**, which
is exactly what asynchronous neighbour-only execution needs. Theorem 1: running time
**`O(1/(εα))`, independent of the size of the graph.**

**This is push-sum's split-not-copy invariant plus an absorbing state, and it is per-observer.**
It is the scaling escape hatch for §8.

### 7.6 The structural theorem

ACL Prop. 2: "**a PageRank vector `pr_α(s)` is linear in its starting vector s**."

That linearity is the obstruction. If two observers inject into the same residual field and an
intermediate node merges the residuals into one untagged scalar, everything downstream computes
`pr_α(s₁ + s₂)` — one aggregate, not two personalized vectors. **Untagged merging of conserved mass
necessarily collapses to a single global aggregate.** Same theorem that makes push-sum global.

The cleanest demonstration, in a strict neighbour-only CONGEST model — Das Sarma, Molla, Pandurangan,
Upfal, TCS 561 (2015), [arXiv:1208.3071](https://arxiv.org/pdf/1208.3071). Their anonymous algorithm:

> "**nodes do not require to know from which source node or rather from where it receives the random
> walk coupons. Hence it is not needed to send the ID of the source node with the coupon.**"

Message = an integer count on an edge. **But the output is global PageRank.** Their per-source
algorithm forwards "coupons **having the ID of v**" and requires the destination to "contact the
source node **via direct communication**" — no longer anonymous, no longer neighbour-only.

Information-theoretic corroboration (Fogaras, Rácz, Csalogány, Sarlós, *Internet Mathematics* 2(3),
[PDF](https://projecteuclid.org/journals/internet-mathematics/volume-2/issue-3/Towards-Scaling-Fully-Personalized-PageRank--Algorithms-Lower-Bounds-and/im/1150474886.pdf)):
exact fully-personalized PageRank needs `Ω(V²)` bits of index, or `Ω(H·V)` for H personalized nodes.

**Personalization is the requirement that streams NOT merge. Anonymity-by-aggregation is the
requirement that streams NOT be labelled. Over a shared conserved-mass field these are directly
contradictory.**

### 7.7 The dilemma is a named, documented problem in the trust literature

Jøsang, Gray & Kinateder, "Simplification and Analysis of Transitive Trust Networks", *WIAS* 4(2)
2006 ([PDF](https://folk.universitetetioslo.no/josang/papers/JGK2006-WIAS.pdf)) §VII-C, "First Hand
Trust", describes Hyfae's exact scenario:

> "C passes her recommendation about E to B and D … Now B and D pass their **derived indirect trust**
> in E to A … **A is ignorant about C so that A in fact analyses a hidden graph** …
> Perceived: `(([A,B]:[B,E]) ⋄ ([A,D]:[D,E]))` ≠ Hidden: `(([A,B]:[B,C]:[C,E]) ⋄ ([A,D]:[D,C]:[C,E]))`
> … when B and D recommend `[B,E]` and `[D,E]`, **they implicitly recommend `([B,C]:[C,E])` and
> `([D,C]:[C,E])`, but A is not aware of this** … this way of passing recommendations can lead to
> incorrect analysis."

Their prescription is the attributed horn: "**We argue that B and D should pass the recommendations
explicitly as `([B,C]:[C,E])` and `([D,C]:[C,E])` … so that the relying party A knows their
origin.**" Their formal safety condition (Def. 3) is a provenance condition: "An expression … where
**every arc only appears once** is called canonical."

### 7.8 The decisive point: aggregation does not anonymize at n=10

Even granting the structural argument a workaround, aggregation fails Hyfae's anonymity goal on its
own terms, for three independent reasons.

**(i) Additive aggregates are invertible — this is a lemma.** Pavlov, Rosenschein, Topol, iTrust
2004 ([PDF](https://www.cs.huji.ac.il/~jeff/papers/rep04topol.pdf)), Lemma 1, verbatim:

> "For a reversible reputation function F that accepts n witnesses and outputs a reputation, if
> there are n − 1 dishonest witnesses, **there is no protocol that deterministically anonymously
> calculates reputation.** *Proof.* …collusion between the n dishonest agents would expose the
> reputation score of the honest witness."

At n=10 with a handful of friends each, "n−1 colluders" is two to four people who already talk to
each other.

**(ii) The one-hop aggregate is dominated by its sender's raw opinions.** In any damped scheme a
friend's vector is `v_j = (1−α)e_j + α·(their direct trust) + O(α²)`. At α=0.5, half the mass of
what your friend sends you *is* their raw opinion vector, attenuated by a publicly known constant.
"Aggregate" and "raw opinions" are one linear transform apart, and you know the transform.

**(iii) Differential deanonymization over rounds.** Aggregates are exchanged *repeatedly*. The delta
between round t and t+1, after your friend rates someone, is that raw rating scaled by a known
constant. Repeated publication of an aggregate over a slowly-changing graph leaks the increments,
and **the increments are raw opinions**. No scheme in this literature addresses this. Corroborating
the sensitivity directly, Epasto et al., NeurIPS 2022 ([arXiv:2207.06944](https://arxiv.org/abs/2207.06944)):

> "**PPR is highly sensitive to the input graph edges: the difference of only one edge may cause a
> big change in the PPR vector, potentially leaking private user data.**"

Their fix requires bounded-sensitivity PPR plus calibrated noise, with utility proved only "when the
input graph has large degrees" — the opposite of a 10-user network.

**(iv) The cryptographic literature does not rescue it.** Privacy-preserving reputation exists but is
**depth-1 and single-round** in every published scheme: Pavlov's protocols require the participant
set enumerated in advance (`O(n²)` messages for the secret-sharing variant, `O(n³)` for the verifiable
one); Gudes, Gal-Oz, Grubshtein (DBSec 2009,
[PDF](https://dl.ifip.org/db/conf/dbsec/dbsec2009/GudesGG09.pdf)) compute
`ρ(A,x) = Σ_{B_i ∈ TrustSet(A)} DTE(B_i,x)·TM(A,B_i)` — a weighted sum over A's *direct* trust set,
with no transitive step, so no cycle is even representable — and assume a semi-honest adversary plus
a partially-trusted third party. **No system named "Privacy Preserving EigenTrust" exists.** The only
iterative-and-private option found is MPC over the whole graph with a fixed committee (Cozzo, Smart,
Talibi Alaoui, CT-RSA 2021, [eprint 2021/207](https://eprint.iacr.org/2021/207.pdf)) — an
outsourcing model, not peer-to-peer.

---

## 8. Deliverables

### 8.1 (a) Can anonymity and loop-safety be reconciled?

**No — and the question is the wrong one, because the loop problem is self-inflicted and the
anonymity is unobtainable.**

Three findings, in order of decisiveness:

1. **Anonymity-by-aggregation does not work at n=10, loops or no loops.** §7.8: additive aggregates
   are invertible by lemma; the one-hop aggregate is one known linear transform away from the
   sender's raw opinions; and repeated exchange leaks the per-round deltas, which *are* the raw
   opinions. The design goal as stated cannot be met by aggregation at this scale — and it cannot be
   met by cryptography either, because every privacy-preserving reputation scheme in the literature
   is depth-1 and single-round. **Recommend dropping "aggregation anonymizes contributors" as a
   stated goal and replacing it with the property that is actually achievable and actually wanted:
   *your opinions reach your consented friends and nobody else*.** That is what NIP-44 inside a
   NIP-59 gift wrap already delivers, and it is what `ShareTrustData` already implements.

2. **The loop problem is created by choosing to gossip aggregates.** Raw signed statements are
   **idempotent** — receiving the same signed rating by two paths is a set-union no-op, not a sum.
   There is nothing to reinforce. This is why the only two production systems that compute trust
   per-node (Scuttlebutt and Freenet WoT, §9) both gossip raw signed edges and recompute locally,
   and why both cap reach at 2 hops for *bandwidth* reasons rather than correctness reasons.

3. **If you do gossip aggregates, damping is the answer and the other two mechanisms are not.**
   - *Leave-one-out:* **reject.** RFC 1058 §2.2.2 names A→B→C→A as the case split horizon cannot
     stop. It is a 2-cycle fix. Its residual error is at least characterizable (Weiss: ordering
     right, magnitude overconfident, error estimable from convergence rate) — but that is a
     consolation prize for an approximation with no bound, bought in exchange for anonymity you do
     not get.
   - *Provenance sets / bloom filters:* **reject for this purpose.** In BGP the loop test *is* the
     attribution — the same property. Bloom compression preserves the fail-safe error direction
     (never miss a loop; only drop legitimate contributions) and shrinks the header, but it is not
     privacy: the peer space is 10 pubkeys and is enumerable by inspection, so a dictionary attack
     reads the filter. Keep bloom in the back pocket as a *size* optimization if provenance is ever
     adopted for other reasons.
   - *Damping:* **accept.** It is the only one of the three that is a theorem, and the theorem is
     unusually strong: `|λ₂| ≤ α`, **independent of the graph and independent of the personalization
     vector**. A cycle of length L returns at most `α^L`. Cycles are priced, not prevented; there is
     no path memory, no TTL, no leave-one-out state. This is also exactly what EigenTrust's `a`,
     PageRank's `α`, Appleseed's `d`, GrapeRank's attenuation and Primal's `a` all are — the entire
     field converged on it.

*One promising point does exist on the frontier, worth recording but not building:* the
contradiction in §7.6 only binds if "anonymous" must include the **observer**. Local push (§7.5) is
loop-safe, per-observer, neighbour-only, asynchronous, and **contributor-anonymous** — a push message
carries a stream label and a scalar and nothing whatsoever about anyone upstream of the sender. That
is strictly weaker leakage than AS_PATH and strictly more expressive than push-sum. What it cannot
hide is *which observer's query this mass belongs to*. If contributor-anonymity at 10,000 nodes ever
becomes the requirement, that is where to look. *(This framing is inference from the algorithm's
structure, not a claim any paper makes.)*

### 8.2 (b) Which algorithm, given per-tag and two axes, one signed?

**Damped weighted-average propagation seeded at the observer** — personalized PageRank / Appleseed /
TrustRank with a singleton self-seed — **run per tag, on the quality axis only**, with the
agreement axis handled by Guha's one-step rule.

Concretely, per tag:

```
quality:    q_me = (1 − α)·e_me  +  α · Σ_j c_mj · q_j          (normalized weighted average)
agreement:  a_me(X) = Σ_j q_me(j)·a_j(X) / Σ_j q_me(j)          (ONE signed hop, applied last)
confidence: conf = 1 − exp(−input · (−ln rigor)),  input = Σ weights
```

Why this and not the others:

- **Convergence:** contraction with modulus α; `|λ₂| ≤ α` independent of graph and seed. This is a
  theorem, unlike loopy BP's damping (§7.4) or Appleseed's asserted attack resistance (§4.5).
- **Bounded:** L1 = 1 in the PPR form, or bounded to the rating range directly in the
  weighted-average form. Either fixes the "50 friends outscore 5 friends" bug in the current
  unnormalized sum.
- **Personalized:** by construction, which also supplies the sybil resistance EigenTrust needs
  pre-trusted peers for (§6.7).
- **Already half-built:** v3's `S = W1·t + W2·W3·Σ t·M` **is the first two terms of the Neumann
  series** `pr = α Σ_t (1−α)^t sW^t`, missing only the normalization. Going deeper is adding terms,
  not rewriting.

#### Where per-tag scoping breaks the standard algorithms

Flagging these explicitly, as the ticket asks:

1. **The literature's per-topic systems all have a small, closed, curated topic set.**
   Topic-Sensitive PageRank: **16** ODP categories, precomputed offline. OpenRank/Farcaster: 1,524
   channels, each seeded by its own moderators — and that is the *only* per-topic trust ever
   deployed anywhere, at any scale, by anyone (§9.4). **Hyfae's tag vocabulary is open and
   user-generated.** There is no precomputation strategy in the literature for that. Mitigation:
   compute lazily on read, per tag, and cache; rely on sparsity (most tags have a handful of raters).
   Do *not* materialize all tags.
2. **Row normalization becomes per-tag, and rows become incomparable.** EigenTrust's
   `c_ij = max(s_ij,0)/Σ_j max(s_ij,0)` is a per-rater normalization over *all* rated peers. Split
   per tag and a rater active in one tag has a row that means something different from a rater active
   in twenty. The live tree already has the mirror-image bug (`Overall` is an unweighted mean across
   tag rows, so a one-niche expert ranks equal to a twenty-tag generalist).
3. **Pre-trusted peers would have to be per-tag.** "Who is pre-trusted in `#biology`?" has no answer
   Hyfae is willing to give. Since the paper says pre-trust is *essential* to both convergence and
   collective-breaking, this alone rules out EigenTrust-as-specified. Seeding at the observer solves
   it.
4. **Tag hierarchy (`tech/programming/dart` → `tech/programming` → `tech`) has no analogue anywhere
   in this literature.** It is a **prior**, not a propagation rule. Apply it as backoff on the *local*
   trust matrix (what do I substitute when I have no rating at the precise tag) before propagation —
   never as a rule on the propagated score, which would mix incomparable normalizations.

#### Where the signed axis breaks the standard algorithms

This is the sharper break, and two independent primary sources agree on the fix.

1. **EigenTrust deletes the signed axis outright** (`max(s_ij, 0)`), by the authors' own admission
   for arithmetic convenience. Adopting it means the agreement axis does not exist.
2. **Multiplicative propagation of signed values around a cycle is pathological, not merely
   inaccurate.** Guha et al.: "**a directed cycle around which the trust/distrust values have a
   negative product imply that iterated propagation will lead a user to distrust himself!** …
   iterated propagation will over time generate a final belief that **negates and overwhelms the
   user's explicitly expressed belief.**" Plus: "the **principal eigenvector … need no longer be
   real** … **what do negative probabilities mean?**"
3. **Therefore the two axes must not run the same algorithm.** This contradicts ADR 0016 / issue 02's
   "one engine instance per axis, same algorithm, separate data". The correct split:
   - **Quality (unsigned, 0..1)** — the *kernel*. Propagates transitively, damped, normalized. This
     is the authority channel.
   - **Agreement (signed, −1..1)** — **does not propagate transitively.** One signed hop, weighted by
     the propagated quality of whoever holds the opinion. This is exactly Guha's
     `P^(k) = C_{B,α}^k · (T − D)` — trust propagates k times, one signed step applied last — which
     was the **best of 81 schemes** on 131,829 nodes.
   - Ziegler is even more conservative (zero steps: distrusted nodes forward nothing) and reaches the
     same conclusion from theory: "**We assume that distrust does not allow for making direct
     inferences of any kind.**" Guha's one-step is the better-supported middle.
4. **Corollary the design already half-knows.** `wot.Overall`'s doc comment already says agreement
   must never blend into quality. The propagation rule is the same principle at the graph level:
   *quality is the kernel; agreement rides on it and never becomes it.*

#### Where cross-observer comparability breaks — and why Hyfae doesn't need it

Every personalized metric here is explicitly non-comparable across observers. Ziegler says so in his
own text and reports that his calibration heuristic "does not succeed"; PPR vectors are L1-normalized
per observer; PageRank's own authors reported personalized results as percentiles.

**But Hyfae's actual requirement is weaker than issue 02 states.** Check both consumers:

- The 1–5 star display is shown *to one user*, reflecting *that user's* view. No cross-observer
  comparison.
- `pkg/wiki/synthesis.go` compares `wot.Overall(author)` **across authors, within one reader's
  view**. Also no cross-observer comparison.

**Hyfae needs within-observer comparability across subjects. Every algorithm surveyed provides
that.** Recommend striking the cross-user comparability requirement from issue 02 — it was
overstated, it is unobtainable, and nothing depends on it.

What *is* needed is scale stability — a weighted average bounded to the rating range, not an
unnormalized sum — which is issue 02's "normalize by the sum of contributing friend trusts" and is
already correct.

#### One idea worth stealing from production: separate confidence from average

GrapeRank (Brainstorm's shipped implementation,
`brainstorm/src/algos/customers/personalizedGrapeRank/calculateGrapeRank.js`):

```
weight_r   = influence(rater) × confidence(rating) × attenuation
input      = Σ weight_r
average    = Σ (weight_r × score_r) / input
confidence = 1 − exp(−input × (−ln rigor))
influence  = average × confidence
```

This separates **how much evidence** from **what the evidence says**. For a 10-user cold start where
most cells are empty, that is exactly the missing ingredient: today an unrated author gets a flat
neutral 2.5 and ranking degrades to "newest wins" (which `synthesis.go` already works around with an
ad-hoc endorsement bonus). With confidence, display `average` as stars and rank by
`average × confidence`, and cold start degrades gracefully instead of flatly.

Production defaults for reference — Brainstorm: `attenuation 0.85, rigor 0.5, follow rating +1 @
confidence 0.03, mute/report rating −0.1 @ confidence 0.5`. Note negative signals carry **16× the
confidence** of a positive one; that asymmetry is where the anti-abuse power comes from. (The two
GrapeRank implementations are **not parameter-compatible** — the reference library ships
`attenuation .5, follow confidence .5`. Pick one and pin it.)

#### Ranked verdict on the surveyed algorithms

| Algorithm | Verdict |
| --- | --- |
| **Damped PPR / Appleseed, self-seeded, per tag, quality axis** | **Adopt.** Converges over cycles by theorem; bounded; personalized; v3's formula is already its truncation. |
| **Guha one-step for the signed axis** | **Adopt.** Only well-supported way to handle a signed axis without cycle pathology. |
| **GrapeRank confidence term** | **Adopt.** Shipped, simple, fixes cold start. |
| **EigenTrust as specified** | Reject. Deletes negatives; global not personalized; requires a pre-trust set Hyfae won't have. Adopt its skeleton with `p = e_self`. |
| **Advogato / max-flow** | Reject outright. Global fixed seed, boolean output, needs the whole graph, non-monotone, non-deterministic, proof broken. |
| **Push-sum** | Reject for scoring. Anonymous and loop-safe but irreducibly global. *Useful elsewhere* if Hyfae ever needs a genuine network-wide aggregate. |
| **Leave-one-out / split horizon** | Reject. 2-cycles only, per RFC. |
| **Provenance / bloom** | Reject as anonymity. Keep as a size optimization if provenance is adopted. |
| **SybilGuard / SybilLimit / SybilRank** | Not applicable below ~10⁴ nodes. Borrow the attack-edge invariant and sybil-*tolerance* framing only. |

### 8.3 (c) Concrete recommendation for ~10 users that doesn't paint into a corner

**Ship now.**

1. **Wire: keep `ShareTrustData` exactly as it is.** Raw own-opinions, signed, NIP-44 inside NIP-59,
   direct friends only. It is already built, already the loop-free option, and already delivers the
   privacy property that is actually achievable. **Two bugs to fix:** `wot.Entry` drops `Agreement`,
   so the two-axis model is unimplemented at the transport layer; and there is no schema version on
   the payload.
2. **Reach: 2 hops.** One-hop exchange of own-opinions gives you your own ratings plus your friends'
   — which is what v3's formula already computes, what SSB ships (`hops: 2`), and what Coracle,
   Amethyst and Nostrudel all do in production. Guha's own data says depth buys little (error flat
   from K=1 to K=7). **Do not build epidemic multi-round exchange for ten people.**
3. **Fix the arithmetic in `pkg/v3/wot`.** Three changes, no new concepts:
   - **Normalize.** Divide by the sum of contributing weights, making `S` a weighted *average*, not a
     weighted sum. Fixes the "50 friends outscore 5 friends" bug.
   - **Rename `W2·W3` to `α`** and treat it as the damping factor, not two ad-hoc weights. At 2 hops
     it merely scales the second term — but naming it α now is precisely what avoids the corner,
     because the same constant becomes the damping factor when depth increases. Start at 0.5
     (OpenRank's value; GrapeRank's "restrictive" preset) and expose it.
   - **Add `input` and `confidence`** alongside the average, per §8.2. Rank by `average × confidence`;
     display `average`.
4. **Split the axes' treatment** (the ADR 0016 change): quality propagates and is the kernel;
   agreement takes **one signed hop weighted by propagated quality** and never iterates. Cite Guha
   and Ziegler.
5. **Storage (answers issue 15):** **one table pair with an axis discriminator**, not two pairs.
   `wot_self(axis, tag, target, score)` and `wot_peers(axis, tag, sender, target, score)`. The axes
   now run different code paths but have identical shape; a discriminator keeps the ingest path,
   pruning and tag-hierarchy backoff single-implementation. Add `input`/`confidence` as computed
   columns on the materialized score table, not on the raw tables.
6. **Sybil: build nothing.** Record the reasoning (§6.5–6.6) so it isn't relitigated: nothing in that
   literature is non-vacuous below ~10⁴ nodes, and Hyfae's bilateral consented friendship already
   satisfies Douceur's escape conditions in a way no algorithm can. Record **one design invariant**:
   one accepted friend request = one attack edge, regardless of how many keys the requester presents;
   edges are explicit human acts and are revocable.
7. **Amend issue 02:** strike cross-observer comparability. Both consumers need only within-observer
   comparability, which every algorithm here provides.

**Why this does not paint into a corner.**

- The normalized, damped 2-hop formula **is the truncated Neumann series for PPR**. Going to 3 hops,
  or to full iteration, is adding terms — no rewrite, no new wire format, no data migration.
- Going multi-round later is a wire decision that the scoring formula is indifferent to. Two options,
  both open: (i) relay raw signed statements further (SSB/Freenet route — *no loop problem at all*,
  cost is `O(edges within N hops)` storage and attribution out to N hops), or (ii) exchange vectors
  (`v_me = (1−α)e_me + α Σ c_mj v_j`, converges by contraction with modulus α, no provenance needed).
  Defer.
- At 10,000, if per-query cost bites, **ACL local push computes the same fixed point in `O(1/(εα))`
  independent of graph size**, per-observer and neighbour-only. Drop-in replacement, same answer.
- Per-tag cost stays bounded by computing lazily on read and caching. Never materialize the full tag
  space.
- If offloading ever becomes attractive, **NIP-85 `kind:30382` + `kind:10040`** is the right
  publication format — it standardizes publication only, leaves the algorithm to the provider, and
  scopes per-topic by using a distinct service key per topic. Note it; don't build it.

**Explicitly do not build:** aggregate gossip pitched as anonymity; provenance sets or bloom filters;
leave-one-out/split horizon; pre-trusted peers or any hard-wired seed; anything whose parameters
contain `√n` or `log n`.

---

## 9. Production survey: what actually runs

The short version: **nobody gossips trust aggregates friend-to-friend.** Every shipped system is
either (1) central computation over a globally-visible graph, (2) trivial hop-counting over raw
follow/mute lists the client already downloaded, or (3) one-way publication of precomputed scores by
a named vendor. The gap Hyfae is contemplating is genuinely unoccupied — which is information, not
encouragement.

| System | Algorithm | Who computes | Per-topic | Negative | On the wire | Scale |
| --- | --- | --- | --- | --- | --- | --- |
| **NIP-85** | *none — publication format only* | provider (unspecified) | no (only via distinct service keys) | metrics only | signed 30382/30383/30384/30385 + 10040 pointer | spec |
| **GrapeRank / Brainstorm** | iterative weighted avg, attenuation 0.85, `conf = 1−e^(−input·(−ln rigor))`, ≤60 iters @ 1e-3 | central, per-operator (strfry + Neo4j) | designed yes, deployed no | **yes** — mute/report −0.1 @ conf 0.5 | raw kinds 0/3/1984/10000 in; 30382 out | 200–300k nodes, ~8M edges |
| **Vertex Lab** | Monte-Carlo PageRank, α=0.85, 100 acyclic walks/node | central hosted DVM | no | no | DVM 5312–5315 / 6312–6315 | whole kind-3 graph |
| **Primal** | **TrustRank**, a=0.85, 20 iters, NIP-05 seed, every 3 h | central | no | admin filterlist | nothing (internal Postgres) | positional cutoffs at 50k/100k |
| **Amethyst** | `\|{my follows who follow X}\|` — 2 hops, no iteration; separately, 1-hop report counting | client (desktop only) | no | yes (NIP-56 reports) | kinds 3, 1984, 10000 | disabled above 2000 follows |
| **Coracle / Welshman** | `followsWhoFollow(X) − followsWhoMute(X)` | client | no | yes (public mutes) | kinds 3, 10000 | 2 hops |
| **Nostrudel** | BFS hop distance, unreachable=1000, "overmuted" pruning | client | no | yes | kinds 3, 10000 + a shipped 1.1 MB graph blob | depth 2 |
| **Pubky Nexus** | seeded PageRank `t = αv + (1−α)Mt`, α=0.35, ≤200 iters | central indexer | no | no (FOLLOWS only) | internal | operator-seeded |
| **Bluesky** | **none** — set union over a DID list | appview | label values only | labels/blocks | signed labels; `atproto-accept-labelers` header | ≤20 labelers/user |
| **Scuttlebutt** | Dijkstra, weights `{+1, −1, −2}`, cutoff `hops`=2 | **fully per-client** | no | **yes**, with subtree pruning | **raw `contact` msgs; the hops table is never transmitted** | ~10⁴ feeds |
| **OpenRank / Farcaster** | **EigenTrust**, α=0.5, ε=1e-6/n | central | **yes — 1,524 channels, seeded by each channel's moderators** | engine yes, data no | JSON `{i,j,v}` to `/basic/v1/compute` | ~975k FIDs; **defunct 2026-06** |
| **Freenet WoT** | rank (BFS over positive edges) → capacity `[100,40,16,6,2,1]` → `Σ trust×capacity/100` | **per-node, locally** | no | **yes** — negative trust ⇒ capacity 0 | raw signed trust lists | ~10³–10⁴ |

### 9.1 NIP-85 standardizes publication, not computation

> "Certain Webs of Trust calculations require access to a large volume of events and/or computing
> power, making it virtually impossible to perform them directly on clients. This NIP allows users
> to offload such calculations to declared trusted service providers." … "Each provider can offer
> their own ways to calculate such values."

Kinds: 30382 (user), 30383 (event), 30384 (addressable), 30385 (NIP-73 id); only **30382 is in the
README kind table**. `kind:10040` declares providers per-metric:
`["30382:rank", "<service key>", "<relay hint>"]`, optionally NIP-44-encrypted so provider choices
stay private. `rank` is a single scalar normalized 0–100. **Per-topic scoping only via distinct
service keys** — "Service providers MUST use different service keys for distinct algorithms,
including a key per user when the algorithm is personalized."

The one social mechanism: clients SHOULD download the `kind:10040` of everyone in the user's follow
list to build a provider picker. That gossips *pointers to vendors*, never trust values.

### 9.2 The two systems that genuinely compute per-node both gossip raw edges

**Scuttlebutt.** `ssb-friends/contacts.js`: `blocking → −1`, `following → +1`, else `−2`; Dijkstra
with `add(a,v) = null if a < 0` (never route *through* a negative node) and positive-beats-negative
at equal distance. Default `{hops: 2}`. **The computed hops table is never transmitted** —
`ssb-friends` declares `hops`/`graph` in its muxrpc manifest but exports no `permissions` object, so
a remote peer literally cannot call it. Propagation is second-order and structural: you replicate B,
therefore you learn B's raw `contact` messages, therefore you discover C.

**Freenet plugin-WebOfTrust**, ~20 years in production:

```java
protected static final int capacities[] = {
    100, // Rank 0 : Own identities
    40,  // Rank 1 : directly trusted by own identities
    16, 6, 2, 1
};
```

`rank` is BFS distance over **positive edges only** (`if(getTrust(source,target).getValue() <= 0)
return MAX_VALUE` — a negatively-trusted identity cannot hand down a rank), then
`score(target) = Σ_trusters trust(truster,target) × capacity(truster) / 100`. Its own source comments
cite Advogato. Every node computes this locally from raw signed trust lists it downloaded.

**Both chose raw-edge gossip over aggregate gossip, and both cap reach at ~2 hops for bandwidth, not
for correctness.** That is a strong signal for §8.3.

### 9.3 The Nostr clients are all doing 2-hop set arithmetic

Coracle/Welshman is the whole story in five lines:

```js
export const getWotScore = (pubkey, target) => {
  const follows = pubkey ? getFollowsWhoFollow(pubkey, target) : getFollowers(target);
  const mutes   = pubkey ? getFollowsWhoMute(pubkey, target)  : getMuters(target);
  return follows.length - mutes.length;
};
```

Amethyst's `WoTService` is `|{my follows who follow X}|`, desktop-only, disabled above 2000 follows,
and drives only an avatar badge and search ordering — the *actual* content filter is 1-hop report
counting (`reports.countReportAuthorsBy(followingKeySet()) < reportWarningThreshold`, a literal
implementation of NIP-56's suggestion). Amethyst also contains a full GrapeRank implementation
(`quartz/.../experimental/graperank/`, Gauss-Seidel, 2575-line crawler) — but it is an **operator
CLI** (`amy graperank crawl|score|publish`) that publishes `kind:30382`, i.e. the same vendor model.

### 9.4 The only per-topic trust ever deployed is dead

OpenRank/Karma3's per-channel Farcaster rankings: **seed set per channel = the channel's `leadfid` +
`moderatorfids`**, local trust restricted to in-channel interactions, and — a nice touch worth
copying — if a channel has no active seed they deliberately fall back to uniform pre-trust ("trust
all channel users equally if mods are not doing their job"). 1,524 channels. Their docs confirm: "we
only consider interactions between profiles active in that channel and do not give importance to a
user's global rank."

Karma3 Labs wound the company down **2026-06-16**. The decentralized-compute story
(`openrankprotocol/openrank`, `openrank-avs`, `openrank-tee`) is archived or Sepolia-only; on-chain
scores last updated 2024-12-06. Farcaster itself never used it (`farcasterxyz/client` has zero
references); Warpcast runs in-house spam labels.

Their EigenTrust implementation is canonical and worth reading (`Karma3Labs/go-eigentrust`,
`pkg/basic/eigentrust.go`): `t ← (1−a)C^T t + ap`, α=0.5, ε=1e-6/n, L2 convergence, zero rows
replaced by `p`. Notably it handles negatives **not by clamping** — `ExtractDistrust` pulls negatives
into a separate sign-flipped matrix and `DiscountTrustVector` subtracts afterward — though every
Farcaster edge weight is positive, so it was never exercised. (Their docs claim negatives are
"clipped at zero", contradicting their code.)

### 9.5 Bluesky has no trust propagation at all

`grep -rniE "endorse|delegat|transitive|vouch"` over the entire `atproto/lexicons/` tree returns
**zero hits**. Labeler subscription is a flat list of DIDs with no weights
(`app.bsky.actor.defs#labelersPref`), composed by **set union**, capped at 20, and **not public** —
so it couldn't be a propagation substrate even in principle. "Trusted verifiers" is a boolean column
set centrally by Bluesky. "Followed by N people you follow" (`getKnownFollowers`) is a 2-hop set
intersection marked "present only in selected cases, as an optimization" — display only.

### 9.6 Two near-misses worth knowing

- **TrustNet** (`cblgh/trustnet`) wires **Appleseed** (`appleseed(rootid, trustAssignments, 200,
  0.85, 0.01)`) with per-*trust-area* weighted assignments — i.e. per-topic Appleseed for an
  SSB-adjacent world. Last commit 2022-05-16; no dependent package exists. This is the closest
  anyone has come to Hyfae's design.
- **GrapeRank's scorecard→rating conversion** is *specified* in the notation doc
  (`r.rater = S.observer, r.score = S.average, r.confidence = S.confidence, r.context = S.context`)
  — exactly the interface a trust-table gossip protocol would need. The reference implementation
  leaves it as a TODO at `packages/calculator/index.ts:57`: `// TODO get scores for each rater from
  worldview input cards`. **The closest thing in production to trust-table exchange is a comment.**

---

## 10. Sources

**EigenTrust / PageRank**
[EigenTrust](http://nlp.stanford.edu/pubs/eigentrust.pdf) ·
[PageRank 1999-66 (Wayback)](https://web.archive.org/web/2019/http://ilpubs.stanford.edu:8090/422/1/1999-66.pdf) ·
[Deeper Inside PageRank](http://langvillea.people.cofc.edu/DeeperInsidePR.pdf) ·
[Second Eigenvalue of the Google Matrix](https://nlp.stanford.edu/pubs/secondeigenvalue.pdf) ·
[Scaling Personalized Web Search](http://infolab.stanford.edu/~glenj/spws.pdf) ·
[Topic-Sensitive PageRank](http://www-cs-students.stanford.edu/~taherh/papers/topic-sensitive-pagerank.pdf) ·
[Analytical Comparison of Approaches to Personalizing PageRank](https://nlp.stanford.edu/pubs/haveliwala2003personalizing.pdf)

**Trust metrics**
[Advogato trust metric (Wayback 2004)](https://web.archive.org/web/20040806085556id_/http://www.advogato.org/trust-metric.html) ·
[Levien & Aiken, USENIX Sec '98](https://www.usenix.org/legacy/publications/library/proceedings/sec98/full_papers/levien/levien.pdf) ·
[Levien thesis draft](http://www.levien.com/thesis/compact.pdf) ·
[Ruderman's break of the Advogato proof](https://www.squarefree.com/2005/05/26/advogato/) ·
[Ziegler dissertation (Appleseed, ch. 5)](https://d-nb.info/975319213/34) ·
[Guha et al., Propagation of Trust and Distrust](https://snap.stanford.edu/class/cs224w-readings/guha04trust.pdf) ·
[Jøsang, Gray & Kinateder, Transitive Trust Networks](https://folk.universitetetioslo.no/josang/papers/JGK2006-WIAS.pdf)

**Sybil**
[Douceur, The Sybil Attack](https://www.microsoft.com/en-us/research/wp-content/uploads/2002/01/IPTPS2002.pdf) ·
[SybilGuard](https://www.comp.nus.edu.sg/~yuhf/sybilguard-sigcomm06.pdf) ·
[SybilLimit](https://www.comp.nus.edu.sg/~yuhf/yuh-sybillimit.pdf) ·
[SybilInfer](https://www.princeton.edu/~pmittal/publications/sybilinfer-ndss09.pdf) ·
[SybilRank (NSDI '12)](https://www.usenix.org/system/files/conference/nsdi12/nsdi12-final42_2.pdf) ·
[Mohaisen et al., Measuring the Mixing Time of Social Graphs](https://conferences.sigcomm.org/imc/2010/papers/p383.pdf) ·
[Viswanath et al., Analysis of Social Network-Based Sybil Defenses](https://ccs.neu.edu/home/amislove/publications/Sybil-SIGCOMM.pdf) ·
[Viswanath et al., Design Space of Sybil Defenses (COMSNETS '12)](https://www.mpi-sws.org/~gummadi/papers/sybil_defense.pdf)

**Loop safety**
[RFC 1058 (RIP)](https://www.rfc-editor.org/rfc/rfc1058) ·
[RFC 2453 (RIPv2)](https://www.rfc-editor.org/rfc/rfc2453) ·
[RFC 4271 (BGP-4)](https://www.rfc-editor.org/rfc/rfc4271) ·
[Broder & Mitzenmacher, Network Applications of Bloom Filters](https://www.eecs.harvard.edu/~michaelm/postscripts/im2005b.pdf) ·
[Bose et al., On the false-positive rate of Bloom filters](https://cglab.ca/~morin/publications/ds/bloom-submitted.pdf) ·
[LIPSIN](https://dl.acm.org/doi/10.1145/1592568.1592592) ·
[Rothenberg et al., in-packet Bloom filters](https://arxiv.org/pdf/0908.3574v2) ·
[Gervais et al., Bitcoin SPV Bloom privacy](https://eprint.iacr.org/2014/763.pdf) ·
[Kempe, Dobra, Gehrke, Push-Sum](https://www.cs.cornell.edu/johannes/papers/2003/focs2003-gossip.pdf) ·
[Jelasity, Montresor, Babaoglu, Gossip-based aggregation](http://www.cs.unibo.it/bison/publications/aggregation-tocs.pdf) ·
[Weiss & Freeman, UCB/CSD-99-1046](http://digitalassets.lib.berkeley.edu/techreports/ucb/text/CSD-99-1046.pdf) ·
[Weiss, MIT AI Memo 1616](https://dspace.mit.edu/handle/1721.1/7249) ·
[Murphy, Weiss, Jordan, Loopy BP empirical study](https://arxiv.org/abs/1301.6725) ·
[Andersen, Chung, Lang, Local Graph Partitioning](https://www.cs.cmu.edu/~15859n/RelatedWork/local_partitioning_full.pdf) ·
[Das Sarma et al., Fast Distributed PageRank](https://arxiv.org/pdf/1208.3071) ·
[Fogaras et al., Towards Scaling Fully Personalized PageRank](https://projecteuclid.org/journals/internet-mathematics/volume-2/issue-3/Towards-Scaling-Fully-Personalized-PageRank--Algorithms-Lower-Bounds-and/im/1150474886.pdf) ·
[Pavlov, Rosenschein, Topol, Privacy in Decentralized Additive Reputation](https://www.cs.huji.ac.il/~jeff/papers/rep04topol.pdf) ·
[Gudes, Gal-Oz, Grubshtein, Computing Trust While Preserving Privacy](https://dl.ifip.org/db/conf/dbsec/dbsec2009/GudesGG09.pdf) ·
[Epasto et al., Sensitivity-Bounded Personalized PageRank](https://arxiv.org/abs/2207.06944) ·
[Cozzo, Smart, Talibi Alaoui, Secure PageRank](https://eprint.iacr.org/2021/207.pdf)

**Production**
[NIP-85](https://raw.githubusercontent.com/nostr-protocol/nips/master/85.md) ·
`Pretty-Good-Freedom-Tech/graperank-nodejs`, `Pretty-Good-Freedom-Tech/brainstorm` ·
`vertex-lab/relay` ·
`vitorpamplona/amethyst` (`commons/.../wot/WoTService.kt`, `quartz/.../experimental/graperank/`) ·
`coracle-social/coracle`, `@welshman/app` ·
`mmalmi/nostr-social-graph` ·
`primal-server` (`src/trustrank_maker.jl`) ·
`pubky/pubky-nexus` (`nexusd/src/trust/engine.rs`) ·
`Karma3Labs/go-eigentrust`, `Karma3Labs/farcaster-graph` ·
`ssbc/ssb-friends`, `ssbc/layered-graph`, `dominictarr/dynamic-dijkstra` ·
`hyphanet/plugin-WebOfTrust` (`src/plugins/WebOfTrust/WebOfTrust.java`) ·
`bluesky-social/atproto` (`lexicons/com/atproto/label/defs.json`) ·
`cblgh/trustnet`

## 11. Caveats and unverified claims

- **Paywalled, substituted:** Ziegler & Lausen *ISF* 2005 (used Ziegler's dissertation ch. 5, same
  author, same material); Weiss *Neural Computation* 12(1) 2000 and Weiss & Freeman *NC* 13(10) 2001
  (used MIT AI Memo 1616 and UCB/CSD-99-1046 + NIPS-99; claims match the journal abstracts in
  substance, claim numbering is the tech reports'); Levien 2009 book chapter (not retrieved);
  Icarus/OPENARCH 2002 (described from three independent secondary sources); Su & Wu IEEE TSP 2015
  (via the open-access JMLR restatement).
- **Derivations, not quotes:** EigenTrust's `Θ(nnz(C))` per-iteration traffic and the `c_ji`
  recovery-by-division argument; Advogato's `O(f·(m+n))`; SybilLimit's `w₀ ≈ 0.7` / `r₀ ≈ 3–4`
  back-derived from its Table 2; the n=10 extrapolations in §6.5; the "n ≳ 100 × tolerable attack
  edges" rule; the observation that cross-personalization-vector scores are incomparable (inference
  from L1 = 1 plus the Linearity Theorem, corroborated only indirectly by PageRank's use of
  percentiles); the §8.1 note that local push is contributor-anonymous but observer-identified.
- **Not found, despite searching:** any published Bloom-filter compression of BGP AS_PATH for loop
  detection; any system named "Privacy Preserving EigenTrust"; any production system anywhere doing
  friend-to-friend gossip of trust *aggregates*.
- **Theorem statements taken verbatim but proofs not verified** (deferred to tech reports in the
  conference versions): SybilGuard Thm 1, SybilLimit Thm 3, SybilRank Thm 1.
- **Second-hand:** nostr.band's algorithm (closed source; `trust.nostr.band` refused connection).
  `@nostr-wot/*` npm packages (obscure, Aug 2026, low confidence). OpenRank's ~975k ranked FIDs
  (measured by probing leaderboard offsets, not a published figure).
- `ilpubs.stanford.edu:8090` was down throughout; canonical Stanford report URLs were served from
  `web.archive.org` or author mirrors. Content is the authors' PDFs; only hosting differs.
