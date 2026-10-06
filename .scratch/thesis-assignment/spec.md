# Official thesis assignment (zadání) — draft for IS MU

**Purpose.** Text to be entered by the advisor into IS MU (Rozpis témat → zadání) for the
autumn-2026 DP. Once confirmed by student + advisor + programme guarantor it cannot be changed
(FI rules §1.1.4), and the committee grades primarily against it (§2.1).

**This is the simplified revision** (this session):

1. **One paste-in form only** — the long form is deleted; a typical IS assignment is a few
   paragraphs, not a graded contract.
2. **The aim is restated as the collaborative moderation system over distributed storage**,
   which is what the work is for. The network is the substrate the aim names, not the aim.
3. **The architecture wording** is a **combination of peer-to-peer and federated
   (relay-based) communication**, which is what the system actually is — and distributed
   storage is its own graded item now, since it is half the stated aim.
4. **The list is seven one-breath items** naming goals, not mechanisms. The detail earlier
   drafts carried (two-hop damping, tally tiers, the never-propagate rule, kill-switch,
   backend↔frontend contract) lives in the thesis text and in `evidence.md`. In particular
   the trust model's *rules* are deliberately not in the assignment — see §3 for why that
   matters while the design is still open to revision.

**Register: the paste-in text is written prospectively.** The zadání reads as a commission
issued before the work, so §1 contains no reference to prior work and every requirement is
phrased as an obligation on the thesis. Everything that records the true state of the work
lives in §3 and in `evidence.md`, which the advisor reads and IS does not.

**Metadata as declared in the thesis source** (`Fithesis4-diplomka/fi-pdflatex.tex:47-62`):

