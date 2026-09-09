# Friend-bridge notifications: in or out?

Type: grilling
Status: open
Blocked by: 06

## Question

Unresolved scope contradiction, recorded during charting.

Friend-bridge was ruled **out of scope** when confirming exclusions. But when listing what did not work in the live tree and what v3 exists to fix, "bridging notifications of new messages from common friends" was named explicitly. Those cannot both hold.

Decide which it is:

- **If in**: is it the full FriendBridge design (ADR 0012 — rebroadcast a friend's original signed event verbatim to a relay they can reach), or only the notification half: telling a friend that content exists without carrying the bytes?
- **If out**: confirm the missing-notification symptom is either addressed another way (relay convergence making it moot) or knowingly accepted for the least-viable product.

Outcome keeps, rewrites, or deletes ADR 0012.
