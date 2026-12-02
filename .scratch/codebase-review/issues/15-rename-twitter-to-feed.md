# 15 — rename modules/twitter → modules/feed, purge Twitter* identifiers

Type: task
Status: done
Priority: P2
Source: review P2 #3

Pre-v3 remnant, not an intentional name: backend already cut the vocabulary (`twitter.*` → `post.*`), ADR-0045 retired the owning tree, zero user-facing "Twitter" copy, `docs/ui-ux-principles.md:6-8` calls the naming pre-vision. Mechanical rename: 38 lib files + 11 test files; wire untouched. Keep `*_none` seams and mock engine intact.

Acceptance: grep finds no `twitter`/`Twitter` identifiers in lib/ or test/; app + tests green.

## Comments

### 2026-12-02 — closed
modules/twitter -> modules/feed, 11 lib + 11 test files renamed, 16
Twitter* classes -> Feed*, 79 files' imports fixed. Zero remnants
(grep-verified).
