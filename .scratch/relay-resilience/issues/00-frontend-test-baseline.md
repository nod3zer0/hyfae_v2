# 00: Restore the Flutter test baseline

## Problem

`flutter test` currently has 24 failures on `main`. They must be fixed before
relay resilience work so new failures are not hidden by an already-red suite.

## Scope

- Run the full Flutter suite.
- Classify each failure: retired wiki/community UI, stale test fixture, real
  UI regression, or flaky test.
- Fix real regressions and stale expectations.
- Remove tests that pin deliberately retired wiki/community behavior only if
  the behavior is no longer part of the product.
- Do not weaken unrelated assertions to make tests pass.

## Acceptance

- `flutter analyze lib test integration_test --no-fatal-infos` passes.
- `flutter test` passes.
- No unrelated file is reformatted.
- `jj describe -m "Restore the Flutter test baseline"` names the change.
