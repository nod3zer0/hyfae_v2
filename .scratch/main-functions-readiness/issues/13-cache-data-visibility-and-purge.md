# 13: Cache visibility, storage budgets and purge controls

Type: grilling
Status: claimed
Blocked by: (none)

## Owner request (2026-11-08)

Add a page, or a small set of pages, that makes locally cached data visible and
manageable:

- On a person's Profile, show how much cached data this device holds for that
  person.
- Provide a global overview breaking local storage down by people, tags, and
  other meaningful content categories.
- Let the user set maximum data/storage limits.
- Provide purge controls at useful granularities.

## Required design care

The design must distinguish cache that can be fetched again from the user's
identity keys, drafts, and other device-owned information. A cache purge is
local-only: it must not delete published events from relays, impersonate a
moderation action, or silently remove the account itself.

The visible byte counts must have declared scope: content payloads, databases,
indexes, derived rows, and p2p/media chunks cannot be blended into an unexplained
number. Purge results and storage savings must be measured after the operation,
not promised as though a requested size were proof of deletion.

## Questions to grill

- Which content categories and storage artifacts belong in each profile and
  global bucket, and which local records are deliberately not user-purgeable
  cache?
- Are maximums global, per-person, per-tag, per-kind, or a small hierarchy? What
  automatic eviction happens at the cap, and what is protected?
- What are the exact purge granularities and confirmation flows? What happens to
  visible posts, attachments, aliases, ratings, and trust calculations afterward?
- When may purged data return through ordinary subscriptions or explicit pulls?
  How does the UI explain that without treating a purge as a network-wide block?
- Where do existing Cached Media, Node status, Settings, and Profile surfaces
  already provide capacity/use readouts or deletion actions that should be
  unified rather than duplicated?
- How do tag aliases affect per-tag accounting and purging once ticket 08 has
  settled their identity rules? Do not pre-decide that policy here.

## Deliverable

An owner-approved information architecture and retention/purge contract,
including honest byte accounting, protected records, cap/eviction behavior,
per-person and global controls, and effects on rediscovery. File implementation
work from those answers. No code belongs to this design ticket.
