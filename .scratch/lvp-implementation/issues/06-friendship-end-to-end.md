# 06: Add a friend end-to-end

**What to build:** The friendship slice — the first module running on the new substrate, and the smallest surface that exercises all of it (identity, network, storage, encrypted delivery, notification). One user can send a friend request to another; the recipient can accept or reject it; on acceptance, both sides persist the relationship and each is notified. This is verified through the HTTP or testbench frontend — the Flutter app is not switched over yet (that happens in the final cutover ticket).

**Blocked by:** 01, 02, 03, 04, 05

**Status:** ready-for-agent

- [ ] User A can send a friend request to User B, delivered as an encrypted message via the Sealer primitive.
- [ ] User B can see the incoming request and accept or reject it.
- [ ] On acceptance, both users' relationship state persists as "accepted" and is queryable.
- [ ] Both users receive a notification appropriate to the event (request received; request accepted).
- [ ] The whole flow is demonstrable end-to-end via the HTTP or testbench frontend without touching the Flutter app.
