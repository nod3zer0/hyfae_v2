# Protocol hardening: leftover findings from the 2026-11-04/05 reviews

## Problem

The protocol-design review and the two resilience grilling sessions
(2026-11-04/05) surfaced several findings that were either fixed immediately
or deliberately deferred with a reason. Two concrete, never-ticketed items
survived every pass and are worth filing properly rather than staying as
conversation history: an unbounded-query DoS vector in wiki, and a
namespace-collision/pollution risk in moderation's reused NIP-32 kind.

## Decision

File both as individually scoped tickets (`issues/01`, `issues/02`). Neither
needs a design session — both are bounded, mechanical fixes with an already-
clear shape.
