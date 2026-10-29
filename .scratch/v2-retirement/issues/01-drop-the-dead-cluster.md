# 01: Drop the cluster only cmd/httpapi reached

Status: resolved
Blocked by: —

## Question

Nine packages sit outside `pkg/v3` and are imported by nothing except each
other. Is anything real lost by deleting them with their HTTP frontend?

## Answer

No. Deleted on 2026-10-29:

    cmd/httpapi  pkg/engine  pkg/bazaar  pkg/contact  pkg/core
    pkg/market   pkg/media   pkg/reddit  pkg/stories

16 Go files, 1,504 lines.

Evidence, all re-run rather than remembered:

- `go list -f '{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}}
  {{join .XTestImports " "}}' ./...` filtered for those import paths printed
  **only members of the set itself** — a closed set, so nothing outside it links
  them. The Flutter app goes through `cmd/hyfae_ffi`, which never did.
- `grep -rIn httpapi` over the whole repo: no build script, Makefile target, CI
  config (there is no `.github/workflows`) or frontend file names it.
- `go build ./...`, `go vet ./...` and `go test ./...` all clean afterwards
  (`go test ./...` exit 0, no FAIL lines).

Two comments asserted the old world as present tense and were corrected in the
same change:

- `pkg/v3/modules/bazaar/bazaar.go` said the pre-v3 `pkg/bazaar` "still exists
  and is still live, reachable via cmd/httpapi -> pkg/engine", and warned
  against deleting it early. That warning was right until the cutover and is
  now obsolete; the paragraph says what was deleted instead of forbidding it.
- `cmd/hyfae_ffi/engine.go` pointed a reader at `pkg/engine` as if openable.
  Reworded to "the old engine", with a note that the package is gone.

Deliberately **not** touched: `docs/adr/0020-frontend-contract.md` and the
`.scratch/common-vision` / `.scratch/lvp-implementation` notes that call
`cmd/httpapi` "genuinely useful for dev/testing". Those are records of decisions
taken when it existed; `docs/adr/0040` (ticket 05) is where the change gets
recorded, rather than editing accepted ADRs after the fact.
