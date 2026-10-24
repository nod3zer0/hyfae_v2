# 10: The test-build checklist

Type: task
Status: open
Depends on: 01-09

Not a feature — the gate that decides whether a build may leave the house.
Recorded here so "ready for user testing" stops being a feeling.

- [ ] Engine init failure shows a screen, never a vanished app (01)
- [ ] Seeds include a relay we operate, and its NIP-11 answers (02)
- [ ] Reconnect after a drop delivers the missed events within the cap (03)
- [ ] A >256 KiB attachment resolves cross-node by the announced CID (04)
- [ ] Create / log in / log out round trip, key sealed, legacy file refused loudly (05)
- [ ] Onboarding runs once, is skippable, is replayable, is localized (06)
- [ ] Every error state has a visible state and a recorded entry (07)
- [ ] Diagnostics switch exists, is on, and demonstrably stops sending (08)
- [ ] All three tiers built from one tree, stamped, release-signed where it applies (09)
- [ ] `flutter analyze` clean, `go test ./...` green, `flutter test` green — on the tree the artifact came from, not the tree in the editor
- [ ] Render gates actually ran (they cannot run without a browser: `npm install && npx playwright install chrome`) — a skipped gate is not a pass
- [ ] Known-open defects listed for testers, so a reported `[[Target]]` renders as known-not-new

## Comments

- 2026-10-24: opened after the four readiness audits that produced this track.
  The audits' own claims were re-verified before use; two did not survive
  (`debugPrint` is not stripped in release — that is `assert`; and distribution
  is named in roughly eight existing tickets, the real gap being signing and
  app identity, which is ticket 09).
