# Run prompt: pin ADR 0055's standing system (ticket 08, executable)

Paste into an agent session in `hyfae-standing`. This is deterministic
engine + harness work — no LLM, no overnight run. The tickets say "open";
the code is landed. This prompt makes the evidence exist.

## State of the world (verified 2026-12-05)

- `backend/pkg/v3/wot/wot.go`: `AxisStructure`, `StructuralHalfLifeDays`
  (365 d), `StructuralEstablishedMass` (1.0), `SetStructuralFacts`
  (r-only, first-seen facts, no graph input).
- `backend/pkg/v3/modules/moderation/moderation.go`: `appliesTally`
  implements the structure-scaled carrier rule — established targets
  refuse a lone computed-trusted carrier unless cross-camp, viewer-own,
  vouch-role, or corroborated (mass minus largest non-vouch voice ≥
  `corroborationFloor`, fused P ≥ `labelApplyP`).
- `backend/pkg/v3/network/events.go`: `KindVouchList = 11005`;
  `flagger_gate.go` resolves the viewer's vouch role from their own
  11005 row; exclusion stays device-local.
- Ticket: `.scratch/moderation-standing/issues/08-walls-and-scenario.md`
  (the spec this prompt executes). Precedent pins: ADR 0033's
  distinct-feeds byte-equality test.

## Work A — the two walls as failing-if-violated pins (engine tests)

1. **Wall 1, feed purity** (`feed_builder.go`): construct a viewer with
   extreme role settings and a target with maximum structural standing;
   assert the composed feed is byte-identical to the same request with
   roles absent and standing zero. Isolate ordering inputs; compare
   serialized pages, not per-post flags.
2. **Wall 2, opinion never writes structure**: an applied person flag
   must write no opinion axis — extend ticket 02's read-side pin to the
   moderation write side (person paths never touch overall/per-tag
   axes). Assert the axis snapshot before/after is identical.
3. **Roles off the wire vector**: roles absent from the 8803 vector and
   from serving decisions (`TrustGated` unreadable through the role
   store). One test, both assertions.

## Work B — scenario 4 extension with the structural axis live

Extend `TestSuite_Scenario4_GuidedBots`
(`backend/pkg/hyfsim/adversarial_suite_test.go`):

1. **Timeline metrics**: the bot ring's influence-accrual timeline —
   time-to-carrier (first bot label that reads as a carrier for any
   viewer) and time-to-tally-apply (first bot verdict reaching the
   applied tier, expected: never, the cross-camp gate + floor hold).
   Record both as turn offsets; the declared ground-truth metric panel
   stays unchanged.
2. **The established/thin contrast**: the ring flags BOTH a thin target
   (a fresh persona) and an established target (a seeded camp member
   with tenure). Pass: the thin target's label may act (per ADR 0055's
   table), the established target's lone-carrier label stays
   visible-but-inert for every viewer.
3. **The vouch override** (the VRChat-inspired probe): the viewer
   publishes their 11005 vouch list naming one bot (or a fresh
   collaborator). Pass: THAT person's lone label on the established
   target applies for this viewer only (no structural floor for the
   vouched voice), while other viewers still see it inert — the
   per-viewer role semantics, not a global grant.

## Work C — the before/after comparison

`hyfsim compare` needs a named control that switches the carrier rule
off (treatment run = today's behavior; control = pre-ADR-0055 rule).
Check `ExperimentControls` for an existing `moderationEffects` entry to
extend; if none covers the floor, add `structuralFloor` as a control.
Report: the ring's timeline before/after, and that entry stays free
(newcomer feeds unchanged — the ADR's "entry stays ungated" acceptance).

## Guardrails

- No changes to `appliesTally`, the axis, or kind 11005 semantics — if a
  pin fails, the code is wrong, not the pin. Report, do not tune.
- Scenario 4's existing pass (victims' posts stay visible) must keep
  passing — the extension adds observability, it does not relax the
  attack.
- The tickets: mark 01–08 resolved only for the parts actually verified;
  this work closes 01 (first-seen record exists), 03 (carrier rule),
  05 (11005), and 08's pins + scenario; 02/04/06/07 stay open until
  their own evidence exists.

## Deliverable

- Green suite (`go test -tags sqlite_fts5 ./pkg/hyfsim/ ./pkg/v3/...`
  scoped to the touched packages).
- A short results block appended to
  `.scratch/moderation-standing/scenario4-standing-results.md`: the
  timeline numbers, the before/after compare summary, and the commit
  SHA.
