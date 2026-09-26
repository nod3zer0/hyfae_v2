# Recommended literature — for the "Doporučená literatura" field of the assignment

The IS field is orientation for the student, not the thesis bibliography (that is ~90–220
entries and is judged separately). 8–14 entries is normal; primary sources first; including
the specifications the system is built on shows the guarantor the topic is grounded.

Every entry below was **verified in this session** against
`Fithesis4-diplomka/example.bib` and tagged `[bib:key]` with its actual key. Twelve of the
thirteen exist there; only Richardson–Kumar (item 9, the paper MoleTrust is conventionally
introduced against) is absent and would need adding. Spot-check against the primary source
before pasting anyway — the IS field cannot be edited after confirmation, and this session
found real errors in the corpus's own verification notes (see Warnings below).

## Protocol, decentralised social networks

1. **Nostr — Notes and Other Stuff Transmitted by Relays**, protocol specification and NIPs
   repository. https://github.com/nostr-protocol/nips — in particular NIP-01, 02, 22, 32,
   44, 59, 65, 92, all reused directly by the implementation. `[bib:NostrNIPs, bib:NostrProtocol]`
2. **W3C. ActivityPub.** W3C Recommendation, 2018. https://www.w3.org/TR/activitypub/ — the
   federated baseline the thesis contrasts against. `[bib:W3CActivityPub2018]`
3. **Secure Scuttlebutt** protocol documentation; and Tarr / scuttlebutt docs — the closest
   existing friend-to-friend social protocol. `[bib:ScuttlebotDocs, bib:WikiScuttlebutt]`
   (⚠ prefer the primary spec URL over the wiki entry when citing in the thesis text.)
4. **Benet, J.** *IPFS — Content Addressed, Versioned, P2P File System.* arXiv:1407.3561, 2014.
   `[bib:Benet2014IPFS]`
5. **Maymounkov, P., Mazières, D.** *Kademlia: A Peer-to-Peer Information System Based on
   the XOR Metric.* IPTPS 2002. `[bib:Maymounkov2002Kademlia]` — cited as the **rejected**
   alternative: the design deliberately uses no DHT, which makes this a real commitment
   rather than an omission.
6. **libp2p** project documentation. https://libp2p.io/ `[bib:libp2p]` — note this entry is a
   bare `@online`; the thesis text should cite the protocol's own docs, not a marketing page.
7. **Yggdrasil Network** documentation. https://yggdrasil-network.github.io/
   `[bib:YggdrasilNetwork]` — the encrypted-IPv6 overlay used as the P2P transport. A bare
   `@online`; fine for the assignment field, thin for the thesis bibliography.

## Trust and reputation

8. **Golbeck, J.** *Computing and Applying Trust in Web-Based Social Networks.* PhD thesis,
   University of Maryland, 2005. `[bib:Golbeck2006ComputingTrust, bib:Golbeck2006TidalTrust]`
   — TidalTrust, continuous propagation with distance-based confidence.