| field | value |
|---|---|
| type | `mgr` → diplomová práce (DP, master's) |
| university / faculty | Masarykova univerzita / Fakulta informatiky |
| department | Department of Computer Systems and Communications — advisor's to set, confirm once |
| author | Bc. René Češka |
| advisor | doc. RNDr. Eva Hladká, Ph.D. |
| language | English |
| licence | GNU AGPL v3.0 (see "Licence" below) |

### Licence: AGPL v3 — what "submit under it" actually requires

The closing sentence of §1 names the GNU Affero General Public License v3.0. Verified state
of the repo: **no `LICENSE` or `COPYING` file at the root, and no `license` field in
`backend/go.mod`.** So the licence is currently a statement of intent, not a fact about the
tree, and three things have to happen before submission:

1. **Add the licence file** to the repository root (the repo is what gets archived with the
   thesis), and set `license = "AGPL-3.0-only"` in `backend/go.mod` so the choice is machine
   -visible as well as written down.
2. **Check third-party compatibility.** AGPL is copyleft, so anything linked in must permit
   distribution under it. Go dependencies and Flutter packages almost universally do
   (MIT/BSD/Apache/GPL are all fine); the thing to actually look at is vendored or copied
   code, and any build-time dependency that gets compiled in rather than merely invoked.
   This is an afternoon, not a research project, but it should be an afternoon the student
   chooses rather than one an opponent forces.
3. **Name it in the thesis text and in IS.** `fithesis4.cls` defines no licence metadata key
   (grepped every `\define@key{thesis}{...}` in the class: 36 keys, none licence-related), so
   the licence cannot be declared in `\thesissetup`; it goes in the body text (customarily
   with the appendix/annotation) and in the IS submission form where the archive licence is
   chosen.

Two things worth knowing about the choice itself. FI's student guidance recommends BSD or
Apache, so AGPL is a deliberate departure — legitimate and arguably the better fit for a
system whose whole thesis is that users should share resources, but worth one sentence to
doc. Hladká so it reads as a decision rather than an oversight. And AGPL's network clause is
about offering source to users of a *modified network service* — which a per-user client
talks to relays over mostly does not trigger, so in practice AGPL here behaves like GPL plus
a statement of intent.

Useful discovery while checking the class file: `fithesis4.cls` **does** have an `assignment`
key, so the confirmed zadání text can be typeset inside the thesis itself. Worth using — it
puts the grading criteria in the submitted document, in front of the reader, rather than
only in IS.

**Title** (must be byte-identical in IS and on the title page, FI rules §1.1.5) —
**recommended, pending the advisor's acceptance** (see "Before submitting"):

> A decentralised social network with multi-layer content verification

Dropping "peer-to-peer" from the title follows the hybrid architecture: the system combines
Nostr relays (server infrastructure, federation-style) with direct peer-to-peer exchange,
so a P2P-only title overclaims. The body text names the combination explicitly. If a Czech
title is needed: *Descentralizovaná sociální síť s víceúrovňovým ověřováním obsahu*.

---

## 1. Assignment text — paste into IS MU

Text zadání / Assignment (English, since the thesis is in English, per FI §1.1.5):

```text
Online social networks concentrate two powers in one operator: the power to connect
people, and the power to decide what counts as true. Decentralised alternatives remove
the first by design and, with it, also the fact-checkers, moderators and edit histories
a central operator supplies. A social network with no operator therefore has no place
to put verification: a reader can neither ask who vouched for a claim nor see how a
judgement about it was reached.

The aim of the thesis is to design, implement and evaluate a collaborative content
moderation system for a decentralised social network -- a network that combines
peer-to-peer and federated (relay-based) communication and stores its content
distributedly, with no operator to moderate. In such a network, moderation cannot be
delegated to a central authority; it has to be performed by the readers themselves,
weighted by how much they trust each other.

The thesis will include:

a) A survey of decentralised social networks, systems of reputational trust, and community-driven fact-checking.

b) The design and implementation of a modular client over a Nostr-compatible wire protocol, with a cross-platform user interface.

c) Distributed storage and delivery of content over the combination of relays and
   direct peer-to-peer exchange.

d) A trust model between users, on which moderation decisions are weighted.

e) Collaborative trust-weighted moderation: users flag, vote on and react to content,
   with effects applied only for the user who opts into them and no mechanism for
   network-wide content removal.

f) A working, tested and documented implementation.

g) An evaluation of the moderation and trust mechanisms.

Beyond the graded scope, the system may comprise further components -- a distributed
collaborative wiki, encrypted private coordination, search -- and exploratory
extensions as the work develops.

The implementation is to be submitted as an appendix under the GNU Affero General Public
License v3.0 together with material that lets a reader run and test it.
```

---

## 2. Recommended literature — paste into IS MU

See `literature.md` in this directory, re-centred on the graded core: trust and
reputation, community moderation, distributed storage and delivery, and the Nostr substrate.
Thirteen entries across the graded items — the delivery set (IPFS, Kademlia, Yggdrasil,
libp2p, Bitswap) is in scope again now that storage is graded item (c); the IS field can
still paste items 1–11 only and stay inside the 8–14 norm. Five acquisitions flagged
(Richardson–Kumar, EigenTrust, a real Community Notes evaluation, and real Bitswap and
libp2p records — the bib has only the `libp2p.io` website). Never drop the Nostr NIPs,
Golbeck, Jøsang, Douceur or the Community Notes entry.

The survey item is deliberately one line in the paste-in text, but it is not a formality:
the existing bibliography is strong on misinformation-spread and weak on exactly the
systems and trust literature the implementation rests on, so the acquisitions in
`literature.md` are real work — see §4.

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
- **The project's strongest SE material is thesis material, not assignment material.** The
  simplified assignment names none of it, deliberately: a module contract derived from
  *measured* duplication (ADR 0002 records 43% of four modules' executable code -- 1,497 of
  3,454 lines -- as substrate plumbing); a bottom-up migration from a broken v1 substrate to
  v3 with the old tree kept as reference and one named cutover point (ADR 0001); twenty-six
  ADRs, two of which carry dated amendments that rescind part of themselves (ADR 0003 and
  ADR 0022, both amended 2026-09-19); and an automatically enforced backend↔frontend contract
  that fails a test when the two drift (`pkg/v3/apidoc_freshness_test.go` +
  `frontend/test/backend_contract_conformance_test.dart`).

The ADR-amendment story and the enforced-contract story are the two to put on slides at the
defence. They are what separate this from the common "it works, here are screenshots"
implementation DP — and none of them needs to be promised in the assignment to be claimed in
the thesis. Requirement (b) is one line about a modular client, and that is enough: the
assignment scopes *what is built*, the thesis argues *why it was built that way*. A grader
who wants the module-contract evidence will find it in the design chapter, which is where it
belongs; a student who has to defend a 43% duplication measurement against a frozen zadání
that never asked for one has taken on an obligation for nothing.

Who signs it is worth knowing, and worth checking once. FI's English guidance says the
official assignment is "approved by the guarantors of the fields of study" (*garant oboru*),
and `nmgr_swing` is a **specialisation block** within the Informatics master's programme
rather than a standalone programme — doc. Ošlejšek is the block's guarantor. So whether his
signature or the programme guarantor's lands on your zadání is a detail of the current
organisation, not something this file can assert; IS will show you the right person.

### One metadata field to confirm with the advisor

`department = Department of Computer Systems and Communications` is what the thesis source
declares today (`fi-pdflatex.tex:52`). In fithesis this field names the department where the
work was created, i.e. normally the advisor's own, and it is the advisor's to set. It is not
derived from the programme, and the assignment's title is what must match IS verbatim -- the
department is not checked against the programme. So: leave it to doc. Hladká, but verify the
string once, because a wrong department on the title page looks like carelessness in a
document the committee reads first.

### Why the simplified shape — and the honest version of "already built"

FI §2.1: an ambitious assignment tolerates small deviations; minimalist fulfilment of an
easy one "téměř určitě povede k zamítnutí". The shape rests on three properties:

1. **Every lettered requirement (b)–(f) is satisfied by code in the repository today** (see
   `evidence.md`). The two remaining items — (a) the survey and (g) the evaluation — are
   work inherent to any thesis, not system scope. That is the internal reading of this
   draft; none of it is stated in the assignment text itself.
2. **The requirements name goals, not mechanisms.** Earlier drafts spelled out the tally
   weights, the effect tiers, the two-hop damping and the never-propagate rule — naming
   mechanisms freezes design decisions into a document that cannot be edited (FI §1.1.4),
   and a typical IS assignment is a few paragraphs. The thesis presents the mechanisms with
   their evidence, which is where that material reads as rigour anyway.
3. **The "beyond the graded scope" sentence does the safety work.** The wiki, private
   coordination, search and any later extension are named as components the system *may*
   comprise — visible as real work, never readable as unmet numbered requirements, and
   anything finished after confirmation accrues credit under the same sentence. (Distributed
   storage and delivery do *not* live here — the stated aim makes them a graded item, c).)

