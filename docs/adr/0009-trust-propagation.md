# Trust propagation: quality damps through peer reports, agreement is never derived

**Implementation clarification (2026-12-15):** the current subjective-logic
engine uses one discounted peer-report hop, not an iterated two-hop walk.
`computeTag` reads only the sender's self vector and explicitly never iterates
a second hop; the older two-hop wording below is historical.

Quality (unsigned) propagates through discounted peer reports using subjective-logic fusion, computed locally from peers' own directly-broadcast opinions — no transitive re-sharing of fused reads, so nothing can loop. Trusting someone's judgment of quality is trusting a transferable skill, which is why propagation is safe and useful here.

Agreement (signed) is never derived or propagated for anyone, not even one hop. Mechanically, chaining signed values across hops can flip sign in incoherent ways (documented cases exist of naive signed propagation producing negative self-trust), but the deeper reason is conceptual: trusting someone's judgment does not mean sharing their opinion, and a synthetic "predicted agreement" would be nobody's real stated position — surfacing it as though it were risks manufacturing false consensus, which directly undermines the product's own debate-rot thesis. Only real, first-person agreement is ever shown; the UI may order friends' real stated agreement by trust, but never blend it into a score attributed to the viewer.

Own-opinion broadcast, now one public signed kind-8803 event per debounced update, remains the wire mechanism specifically because it is structurally loop-free — the alternative (exchanging computed aggregates) was found to be mathematically incompatible with anonymity at this scale regardless of loop-safety, since aggregates are invertible even at ten users. Earlier versions wrapped each copy for accepted friends or followers; ADR 0050 removes that audience computation and the friendship protocol. **Amended by ADR 0053 (2026-11-27):** the event is no longer a full-vector snapshot — it is a capped freshest slice (or a chunked complete refresh on a receiver's ask), cells carry the sender's stamps, and ingest is merge-only with retraction by GC on a verified-complete pass. The loop-freedom argument (own opinions only, never relayed) is unchanged and is the reason the slice design keeps one kind for both roles. Public visibility, not cryptographic anonymity or confidentiality, is the accepted posture.

No sybil defense is built at this stage — nothing in the relevant literature is non-vacuous below roughly 10⁴ nodes, so building one now would be pure cost against a threat that doesn't exist yet. Storage is one table pair (`wot_self`/`wot_peers`) with an axis discriminator, not duplicate schemas per axis. Trust-share broadcasts trigger on change, debounced/coalesced rather than fired per individual rating.

Amended by ADR 0033: agreement may now be derived viewer-locally as a private sort key for the viewer's own feed — computed from the viewer's own ratings, never rendered as an agreement value, never propagated, never blended into trust. "Never derived for anyone" narrows to "never derived for any shared or displayed surface"; the propagation prohibition is unchanged in full.

Superseded in its Sybil paragraph by ADR 0043: the posture is now a recorded membership decision — permissive walk membership bought for growth, containment as what ships, strict friendship-only membership as the named reversal path. The deferral of detection mechanisms stands unchanged.
