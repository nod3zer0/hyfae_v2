# Circles: SharedCircle vs PersonalLens as distinct security models

A Circle is typed as one of two non-interchangeable models — `SharedCircle` (mutual-consent membership, shared key/MLS, gift-wrap + circle-private relay, protects against outsiders and relays) or `PersonalLens` (unilateral, WoT-derived view/targeting list, a guardrail not a boundary). The type/enforcement field must flow through routing, sharing policy, and UI so the weak model can never borrow the strong one's confidence — the two provide fundamentally different guarantees, and conflating them would let a future feature imply a privacy guarantee PersonalLens can't make.

**Considered options**: NIP-29 relay-based groups for private circles — rejected, the relay sees everything, wrong tool for metadata privacy.
