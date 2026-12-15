# Historical diagram sources

These Draw.io, Excalidraw, and Mermaid files are preserved only as design
history. They are not maintained, generated, or certified against the current
implementation. In particular, `p2p-routing-protocol.mmd` and
`route-discovery.mmd` describe the retired native Yggdrasil/libp2p swarm as
“live today”; that statement is false under ADR 0051.

Use these current artifacts instead:

- [../architecture overview](../../architecture.md) — manually maintained
  system Mermaid.
- [../../../backend/docs/v3-class-diagrams.md](../../../backend/docs/v3-class-diagrams.md)
  — current class diagrams with source anchors and a standard-module census.
- [../../../backend/docs/ERD.mmd](../../../backend/docs/ERD.mmd) and its SVG
  rendering, generated when Mermaid CLI is available — generated
  schema diagram, with semantics in
  [../../../backend/docs/ERD-notes.md](../../../backend/docs/ERD-notes.md).
- [../../diagrams.md](../../diagrams.md) — diagram index and verification
  levels.

The older `class_diag.drawio` references in `../design_notes.md` are historical
pointers to `class_diag.drawio` in this directory.