9. **Massa, P., Avesani, P.** *Trust-aware Recommender Systems.* RecSys 2007, 17–24,
   doi:10.1145/1297231.1297235. `[bib:Massa2007MoleTrust]` — MoleTrust, the bounded-depth
   propagation the two-hop rule is nearest kin to. The key is *named* `Massa2007MoleTrust`
   and the entry's fields are correct; only the key's name hides the real authors.
   **Richardson–Kumar–Srinivasan (SDM 2003, "Predicting Probability of Trustworthiness in
   Online Social Networks") is absent from `example.bib`** — zero occurrences of "Richardson"
   anywhere in the bib or the three literature notes. MoleTrust is usually introduced
   against it, so if requirement (d)'s formal treatment discusses bounded-depth propagation
   properly, add it.
10. **Douceur, C.** *The Sybil Attack.* IPTPS 2002. `[bib:Douceur2002SybilAttack]`, plus
    `[bib:Yu2006SybilGuardDefending, bib:Yu2008SybilLimit, bib:Cao2012SybilDefender]` —
    together these support the assignment's honest claim that no sybil defence is claimed:
    the published defences need graphs far larger than this system's.

## Verification and moderation

11. **Hormozdiari, F., Chen, W.-M., Cho, Y.** *Crowdsourced Fact-Checking through Community
    Notes.* arXiv, 2023. `[bib:arXivCommunityNotes]` — X's Community Notes, the centralised
    counterpart; also the closest available methodology template for requirement (j).
    ⚠ `OUPCommunityNotes` in the bib is a placeholder (publisher as author, no title detail,
    no venue) — do not cite it in the thesis text.
12. **Shapiro, M., Preguiça, N., Baquero, C., Zawirski, M.** *Conflict-Free Replicated Data
    Types.* SSS 2011, Springer, 386–400, doi:10.1007/978-3-642-24550-3_29.
    `[bib:Shapiro2011CRDT]` — cite when justifying the wiki's choice of immutable
    event-carried revisions **over** a mergeable document type. This matters more than it
    looks: the old draft repeatedly promises a "CRDT-based collaborative wiki
    (Yjs/Automerge compatible)" (`fi-pdflatex.tex:668,1070,1085`) and v2 does not do that.
    Either the new text explains the departure from CRDT merging — which is a genuinely
    interesting design story, since immutable event history *is* the audit trail the thesis
    needs — or a reader who has read the old chapters will call it a broken promise.
    Related, in the bib: `Kleppmann2017CRDTSurvey` and `Kleppmann2017Automerge`. ⚠ Both are
    the *same paper* (Conflict-Free Replicated JSON Datatype, TPDS 28(10)) under two keys —
    and `Kleppmann2017Automerge` types it `@inproceedings` with a journal in `booktitle`.
    Merge into one entry.
13. **Vosoughi, S., Roy, D., Aral, S.** *The Spread of True and False News Online.* Science
    359(6380), 2018. `[bib:MITMisinformationSpeed]` — the motivation chapter's empirical anchor.

---

## Bibliography state: verified findings (2026-09-26)

Checked by script against `fi-pdflatex.tex` and `example.bib` in this session — counts are
measurements, not impressions. Two claims I made earlier in this file's drafting were wrong
and are corrected below; both came from case-sensitive greps, so re-run any check of this
kind with `grep -i`.

**Good news first: there are no dangling citations.** 100 keys cited, all 100 resolve in
`example.bib`. That is one whole class of compile/accuracy failure that does not exist.

1. **113 of 213 bib entries are never cited.** Half the file is dead weight; it inflates any
   "how many sources do I have" estimate. Trimmable.
2. **61 entries of type `misc`/`online`/`@article` have no venue field at all.** Several of
   those are typed `@article` and so will render as journal articles with no journal —
   worse than an honest `@misc`. Three entries contain literal `TBD`/`placeholder` text in
   the bib itself: `Shaw2020Mastodon`, `WikiMastodon`, `BlueskyCommunities`. The file's own
   `CITATIONS_SUMMARY.md` line 529 already flags "placeholder citations in bib should be
   verified" — that line is the accurate one, and it is the reason not to trust the file's
   "Verification" title.
3. **`CITATIONS_SUMMARY.md` is a relevance summary, not a verification record** — despite its
   title and its "verification status" line. Verified: it asserts DOIs for only **1** of its
   ~100 entries (the Vosoughi one, and that DOI *is* correct in the bib), so it provides no
   DOI checking at all, and `CITATIONS_SUMMARY.md:532` asserting the citation base is
   "strong and appropriate" is an opinion carrying unearned authority. Use it to find things
   to read, never as evidence a citation is correct.
4. **Duplicate keys.** 18 keys are defined twice, some with different author lists under the
   same key (two `MITMisinformationSpeed` records). BibTeX silently keeps one.
5. **The systems literature is thinner than it looks, but the trust literature is fine.**
   Present and usable: Yggdrasil, Yjs, Automerge, Shapiro CRDT, Kleppmann ×2, Kademlia,
   IPFS, SybilGuard/SybilLimit/SybilDefender/Douceur, Golbeck, Massa–Avesani.
   Genuinely absent (case-insensitively confirmed): **EigenTrust (Kamvar)**,
   **Richardson–Kumar**, **any Bitswap citation**, **a libp2p paper** (the bib has only the
   `libp2p.io` `@online`), and **any real Community Notes evaluation** — `OUPCommunityNotes`
   has the publisher as author and no venue, which is a placeholder. The absence matters
   because those four are the baseline literature for requirements (c), (d) and (g); item (a)
   is where they get acquired.
6. **MoleTrust is fine; only its key is cryptic.** `Massa2007MoleTrust` correctly attributes
   "Trust-aware Recommender Systems" to Massa & Avesani, RecSys 2007, with the right DOI.
   Nothing is misattributed. Richardson–Kumar–Srinivasan (SDM 2003), the paper MoleTrust is
   conventionally introduced against, is simply **absent** — zero occurrences of "Richardson"
   in the bib. Add it if requirement (d)'s formal treatment discusses bounded-depth
   propagation properly. (Recorded because an earlier draft of this file claimed a
   misattribution here; that claim was wrong and is retracted — see the note on
   case-sensitivity above, which caught two more of the same kind.)
7. **`example.bib` contains `Nostrmo` → `github.com/haorendashu/nostrmo`** — a third-party
   Flutter Nostr client, cited under a name this project also uses. Confirm it reads as
   prior art and never as self-citation.
8. **Wikipedia/news share.** A large fraction of the 213 entries are Wikipedia, news and
   vendor pages, many with a URL in the `author` field. They underwrite the old draft's
   motivation chapter, so they cannot simply be deleted — but a submitted bibliography that
   is visibly one-third `author = {Wikipedia}` invites criticism on its own terms.
   Consolidating the four survey chapters into one (see `spec.md` §4) also shrinks the set
   that needs to be cited.

## Before pasting into IS

- [ ] cut to ≤12 entries (drop 3 and 6 if space is tight; never drop 1, 5, 8, 10)
- [ ] if Richardson–Kumar is used in the thesis text, add the real SDM 2003 record to
      `example.bib` — it is genuinely absent, not just uncited
- [ ] have the advisor confirm the list — it is their document and they sign it
