# 12: Implement shared tag aliasing

Type: task
Status: open
Blocked by: 08

## Prerequisite

The complete owner-approved design is ticket 08. Its decisions about tag
identity, sharing, trust, conflicts, and the surfaces where aliases apply are
the contract. This ticket must not turn one possible mechanism into a design
decision before that interview is resolved.

## Why

The existing alias work only covers declarations made by the local identity.
`rating.declareAlias` publishes kind 8804, `rating.aliasesFor` lists locally
stored declarations with their declarers, and `TagAliasSheet` exposes that
surface. Shelf-mentions ticket 02 explicitly excluded ingestion of other
people's declarations. Consequently, the current app does not provide the
shared, cross-node tag vocabulary the owner requested.

## Deliverable

Implement ticket 08's approved tag-string aliasing behavior end to end:

- Ingest, authenticate, retain, retrieve, and share other identities' tag-alias
  declarations using the approved transport and trust rules. Preserve
  per-declarer provenance; do not introduce a global naming authority.
- Apply the approved alias groups consistently at the decided consumer seams,
  including tag feeds, search, related content, trust calculations, and
  moderation only where ticket 08 includes them. Make transitive merging,
  conflicts, withdrawal, and disagreement behave exactly as that design says.
- Extend the existing public operations and models compatibly where possible.
  Any new wire fields or operations must be manifest-backed and covered at the
  public backend boundary, not exposed only through internal repositories.
- Extend the existing `TagAliasSheet` and relevant readers' surfaces so shared
  aliases, their provenance, trust treatment, and conflicts are honest and
  understandable. Follow the design doctrine and localize all copy.
- Preserve existing local declaration behavior and unrelated identity, name,
  pubkey, and wiki-d-tag concerns; ticket 08 decides those separately.

## Verification

Use the public backend operations and Flutter engine/widget seams as the
implementation tests' boundaries. Cover multiple nodes and declarers, unknown
and untrusted declarers, conflicting declarations, transitive behavior, and
read-side application according to the approved design. Add a cross-node
integration measurement proving that a declaration created on one node affects
only the agreed surfaces on another node. Do not substitute local storage or
widget coverage for that sharing evidence.