### Register: the paste-in text is written prospectively

A zadání is read by the committee as issued *before* the work: the advisor sets goals and
the student delivers. So §1 contains no reference to prior work — no "the core already
exists", no "measurements are to be extended" — and every requirement is phrased as an
obligation on the thesis.

This matters beyond politeness. An assignment that says "the core exists" invites the
guarantor to ask why a topic is being registered for work already finished, and it converts
the implementation from the thesis's *contribution* into its *premise* — which is exactly
the reading that makes an implementation DP look like documentation of a hobby project.
Reading prospectively, the same requirements are a design brief a committee can grade; read
as a status report, they are a receipt.

One consequence for the thesis text: because the assignment names no prior work, the
thesis's own introduction must supply that history itself — the v1-to-v3 migration and the
measured duplication behind the module contract (ADR 0002) are told as the design's
*development*, which they are, and which the assignment's prospective framing does not
contradict.

### Why the trust item names the model and not its rules

Requirement (d) says only "a trust model between users, on which moderation decisions are
weighted". Two earlier drafts were more specific, and both overreached in opposite
directions: one asked for the agreement/quality invariant to be "stated formally" (no formal
statement exists anywhere — grep for invariant/lemma/theorem/proof across the backend and
all 26 ADRs returns prose only), and the simplified revision proposed naming the rule itself
("agreement is never derived or attributed to the reader"). That wording is dropped on
purpose.

The rule is good engineering — the reasoning in ADR 0008/0009 (chaining signed opinions
across hops flips signs and manufactures a consensus nobody stated) and the tests that pin
it (`TestRating_PropagatedTrustReflectsOnlyQualityNeverAgreement` and siblings, ~40
supporting WoT tests) are all real and stay in `evidence.md`. But the zadání cannot be
edited after confirmation (FI §1.1.4), and naming a design rule in it converts a decision
the thesis should be free to revise into a promise the committee grades. The main aim here
is the collaborative moderation system over distributed storage; the trust model is its
supporting mechanism, and the assignment scopes the mechanism's role, not its design.

This also buys genuine latitude: if the compass turns out to need changing during the
writing semester, the thesis changes it and argues the change — which is better
software-engineering material than keeping a rule because the assignment named it. What
must survive either way is that moderation decisions are weighted by trust (d) and that
effects stay per-user with no network-wide removal (e) — those two are the claims the
moderation system is built on, and they are what the assignment states.

### The hybrid architecture — say it the same way everywhere

The system is not pure peer-to-peer: content distribution rides Nostr relays (server
infrastructure, chosen per user) while exchange between peers (media, content recovery,
direct fetch) rides a peer-to-peer overlay. The assignment says "combines peer-to-peer and
federated (relay-based) communication" — use the same phrasing in the thesis text and at
the defence, and be ready for the question it invites: "why not one or the other?" The
answer is in the design (relays for reach and persistence without operating a server
oneself; P2P for content the relays will not hold, and for recovery), and ADR 0012 and
`evidence.md`'s delivery section carry it. Do not let any text drift into "serverless" —
relays are servers.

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

1. Confirm the title change ("peer-to-peer" dropped) is acceptable to doc. Hladká -- she
   enters it, and it must match IS verbatim.
2. The evaluation item (g) currently names neither a method nor a subject beyond "the
   moderation and trust mechanisms". The evaluations actually planned are recorded in
   `evidence.md` (trust propagation on adversarial graphs; how many colluding low-trust
   flaggers the tally needs per tier). Keeping (g) this short is the safest option for the
   student and the weakest-looking on the page; if the guarantor reads the assignment as
   light, "with a stated methodology" is the first four words to add back.
3. If the licence sentence stays in the paste-in text (it names AGPL v3.0), make the repo
   true to it first — the `LICENSE` file and `backend/go.mod`'s `license` field are both
   missing today, so the confirmed zadání would assert something the archive contradicts.
   Details in "Licence: AGPL v3" above.
4. Delete from the requirement list anything you would be uncomfortable being asked about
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
merged CRDT document would have destroyed. The wiki is beyond the graded scope, but the
departure from CRDT merging is still the right thing to explain if a reader of the old
material asks — see the CRDT entry note in `literature.md`.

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
venue). A **Bitswap citation and a libp2p paper** (the bib has only the `libp2p.io`
`@online`) are back in scope: distributed storage and delivery is a graded item now (c), and
those two are its baseline literature. Plan acquisitions for November — December is for
the evaluation of requirement (g), which is currently 0.0 normostran of a document already
at ~74.5 of a 70-normostrana ceiling.
