# Official thesis assignment (zadání) — draft for IS MU

**Purpose.** Text to be entered by the advisor into IS MU (Rozpis témat → zadání) for the
autumn-2026 DP. Once confirmed by student + advisor + programme guarantor it cannot be changed
(FI rules §1.1.4), and the committee grades primarily against it (§2.1).

**This is the slimmed revision** (this session): the graded list was cut from eleven
requirements to eight, centred on the distributed substrate, the trust model, and
trust-weighted distributed moderation. The wiki, delivery, and private coordination are
demoted to a context paragraph (delivered, not individually graded). Requirement (d) no
longer asks for a formal proof (none exists — it asks for a precise statement, a
justification, and test enforcement, which do). Requirement (g) no longer claims
preliminary measurements exist (they do not — the evaluation is named as work of the
thesis itself, with the existing harnesses as its starting point). The title is unchanged.

**Metadata as declared in the thesis source** (`Fithesis4-diplomka/fi-pdflatex.tex:47-62`):

| field | value |
|---|---|
| type | `mgr` → diplomová práce (DP, master's) |
| university / faculty | Masarykova univerzita / Fakulta informatiky |
| department | Department of Computer Systems and Communications — advisor's to set, confirm once |
| author | Bc. René Češka |
| advisor | doc. RNDr. Eva Hladká, Ph.D. |
| language | English |

**Title** (must be byte-identical in IS and on the title page, FI rules §1.1.5):

> A decentralised peer-to-peer social network with multi-layer content verification

Old title in the thesis source is `P2P/F2F social network` — replace it in both places.
If a Czech title is ever needed, the correct form is
*Descentralizovaná peer-to-peer sociální síť s víceúrovňovým ověřováním obsahu*.

---

## 1. Assignment text — paste into IS MU

Text zadání / Assignment (English, since the thesis is in English, per FI §1.1.5):

```text
Online social networks concentrate two powers in one operator: the power to connect
people, and the power to decide what counts as true. Decentralised and peer-to-peer
alternatives remove the first by design, and in doing so also remove the second --
along with the fact-checkers, moderators and edit histories that a central operator
supplies. The result is an open problem: a social network with no operator has no
place to put verification. A reader can neither ask who vouched for a claim nor
inspect how a judgement about it was reached, and the judgements that do exist --
replies, reposts, blocks -- were never designed to mean anything in common.

The aim of the thesis is to design, implement and evaluate a decentralised
peer-to-peer social network in which content verification is a property of the
protocol rather than of an operator, so that a reader can see who judged a claim,
on what grounds, and how much the reader trusts those judges.

Work already carried out established the core of the system; it is to be verified,
evaluated and documented in the thesis text. The following are required:

a) A survey of the state of the art: decentralised social networks (Nostr,
   ActivityPub/Fediverse, Secure Scuttlebutt and similar), systems of reputational
   trust, and community-driven fact-checking (notably X's Community Notes).
   Identify concretely what none of them provides for verification without a
   central authority, and derive the requirements the thesis addresses from that
   gap rather than from preference.

b) The design and implementation of a modular peer-to-peer client. The client is
   built as a set of feature modules behind a single module contract, over a shared
   event-driven core with local persistent storage, exposed to a cross-platform
   user interface through a language boundary. The architecture, the contract, and
   the reasons for the module boundaries are to be presented as a contribution in
   their own right, including how the design was reached by measuring duplication
   in an earlier implementation.

c) The wire protocol. Events follow the Nostr protocol, so the system remains
   compatible with standard relays and clients; the thesis is to state which
   standard parts are reused, which event kinds are defined beyond the
   specification, and how a system that extends a public protocol avoids breaking
   the ecosystem it extends. Interoperability with unmodified third-party relays is
   to be demonstrated, not merely asserted.

d) The trust model. Judgements separate into two axes that must not be conflated:
   agreement with a claim, and assessment of the quality of the person or source
   making it. Per-topic trust in a person is derived from quality assessments and
   propagated over at most two hops with damping; agreement is never derived,
   never propagated and never attributed to the reader, because chaining signed
   opinions across hops both produces arithmetically incoherent values and
   manufactures a consensus that nobody stated. This invariant is to be stated
   precisely in the design, justified, and enforced by automated tests covering the
   propagation rule; a formal proof is not required.

e) Trust-weighted distributed moderation. A flag is a signed label attached to
   content; flags are tallied with weights derived from the flagger's standing in
   the reader's web of trust, including dedicated trust axes for flagging and for
   the value being flagged, and a small benefit of the doubt for unscored flaggers
   inside the graph, scaled by graph distance. Judgements on a flag are
   collaborative: an agreeing vote applies the label for the voter and raises the
   flagger's trust on the axes the flag touched; a disagreeing vote rejects it and
   lowers the same axes -- moderation is performed by the network of readers
   rather than delegated to an operator. Effects are value-based and extensible
   (blurring, hiding behind a reveal, detaching a post from a tag's feed), apply
   only to the individual user who opts into them, can be switched off entirely,
   and allow posters to self-label their own content where the value permits. The
   system offers no mechanism for network-wide content removal; the thesis is to
   argue why that is a design requirement and not a missing feature.

f) A working implementation used by its author and usable by others, with a test
   strategy that is described and justified rather than merely present (unit,
   integration and end-to-end tests against real public relays, and the automated
   check that keeps the backend and user-interface contracts from drifting apart),
   documentation that lets a third party build and run it, and a durable record of
   the design decisions with their alternatives and the facts that overturned some
   of them -- the thesis should treat that record as evidence for its own claims.

g) Evaluation, with a stated methodology, of at least two of the following:
   behaviour of the trust-propagation rule under adversarial or randomised graphs,
   including what the two-hop damping costs in coverage; robustness of the
   trust-weighted flag tally, in particular how many colluding low-trust flaggers
   it takes to reach each effect tier; and the protocol overhead the verification
   layers add over a plain Nostr client. The evaluation is work of the thesis
   itself: no measurement suite exists yet, and the existing harnesses -- a
   multi-peer simulator and an end-to-end suite against public relays -- are its
   starting point. Unfavourable results are to be reported as such.

h) The thesis text itself: the design and its rationale, alternatives considered
   and rejected with reasons, and an honest account of limitations -- in particular
   that the privacy guarantee is friend-scoped rather than cryptographic, that no
   sybil defence is claimed, and that the system has not been operated at a scale
   where one would matter.

Beyond the graded requirements, the delivered system also includes a distributed
collaborative wiki of immutable event-carried revisions with an explicit history
graph, merge requests, endorsements and forks; serverless content delivery -- relay
selection computed as a set-cover problem over published relay lists with background
convergence, gap-detecting content recovery from peers, and content-addressed
multi-route media retrieval; encrypted, pseudonymity-preserving transport for
friendship, direct messages and trust-share exchange; and unified search across
profiles, tags and articles. These are part of the delivered implementation and may
be reported on, but they are not individually graded requirements.

Beyond the core requirements above, the following are designed and partially
prepared but are NOT required for a successful defence; the committee should expect
whichever of them are reported on, and should not expect any in particular: a
stance-annotated discussion tier in which replies declare whether they support or
dispute the claim they anchor to; an escalation path that turns a repeatedly
disputed post into a wiki article; user key-custody tooling and delegated signing
across devices; private groups with collective key agreement; additional network
transports; and sybil resistance. Should any of these be implemented, the thesis is
to present it as exploratory work and evaluate it accordingly.

The practical part of the thesis is the implementation, which is to be submitted as
an appendix under a permissive licence (BSD or Apache) together with material that
lets a reader run and test it. The written part is expected to be of the
recommended extent for a master's thesis.
```

---

## 1b. Short form — same content, ~half the length

The full version is longer than most IS assignments in practice — roughly one printed
page is the comfortable size, and a long assignment is harder for a guarantor to
approve and easier to pick apart line by line. The version below keeps every graded
requirement, the context paragraph for the delivered-but-ungraded features, the
extensions tier and the honesty clauses. Prefer it unless the advisor wants the
detailed one.

```text
Online social networks concentrate two powers in one operator: the power to connect
people, and the power to decide what counts as true. Decentralised alternatives remove
the first by design, and with it also the fact-checkers, moderators and edit histories
a central operator supplies. A social network with no operator therefore has no place
to put verification: a reader can neither ask who vouched for a claim nor see how a
judgement about it was reached.

The aim of the thesis is to design, implement and evaluate a decentralised
peer-to-peer social network in which content verification is a property of the protocol
rather than of an operator, so that a reader can see who judged a claim, on what
grounds, and how much the reader trusts those judges. The core of the system exists
and is to be verified, evaluated and documented. The following are required:

a) A survey of decentralised social networks (Nostr, ActivityPub, Secure Scuttlebutt),
   systems of reputational trust, and community fact-checking (notably X's Community
   Notes), deriving the thesis requirements from the gap none of them closes.
b) The design and implementation of a modular peer-to-peer client: feature modules
   behind one module contract, over a shared event-driven core with local persistent
   storage, driving a cross-platform user interface through a language boundary; the
   module contract is to be justified by measurement rather than preference.
c) A wire protocol built on Nostr, remaining compatible with standard relays and
   clients; reuse of standard parts and the event kinds defined beyond the
   specification are to be stated, and interoperability with unmodified third-party
   relays demonstrated.
d) The trust model: judgements separate into agreement with a claim and assessment of
   a source's quality; per-topic trust in a person derives from quality assessments
   and propagates over at most two hops with damping, while agreement is never derived,
   propagated or attributed to the reader. This invariant is to be stated precisely in
   the design, justified, and enforced by automated tests; a formal proof is not
   required.
e) Trust-weighted distributed moderation: flags are signed labels tallied with weights
   from the flagger's standing in a web of trust, including dedicated trust axes for
   flagging and for the value flagged; collaborative agree/disagree votes apply or
   reject a flag for the voter and adjust the flagger's trust on the axes the flag
   touched. Effects (blurring, hiding behind a reveal, detaching a post from a tag's
   feed) are value-based, apply only to the user who opts into them, can be switched
   off, and allow posters to self-label their own content where the value permits.
   The system offers no mechanism for network-wide content removal; the thesis is to
   argue why that is a design requirement and not a missing feature.
f) A working implementation with a test strategy that is described and justified,
   end-to-end tests against public relays, an automatically checked contract between
   backend and user interface, documentation that lets a third party build and run it,
   and a durable record of design decisions with the facts that overturned some of them.
g) An evaluation with a stated methodology of at least two of: the behaviour of the
   trust-propagation rule on synthetic and adversarial graphs, including what two-hop
   damping costs in coverage; the robustness of the trust-weighted flag tally, in
   particular how many colluding low-trust flaggers it takes to reach each effect
   tier; and the protocol overhead the verification layers add over a plain Nostr
   client. The evaluation is work of the thesis itself, starting from the existing
   multi-peer simulator and public-relay end-to-end suite. Unfavourable results are to
   be reported as such.
h) A thesis text that presents the design with its rejected alternatives and an honest
   account of limitations, in particular that the privacy guarantee is friend-scoped
   rather than cryptographic, that no sybil defence is claimed, and that the system has
   not been operated at scale.

The delivered system further includes a distributed collaborative wiki, serverless
content delivery (relay set-cover selection, gap-detecting recovery, content-addressed
multi-route media), encrypted private coordination, and unified search; these are part
of the implementation but are not individually graded requirements.

Beyond these requirements, the following are designed and partly prepared but NOT
required for a successful defence: a stance-annotated discussion tier; escalation of
repeatedly disputed posts into wiki articles; key-custody tooling and delegated signing
across devices; private groups with collective key agreement; further network transports;
and sybil resistance. Anything of this kind that is implemented is to be presented and
evaluated as exploratory work.

The practical part is the implementation, to be submitted as an appendix under a
permissive licence (BSD or Apache) with material allowing a reader to run and test it.
```

Trim candidates if the advisor asks for still less: the second half of (a) (derivation
claim), and the closing paragraph of (h) — but keep the "not individually graded" and
"Beyond these requirements" paragraphs intact: the first is what keeps the delivered
wiki/delivery/search from being read as graded promises, and the second is what keeps
unfinished work from reading as unmet requirements.

---

## 2. Recommended literature — paste into IS MU

See `literature.md` in this directory, re-centred on the graded core: trust and
reputation, community moderation, and the Nostr substrate. 12 entries; three
acquisitions flagged (Richardson–Kumar, EigenTrust, a real Community Notes
evaluation). Cut to ≤12 as it stands; never drop the Nostr NIPs, Golbeck, Douceur or
the Community Notes entry.

Requirement (a) is worded as "deriving the thesis requirements from the gap none of them
closes" on purpose: the existing bibliography is strong on misinformation-spread and
weak on exactly the systems and trust literature v2 rests on, so (a) is real remaining
work rather than a formality — see §4.

---

## 3. Notes for the advisor (do not paste)

### On programme fit: Software Engineering (nmgr_swing), and what that makes strong

The programme is **Softwarové inženýrství / Software Engineering** (navazující magisterský,
guarantor doc. RNDr. Radek Ošlejšek, Ph.D.), whose stated aim is systematic support of
designing, developing, testing, deploying and operating software systems, and whose graduates
are described as prepared for senior developer and DevOps roles. Two consequences:

- **There is no fit problem to solve.** FI §1.1.1 asks only for a framework relation to the
  programme, and a large distributed software system is squarely inside a software-engineering
  programme. (An earlier draft of this file worried the topic might read as too far from the
  declared department; that worry was based on a wrong assumption about the programme and is
  withdrawn.)
- **The project's strongest SE material should be foregrounded, because it is genuinely good
  and it is the material a software-engineering committee is equipped to judge.** Not the
  networking detail, but: a module contract derived from *measured* duplication (ADR 0002
  records 43% of four modules' executable code -- 1,497 of 3,454 lines -- as substrate
  plumbing rather than domain logic, and says so as its evidence base); a bottom-up migration
  from a broken v1 substrate to v3 with the old tree kept as reference and one named cutover
  point (ADR 0001); twenty-six ADRs, two of which carry dated amendments that rescind part of
  themselves -- ADR 0003 and ADR 0022, both amended 2026-09-19; and an **automatically
  enforced backend↔frontend contract** that fails a test when the two drift
  (`pkg/v3/apidoc_freshness_test.go` + `frontend/test/backend_contract_conformance_test.dart`).

The ADR-amendment story and the enforced-contract story are the two to put on slides. They
are what separate this from the common "it works, here are screenshots" implementation DP.
Requirements (b) and (f) are worded to claim them; the short form compresses them, so if you
use the short form, restore (b)'s clause about the module contract being derived from
measurement.

Who signs it is worth knowing, and worth checking once. FI's English guidance says the
official assignment is "approved by the guarantors of the fields of study" (*garant oboru*),
and `nmgr_swing` is a **specialisation block** within the Informatics master's programme
rather than a standalone programme — doc. Ošlejšek is the block's guarantor. So whether his
signature or the programme guarantor's lands on your zadání is a detail of the current
organisation, not something this file can assert; IS will show you the right person.

Requirements (b), (c) and (f) also keep the systems depth visible — protocol design,
event-driven architecture, testing discipline — which the programme explicitly covers.
Verification, trust and moderation remain framed as the *problem being solved*.

### One metadata field to confirm with the advisor

`department = Department of Computer Systems and Communications` is what the thesis source
declares today (`fi-pdflatex.tex:52`). In fithesis this field names the department where the
work was created, i.e. normally the advisor's own, and it is the advisor's to set. It is not
derived from the programme, and the assignment's title is what must match IS verbatim -- the
department is not checked against the programme. So: leave it to doc. Hladká, but verify the
string once, because a wrong department on the title page looks like carelessness in a
document the committee reads first.

### Why the two-tier structure — and the honest version of "already built"

FI §2.1: an ambitious assignment tolerates small deviations; minimalist fulfilment of an
easy one "téměř určitě povede k zamítnutí". The operative policy of this draft:

**The graded list contains no unbuilt system functionality.** Every lettered requirement
that describes system behaviour (b)–(f) is satisfied by code in the repository today (see
`evidence.md`). The two writing-side requirements — (a) the survey and (g) the evaluation —
are work inherent to any thesis, not system scope, and are marked doc-side in the evidence
table. (g) says so explicitly in its own text: no measurement suite exists yet, and the
evaluation is work of the thesis itself.

The two paragraphs after the graded list do the rest. The "delivered system further
includes" paragraph keeps the wiki, delivery, private coordination and search visible as
real work without grading them item-by-item. The "beyond the core requirements" paragraph
buys credit for anything finished later without turning unfinished work into visible
non-compliance — an unfinished numbered item is exactly what an opponent's review reads
as a missed requirement.

Earlier drafts of this file claimed "(a)–(k) are all satisfiable by work already in the
repository". That was never true of the evaluation and is not the claim this draft makes.

### Items (d) and (g) are deliberately honest — the items to protect

Requirement (d) asks for the invariant "stated precisely in the design, justified, and
enforced by automated tests; a formal proof is not required". This is exactly what exists
(see evidence.md: the named rating tests pin the never-derive/never-propagate rule; the
reasoning is in ADR 0008/0009; no formal statement exists anywhere in the repo, and the
assignment must not promise one). An earlier draft said "stated formally" — that would
have been an unmet promise.

Requirement (g) is the one genuinely remaining work, and is worded as such. An
implementation-only DP is the most common kind on FI, and is defensible; but pairing it
with one measured evaluation moves it out of the "cut-and-paste of a design doc"
category and gives the opponent something concrete to attack early rather than late.
Both primary options attack graded requirements: trust propagation tests (d), the
colluding-flagger sweep tests (e). Writing "unfavourable results are to be reported as
such" costs nothing now and reads well in a posudek. An earlier draft claimed
"preliminary measurements exist and are to be extended" — they do not (zero benchmark
functions in the backend); the harnesses exist, the measurements do not.

Item (h) names the three weaknesses an informed opponent will find anyway — friend-scoped
rather than cryptographic privacy, no sybil defence, no large-scale operation. Stating them
in the assignment converts them from "the thesis hides its limits" into "the thesis
delivered what it scoped".

### Deadlines (autumn 2026, indicative — confirm against the current harmonogram)

| step | approx. |
|---|---|
| official assignment confirmed in IS (student + advisor + guarantor) | by 12 October 2026 |
| subject SDIPR registered with full 20 credits; SOBHA registered | with enrolment |
| thesis + appendices submitted to Archiv IS MU | mid-December 2026 |
| defence (30 min, 15 min presentation) | early February 2027 |

Nothing else is required by the FI rules text: no interim milestone (mezikrok) is
mandated, and the scope is 30–70 normostrany with 50 recommended, appendices excluded --
outside that range the grade is *neprospěl* regardless of quality.

### Before submitting to the advisor

1. Confirm the title is acceptable to doc. Hladká -- she enters it, and it must match IS verbatim.
2. Check requirement (g)'s two chosen evaluations are the two you actually intend to run.
3. Delete from the requirement list anything you would be uncomfortable being asked about
   by name at the defence; the committee reads the assignment before you do.

---

## 4. Consequences for the existing draft (measured, not estimated)

`Fithesis4-diplomka` is dated, as established (last commit there: 2026-01-25). Three of
its problems are not editorial and directly constrain what the assignment can safely ask
for.

### The draft is already over the maximum, before the missing chapter

Measured from `fi-pdflatex.tex`, LaTeX markup and comments stripped, whitespace collapsed
(approximate, and it *excludes* figures, which FI counts toward the extent):

| chapter | nn |
|---|---|
| Introduction | 0.7 |
| Motivation and State of the Art | 13.3 |
| Solution Design and Architecture | 13.5 |
| Implementation Details and Technology Choices | 6.7 |
| **Evaluation and Results** | **0.0 — empty, comments only** (`fi-pdflatex.tex:1189`) |
| **Conclusion** | **0.0 — empty, comments only** (`fi-pdflatex.tex:1228`) |
| System Visualizations | 0.9 |
| Historical Overview of P2P Architecture | 1.6 |
| Survey of P2P Systems | 6.4 |
| Overlay Network Comparison | 5.6 |
| Detailed Analysis of Federated and Decentralized Technologies | 13.9 |
| Theoretical Foundations of Decentralized Trust Systems | 5.4 |
| Technical Background | 6.6 |
| **total** | **≈74.5 nn, figures not counted** |

FI: DP range is 30–70 normostrany, recommended 50, and **outside the range the grade is
*neprospěl*** regardless of quality -- this is a hard gate, not a style preference. So
the draft is roughly 5 nn over the maximum with the two chapters that carry requirement
(g) and the conclusion still unwritten, and figures will push it further.

Consequence: writing the evaluation is a **substitution, not an addition**. Expect to cut
about 15–20 nn to make room for a real Evaluation chapter (~8–10 nn) plus Conclusion. The
obvious donors are the four survey chapters (1.6 + 6.4 + 5.6 + 13.9 ≈ 27.5 nn describing
systems the thesis contrasts against, where requirement (a) needs one coherent survey
chapter of ~10 nn), and `Historical Overview of P2P Architecture`, which is history for
its own sake.

Do not let this drive the *assignment* smaller. The fix is to merge survey chapters, not to
promise less. Note also that requirement (a) is one survey chapter while the draft has four
chapters of survey -- consolidation is expected, not a retreat.

### The design chapters describe a system that has since changed

The old tex's architecture chapters promise **a CRDT-based collaborative wiki,
"Yjs/Automerge compatible", as the design** (`fi-pdflatex.tex:668,1070,1085`). v2 does the
opposite and for a reason: immutable non-replaceable event revisions carried as kind:8818,
with the merge question answered by a client read policy (ADR 0016, ADR 0026) — because
deployed relays were observed deleting prior revisions of a replaceable kind. This is the
single largest divergence between the old text and the implementation, and it is a *better*
story than the original: the event history *is* the audit trail the thesis needs, which a
merged CRDT document would have destroyed. The wiki is no longer individually graded
(the context paragraph), but the departure from CRDT merging is still the right thing to
explain if a reader of the old material asks — see the CRDT entry note in `literature.md`.

Two further divergences, verified by grep in the files named:

- **Automatic trust-domain discovery is not implemented.** The old text says domains are
  discovered automatically "through semantic embeddings (sentence-BERT) and clustering
  (HDBSCAN)" with "semantic hashes of cluster centers" for cross-client compatibility
  (`fi-pdflatex.tex:679,683,1024`). v2 has nothing like it: tags are flat and user-supplied,
  with explicit alias declarations and disputes (ADR 0010; the `topic` module,
  `rating/aliases.go`, the `tag_aliases` and `tag_disputes` tables). This is a *replacement*,
  not an omission, and it is defensible — explicit aliases are auditable and debuggable where
  a clustering threshold is neither. Say so plainly if a reader of the old material asks.
- **The verification event kinds changed — twice over.** The old material references
  kind 30001–30003 (`Fithesis4-diplomka/TECHNICAL_OVERVIEW.md`) and kind 30100–30107 (the
  tex draft's own verification-event design); v2 uses the 88xx registry of ADR 0023. Do not
  carry either old number range forward. (The `30002` that *is* live is topic→relay
  signalling, unrelated to wiki articles — easy to confuse.)

Treat the old tex as prose, argument and structure to mine — its survey material is
substantial and mostly still true — but re-derive every design claim from v2 code.
`evidence.md` in this directory is the map for that.

### The bibliography has one real strength and several real weaknesses

Measured by script (details and per-item list in `literature.md`, §"Bibliography state"):
**no dangling citations** — all 100 cited keys resolve, so that failure class is absent.
Against that: 113 of 213 entries are never cited; 61 entries have no venue field; three
contain literal `TBD`/`placeholder` text; 18 keys are duplicated (some with differing author
lists); and `CITATIONS_SUMMARY.md`, despite titling itself "and Verification", asserts DOIs
for exactly one entry — it is a relevance summary and must not be cited as a verification
record.

What actually has to be acquired for the graded core (requirements (d) and (e)): **EigenTrust**
(Kamvar et al.), **Richardson–Kumar–Srinivasan** (bounded-depth propagation background), and
**a real Community Notes evaluation** (`OUPCommunityNotes` has the publisher as author and no
venue). The Bitswap and libp2p-paper acquisitions the earlier draft flagged were tied to the
delivery requirement, which is now demoted — pursue them only if the delivery chapter is
written up in detail. Plan acquisitions for November — December is for the evaluation of
requirement (g), which is currently 0.0 normostran of a document already at ~74.5 of a
70-normostrana ceiling.
