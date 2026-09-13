# 05: Friendship-scoped storage

**What to build:** The storage needed for the friendship slice specifically — persisting friend-request and relationship state (pending, accepted, rejected), and whatever minimal trust-sharing data friendship sends to a friend. This is a narrow, purpose-built addition to the new storage layer, not an adoption of the old codebase's full schema and not a generic "edge between any two things" table — just what friendship needs to function.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] A friend request's state (pending/accepted/rejected) can be persisted and queried.
- [ ] The storage shape is specific to friendship's needs, not a copy of the old codebase's full relationship schema.
- [ ] No generic cross-entity edge table is introduced as part of this ticket — that remains explicitly out of scope.
