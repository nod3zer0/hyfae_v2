# 07 — CI wiring: the e2e job runs on tags, after the web build

Status: resolved (resolved — wasm-pages.yml gained the e2e job (build artifact → relayhub → dart flows), deploy waits for it)
Blocked by: 01, 02, 03, 06 (the core flows; 04/05 may land later)

## The ticket

`wasm-pages.yml` gains an `e2e` job: needs the `web` build job (reuses
its artifact — no rebuild), checks out at the same ref, installs Dart
(the harness driver only needs the dart SDK, not Flutter), runs
`backend`'s `relayhub` binary (built in a `go build` step or shipped
from the web job), runs the flows, fails the release on red.

## Shape

```yaml
e2e:
  needs: web
  runs-on: ubuntu-latest
  steps:
    - checkout
    - download web artifact (the Pages bundle — serves as-is)
    - setup-dart
    - go build ./cmd/relayhub (setup-go first)
    - dart run tool/wasm_e2e.dart --serve-dir <artifact> --flows boot,unlock,compose,avatar
```

The Pages upload stays independent (the e2e failing must not block the
deploy? — decide: it SHOULD block: a tier that ships broken wastes the
human's evening. `deploy` gains `needs: [web, e2e]`).

## Acceptance

A tag push runs the job; a deliberately broken flow (flip one
assertion locally, push to a scratch tag) fails the release; the job
logs name the failing flow and the step, not just the exit code.

## Notes

- Runner budget: the whole e2e job must stay under ~10 minutes; the
  flows are short, the boot dominates (engine init in wasm ~10s per
  page; 3 pages' worth is fine).
- Chromium is preinstalled on ubuntu runners; `package:puppeteer`
  downloads its own build by default — pass the env var to reuse the
  system one, or let it download (caches).
- `--flows` selects; the tag job runs the core set, the full set stays
  manual until it is green three runs in a row.
