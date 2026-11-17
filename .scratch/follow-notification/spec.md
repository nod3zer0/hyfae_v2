# Follow notification — "we get no notification for being followed"

Type: task
Status: done (backend 2026-11-17; frontend rendering in the
moderation-ux 05-08 frontend pass).

## Problem

The notification center covers comment/reaction/mention/wiki surfaces,
but a new follower produced nothing: the follow module ingests every
kind-3 edition (the reverse index is a legitimate all-parties read)
and never emitted anything, and the old friend-request flow's
notification died with the friendship retirement.

## Fix

`follow.ingestEdition` emits one `follow.received` notification on the
**not-following → following edge**: the graph still holds the old set
at the decision point (the diff has not run yet), so re-delivered
editions of an existing follower, and a follower re-listing self
alongside others, never re-alert. The graph is seeded from the
persisted table at Provision, so a restart's first edition of an
old follower is already-known and stays quiet. The emit is
best-effort (`_ =`, every notifier call's rule); an emission failure
never fails the ingest.

Payload: `{pubkey, name?, avatarUrl?, avatarCid?, avatarSha256?}` —
the follower's stored profile metadata when the nodes repo has it
(the profile.updated precedent: the row renders the face, not a bare
npub), degrading to the bare pubkey. The frontend's author cache
fills the rest.

Self editions never notify (the ingest's own early return). The
write side is the host's persisting sink — one place, no per-module
wiring, the notification module stays read-only.

## Verification

`TestFollow_NewFollowerNotifies`: the first new follower alerts
exactly once (`follow.received`, `For` = the followed user); the same
follower's next edition (following someone else alongside) does not
re-alert.
