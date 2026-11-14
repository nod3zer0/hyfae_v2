# Privacy groups over follows (parked — do not build before the thesis deadline)

Owner note, 2026-11-14, recorded from a live session so it survives:

> For the future privacy update. We should keep the follows but add the
> ability to create groups (close friends, work friends, etc.) and let
> users add modifiers to these (share only to this group, apply only
> for those, etc.).

## Reading this against what exists

- **Follows stay the base graph** — every trust, feed, and
  convergence mechanism keys on them; groups are a layer over, never a
  replacement (this is also why the parked want-broadcast privacy work
  in ADR 0048 waited for circles rather than changing the follow set).
- The domain language already reserves names for this: **SharedCircle**
  (mutual-consent, shared-key private group) and **CircleConfig /
  CirclePolicy** in CONTEXT.md; the network-resilience deferred section
  names "a parked, RetroShare-style circles scoping mechanism."
- The modifier semantics the owner names map to two different planes:
  - **Audience modifiers** ("share only to this group") = the SharedCircle
    publish path (NIP-59 gift-wrap to members, kind 10002-style relay
    scoping) — the privacy boundary.
  - **Filtering modifiers** ("apply only for those") = PersonalLens-style
    view scoping — a group used as a WoT-derived filter set, a
    guardrail not a privacy boundary.

## Do not do yet

Filed as parked scope. Any wire-format decisions (group kind number,
membership event shape, modifier grammar) belong to a future grilling
session when circles are picked up deliberately — nothing here should
leak speculative fields into current events.
