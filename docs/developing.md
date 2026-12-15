# Developing Hyfae

Architecture: [architecture.md](architecture.md). Builds:
[building.md](building.md). Test layers: [testing.md](testing.md). Reviewers
should start with [reviewer-guide.md](reviewer-guide.md) instead of this
maintenance guide.

## Everyday loop

```sh
make -C backend all                 # native engine used by app and FFI tests
cd frontend && flutter pub get && cd ..
make ci                            # defined full local gate

# Run one tier after its engine is built:
cd frontend && flutter run -d linux
# Or, after make -C backend wasm:
cd frontend && flutter run -d chrome
```

Use the toolchain versions in [building.md](building.md#prerequisites).
Store-touching Go tests need `-tags sqlite_fts5`; SQLite package tests use
`-p 1`. After a backend change, rerun `make -C backend all` before trusting
Flutter FFI tests. Rebuild the WASM engine separately for browser runs.

Use **jj**, not git, for repository operations. Describe a completed discrete
unit with `jj describe -m "..."`, then `jj new`. Do not run whole-tree
`gofmt` or `dart format`; format only files actually edited.

## Backend: adding or changing a module

The contract is in `backend/pkg/v3/module/module.go` and ADR 0002/0003. A
module registers through `init()`, normally via a blank import in
`backend/pkg/v3/modules/standard/standard.go`. It may expose typed operations,
declare subscriptions, provision narrow host interfaces, run supervised
workers, validate configuration, and clean up resources.

1. Create `backend/pkg/v3/modules/<name>/` implementing the required contract
   and only the optional capabilities it needs.
2. Add the blank import to the standard manifest. Host-provided services use
   the `relayhost`/`suggesthost`/`net` pattern in
   `cmd/hyfae_ffi/engine.go`; an internal no-operation module can follow
   `noticeforward`.
3. Declare request/response structs for every operation. These types drive
   generated documentation and frontend conformance checks.
4. Regenerate both API outputs from `backend/`:

   ```sh
   go run ./cmd/apidocgen -out pkg/v3/API.md
   go run ./cmd/apidocgen \
     -out ../frontend/BACKEND_API.md \
     -ops-out ../frontend/BACKEND_API.json
   ```

   Running `go run ./cmd/apidocgen` with no flags prints Markdown to stdout;
   it does **not** update the committed files.
5. Run the freshness and conformance tests. Do not hand-edit generated API
   files or leave obsolete operations in place to preserve compatibility.
6. If a module is removed, delete its registration, source, frontend surfaces,
   operations, and obsolete contracts in the same change. `disabledModules`
   is a runtime focus-mode gate, not a place to park dead code.

Wire or storage format changes update every producer and consumer together.
The repository deliberately keeps no backward-compatibility shims.

## Store changes

Persistence lives in `backend/pkg/v3/repository/`. Schema is
`repository/sql/schema.sql`; sqlc output is under `repository/sql/db/`.
Update `backend/docs/ERD-notes.md` with schema semantics and regenerate the
ERD in the same change:

```sh
make -C backend erd
```

The ERD freshness test fails when the generated diagram is stale. Legacy
`p2p_*` names require particular care: local chunk records remain active,
but the native libp2p/Yggdrasil transport is retired.

## Frontend changes

1. Read `docs/agents/design-doctrine.md` before UI work. Theme tokens, raw-
   color rules, icon rules, and contrast are test-enforced.
2. Use `EngineHelper.sendQuery`/`sendCommand`; never call `engine.send`
   directly from providers. Follow
   `frontend/lib/shared/engine/README.md` and existing feed/thread providers.
3. Subscribe to engine events only in surfaces whose state they change;
  cancel in `ref.onDispose` and use `observeAppResume` where refresh-on-resume
   is required.
4. Use the existing hand-written Riverpod convention; do not introduce code
   generation or hardcoded demo providers.
5. Put every user-facing string through `lib/l10n/` and `l10n.yaml`.
6. Verify changed screens through the real renderer
   (`flutter test integration_test -d linux`) and review the resulting image.
   Provider tests alone are not visual verification.

## Conventions and documentation status

- **Current guides:** [docs/README.md](README.md) is the index.
- **Domain terms:** `CONTEXT.md` defines current vocabulary and separates
  retired/deferred terms.
- **ADRs:** [adr/README.md](adr/README.md) indexes all records. Add one for a
  hard-to-reverse or genuinely contested decision, with alternatives and
  later supersession notes.
- **Working tickets:** `.scratch/<feature-slug>/`; conventions are in
  `docs/agents/issue-tracker.md`. Tickets do not override current source or
  guides.
- **Historical studies:** `docs/archive/`; never use them as build or API
  instructions.
- **Tests pin behavior and contracts:** API/ERD freshness, frontend/backend
  conformance, source anchors, and design rules complement behavioral tests;
  they do not prove every prose statement.

## Extension seams

| Want to add | Current seam |
|---|---|
| An operation on existing data | Owning module + typed structs + regenerated API |
| A new content type | Module with its event kinds and subscription filters; see ADR 0023 |
| A media transport/source | `pkg/v3/modules/media` source chain and `pkg/rtc`; relays still do not carry blob bodies |
| A client surface | Frontend module using `EngineHelper`; registry introspection hides absent modules |
| A moderation signal | Existing label/vote/viewer-effect machinery and ADR 0030/0052/0055 |
| A social scenario | `backend/cmd/hyfsim/*.yaml` plus pre-registered metrics; see [hyfsim.md](hyfsim.md) |

Deliberate choices not to “fix” casually include traction resurfacing read
posts, Agreement remaining first-person, per-tag trust, carry-don't-transcode,
viewer-local moderation, and no payment/zap incentive layer.

## Simulation and long runs

`backend/pkg/hyfsim` drives scripted or LLM personas against real engine
instances. Changes to ingest, ranking, moderation, or notice delivery need
more than unit evidence: define the expected observation and, where relevant,
run an appropriate scenario without tuning criteria afterward. See
[hyfsim.md](hyfsim.md) and [evaluation.md](evaluation.md).
