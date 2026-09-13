# Content and person trust: ratings, derivation, and override

Ratings attach to content, on two axes at once (agreement, quality — see ADR 0009 for how each propagates); per-tag person-trust is a derived aggregate over an author's rated content, with a direct manual override available for the cold-start case where a person has no rated content yet. A rating on a multi-tag post credits the author in every tag the post carries; correction is social (`tag-repair`, disputing an irrelevant tag costs the disputer trust in that tag if the dispute is wrong) rather than mechanical (dividing credit, or crediting only a rater-chosen tag).

Trust is strictly per-tag — there is no global reputation score. Trust does not scope to privacy groups (Circles): no use case for circle-scoped trust was identified, so a Circle restricts who sees content, never how trust is computed from it.
