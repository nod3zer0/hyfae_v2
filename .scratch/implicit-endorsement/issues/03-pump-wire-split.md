# 03 - Pump wire split for endorsement kinds

Status: resolved

Blocked by: (none)

## Problem

Spec Q10: the follow-scoped authors sub must carry kinds [1, 6, 7] so we
derive from followed users' endorsement signals; the global other-kinds
sub must drop kind:6 (stranger reposts are noise we do not derive from);
kind:7 never rides the global sub. Net pump must shrink despite adding
kind:7.

## Work

- `startEventPump` in backend/cmd/hyfae_ffi/engine.go: posts sub kinds
  [1] -> [1, 6, 7] (still Authors = self + follows, still replanned on
  OnFollowsChanged).
- Global other-kinds sub: remove KindRepost (6) from its kind list.
- Verify kind:6/7 events arriving on the follow-scoped sub flow into the
  post module's existing dispatch (kind:6 already ingests; kind:7 lands
  via ticket 02's parser).
- Update ADR 0024 (push delivery) inbound paragraph to the new split.
- Update push_test.go's TestStartEventPump_FollowScopesPostKinds to
  assert the new kind lists on both subs.

## Acceptance

- push_test assertions updated and green.
- live_e2e_test green.
- ADR 0024 reflects: follow sub [1,6,7] by author, global sub without 6/7.
