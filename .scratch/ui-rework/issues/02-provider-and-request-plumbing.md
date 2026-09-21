# 02: Provider and request plumbing cleanup

Type: task

Foundation ticket two of two (see 01 for the other). The audit found two
coexisting request styles — `EngineHelper` and direct `engine.send` with
event-filtering inside the three feed controllers — and ~44 hand-written
Riverpod providers, `NotifierProvider.autoDispose[.family]` dominant, no
code generation. The sketched surfaces will each need providers; deciding
the pattern once, here, keeps ten surface tickets from each inventing
their own.

## Scope

- Pick the one request style for new code (`EngineHelper` vs direct
  `engine.send`) and record it; migrate opportunistically, not as a
  big-bang.
- Define the provider pattern for new surfaces: when autoDispose + family
  are appropriate, how the feed controllers' event-filtering style is
  replaced for new surfaces.
- Delete or quarantine the dead code the audit flagged: `feed_card.dart`,
  `module_composer.dart`, `feed_models.dart` (zero importers — the live
  card is `TwitterPostCard`), and `trust_evaluation_provider.dart` (three
  engine-free dummy providers with hardcoded state).
- Also delete the orphaned rating widgets if nothing imports them after
  the above: `wot_rating_hold_wrapper.dart`, `accuracy_slider.dart`.

## Done when

A surface ticket can copy one documented pattern for "call a backend op,
hold the result in a provider, react to engine events" without consulting
more than one example.
