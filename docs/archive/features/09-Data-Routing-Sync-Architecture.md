# Data Routing & Synchronization Architecture

Hybrid gossip and synchronization model: Negentropy + ephemeral wantlists + DAG chaining + altruistic routing.

## Status Summary

| Component | Status | Notes |
|-----------|--------|-------|
| Negentropy (NIP-77) | ❌ Missing | Tier 1: Client-to-relay set reconciliation |
| Ephemeral Wantlists | ❌ Missing | Tier 2: Peer-to-peer gap filling |
| DAG Chaining | 🚧 Partial | Thread `prev` tags (current parent-only in `post_reply`) |
| Altruistic Routing | 🚧 Partial | Algorithms validated in simulation; Go implementation pending |
| Content-Specific Routing | 📋 Planned | Tags (firehose) vs Stories (ephemeral gossip) |

---

## Overview

Hyfae utilizes a hybrid gossip and synchronization model over standard Nostr relays. Instead of forcing relays to act as heavy state managers, Hyfae treats them as dumb pub/sub rendezvous points. Advanced state reconciliation and altruistic data routing are handled entirely client-side.

### Design Philosophy

Perfect state replication is achieved by combining relay-level set reconciliation with peer-level "wantlist" broadcasts. This two-tier approach solves:

1. **O(N) bandwidth bloat** - Current approach requires comparing every event ID; Negentropy uses compressed hashes
2. **Missing historical data** - Relays may not have full history; peers fill gaps via ephemeral wantlists
3. **Connection overhead** - Users can't maintain websockets to every author's relay; altruistic routing reduces connections
4. **Timestamp unreliability** - Clocks drift; DAG with `prev` tags provides cryptographic causal ordering

---

## ❌ Tier 1: Negentropy (Client-to-Relay)

### Problem Statement

Current synchronization is O(N):
- Client must download all event IDs to find missing events
- Bandwidth grows linearly with event count
- Vector clocks require large arrays of pubkey timestamps
- No efficient "delta" calculation between client and relay state

**Current Implementation:** `backend/pkg/chat/sync.go`, `backend/pkg/twitter/sync.go`
- Historical backfill: fetches recent events (24h limit) via filters
- No state reconciliation protocol
- Relies on timestamp-based `since` parameter (unreliable)

### Proposed Design

**Mechanism:** NIP-77 Negentropy set reconciliation

Instead of exchanging full event lists, client and relay exchange compressed mathematical hashes representing their event sets. The protocol efficiently computes the symmetric difference.

**Benefits:**
- Bandwidth-efficient: logarithmic message complexity O(log N)
- Solves vector clock bloat by exchanging compact hash fingerprints
- Works over existing Nostr relay infrastructure (no relay modifications needed)

**Flow:**
```
Client → Relay: Negentropy query with compressed hash tree
Relay → Client: Minimal set of event IDs that client is missing
Client: Fetch only missing events via standard REQ
```

### API Example

```json
{
  "operation": "negentropy.sync",
  "payload": {
    "filters": {
      "kinds": [1],
      "authors": ["npub1..."]
    },
    "clientState": "<compressed_hash_tree>"
  },
  "response": {
    "missingEventIds": ["event1...", "event2..."],
    "extraEventIds": ["event3..."]
  }
}
```

### Database Impact

No schema changes required - Negentropy operates on existing event tables:
- `post` (event_id, created_at)
- `message` (event_id, created_at)
- `wiki_version` (event_id, created_at)

### Links
- [[Relay Pool]] - Connection management
- [[Sync Architecture]] - Current historical backfill approach
- [[Advanced Features]] - Sync optimization needs

---

## ❌ Tier 2: Ephemeral Wantlists (Client-to-Peer)

### Problem Statement

Relays are not archival systems:
- Relay may not have full event history
- Negentropy can identify missing events but relay cannot provide them
- Need peer-assisted retrieval without complex P2P overlay

**Gap:** Tier 1 tells us *what* is missing, but not *where* to get it.

### Proposed Design

**Mechanism:** Custom Ephemeral Event (Kind 21xxx) as public "corkboard" request

When a client discovers missing events (via Negentropy or DAG gap), it broadcasts an ephemeral wantlist request. Other clients listening see the request, check their local database, and publish the missing event to relays if they have it.

**Flow:**
```
1. Client A: Negentropy reveals missing event_id "abc123"
2. Client A → Relay: Ephemeral event ["missing", "abc123"]
3. Client B: Sees wantlist request, checks local DB
4. Client B → Relay: Publishes event "abc123" (if it has it)
5. Client A: Receives event "abc123" via normal subscription
```

**Spam Protection:**
- Fulfilling clients use randomized backoff (jitter) before uploading
- Passive listening: If Client B sees Client C fulfill first, Client B cancels upload
- LRU cache of recently fulfilled requests prevents duplicate uploads
- Request TTL: 5 minutes (ephemeral event auto-expires)

### Event Structure

```json
{
  "kind": 21000,
  "content": "",
  "tags": [
    ["missing", "<event_id>"],
    ["ttl", "300"]
  ],
  "created_at": 1719000000
}
```

Fulfillment is implicit: another client publishes the requested event_id to the relay.

### API Example

```json
{
  "operation": "wantlist.broadcast",
  "payload": {
    "missingEventIds": ["abc123", "def456"],
    "ttl": 300
  }
}

{
  "operation": "wantlist.fulfill",
  "payload": {
    "requestId": "wantlist_xyz",
    "eventId": "abc123"
  },
  "response": {
    "fulfilled": true,
    "skipReason": "already_fulfilled_by_other_peer"
  }
}
```

### Database Schema

No new tables required. Ephemeral wantlist events are not stored locally:
- Kind 21000 events are transient (no persistence)
- Fulfilled events go into existing content tables (`post`, `message`, etc.)

Track recent fulfillments to prevent duplicate uploads:

```sql
CREATE TABLE wantlist_cache (
    event_id TEXT PRIMARY KEY,
    fulfilled_at INTEGER NOT NULL,
    fulfilled_by TEXT  -- local pubkey that fulfilled it
);

-- Auto-prune entries older than 1 hour
DELETE FROM wantlist_cache WHERE fulfilled_at < unixepoch() - 3600;
```

### Links
- [[Content Request System]] - Similar peer-assisted retrieval design
- [[DM System]] - Peer communication patterns
- [[Caching Strategy]] - LRU cache implementation

---

## 🚧 Cryptographic DAG Chaining

### Problem Statement

Timestamps are unreliable for precise state tracking:
- Clocks drift between devices
- No guarantee of causal ordering
- Cannot detect gaps in event sequences
- Concurrent updates create ambiguity

**Current State:** `backend/pkg/store/sql/schema.sql` lines 71-78

```sql
CREATE TABLE post_reply (
    id              TEXT PRIMARY KEY,
    reply_event_id  TEXT NOT NULL UNIQUE REFERENCES post(event_id),
    parent_event_id TEXT NOT NULL,  -- Single parent only
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);
```

This provides **parent-child relationships** (thread structure) but not **causal ordering** or **gap detection**.

### Proposed Enhancement

**Mechanism:** Every new event includes a `["prev", "<event_id>"]` tag pointing to its immediate predecessor.

This creates a Directed Acyclic Graph (DAG) where:
- Each event knows its causal history
- Missing `prev` references trigger gap detection
- Concurrent edits create explicit forks
- Merge commits have multiple `prev` tags

**Structure:**
```
Event A (prev: null) ← Event B (prev: A) ← Event C (prev: B)
                                            ↖ Event D (prev: B)

Event E (prev: [C, D]) -- Merge commit
```

**Gap Detection:**
```
Client receives Event E with prev: [event_c, event_d]
  → Checks local DB for event_c and event_d
  → If missing, triggers Tier 2 wantlist broadcast
  → Ensures causal history is complete before displaying Event E
```

### Event Tag Structure

```json
{
  "kind": 1,
  "content": "Reply to thread",
  "tags": [
    ["e", "<parent_event_id>", "", "root"],   // NIP-10: Thread root
    ["e", "<reply_to_event_id>", "", "reply"], // NIP-10: Immediate parent
    ["prev", "<predecessor_event_id>"]         // NEW: Causal ordering
  ]
}
```

**Concurrent Forks (Multi-Parent):**
```json
{
  "tags": [
    ["prev", "<event_c>"],
    ["prev", "<event_d>"]
  ]
}
```

### Database Migration

Add `prev_event_id` to all content tables:

```sql
-- Add column to post table
ALTER TABLE post ADD COLUMN prev_event_id TEXT;

-- Add column to message table
ALTER TABLE message ADD COLUMN prev_event_id TEXT;

-- Add column to wiki_version table
ALTER TABLE wiki_version ADD COLUMN prev_event_id TEXT;

-- Optional: Create index for DAG traversal
CREATE INDEX idx_post_prev ON post(prev_event_id);
```

For concurrent forks, add junction table:

```sql
CREATE TABLE event_prev (
    event_id TEXT NOT NULL,
    prev_event_id TEXT NOT NULL,
    PRIMARY KEY (event_id, prev_event_id)
);
```

### State Representation

Current sync state: Track only the "head" (latest event ID per author).

No need for complex vector clocks:
```go
type SyncState struct {
    AuthorPubkey string
    HeadEventID  string
    UpdatedAt    int64
}
```

### API Example

```json
{
  "operation": "dag.verify_chain",
  "payload": {
    "eventId": "event_e",
    "verifyDepth": 10
  },
  "response": {
    "isComplete": true,
    "missingPrevIds": [],
    "chainLength": 5
  }
}
```

### Links
- [[Post Model]] - Event data structure
- [[Twitter Module]] - Thread reply implementation
- [[NIP-10]] - Reply tagging specification

---

## ❌ Altruistic Rendezvous Gossiping

### Problem Statement

Users cannot maintain websocket connections to every author's relay:
- Nostr allows authors to choose their own relays (NIP-65 relay hints)
- Following 1000 users could require 1000 websocket connections
- Bandwidth and connection overhead becomes prohibitive
- Centralized "super relays" defeat decentralization goal

### Proposed Design

**Mechanism:** NIP-65 Inbox/Outbox Relays + WoT-based forwarding

Clients act as lightweight, altruistic routers for their mutual connections.

**Flow:**
```
1. Alice pulls new post from Charlie (via Charlie's outbox relay)
2. Alice checks Web of Trust: Does Bob also follow Charlie?
3. If yes: Alice silently forwards Charlie's post to Bob's inbox relay
4. Bob receives Charlie's post without direct connection to Charlie's outbox relay
```

**Benefits:**
- Bob sees content from broader network without opening N connections
- Relay load is distributed (not all clients hit Charlie's relay)
- Gossip follows trust graph (spam-resistant)

**Loop Prevention:**
- Maintain local LRU cache of recently forwarded event IDs
- Before forwarding: Check if event_id is in cache
- If in cache: Drop (already forwarded by this client)
- Cache size: 10,000 events (FIFO eviction)

### NIP-65 Prerequisite

This requires **NIP-65 relay metadata** to be implemented first.

**Relay List Event (Kind 10002):**
```json
{
  "kind": 10002,
  "tags": [
    ["r", "wss://inbox.example.com", "inbox"],
    ["r", "wss://outbox.example.com", "outbox"],
    ["r", "wss://general.example.com"]
  ]
}
```

- **Inbox relay:** Where this user receives forwarded content
- **Outbox relay:** Where this user publishes their own content
- **General relay:** Both inbox and outbox

### Database Schema

Extend `relay` table to support inbox/outbox classification:

```sql
-- Current schema (backend/pkg/store/sql/schema.sql line 28-31)
CREATE TABLE relay (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    url        TEXT UNIQUE NOT NULL,
    is_custom  BOOLEAN DEFAULT TRUE
);

-- Proposed enhancement
ALTER TABLE relay ADD COLUMN relay_type TEXT DEFAULT 'general'; 
  -- Values: 'inbox', 'outbox', 'general'

CREATE INDEX idx_relay_type ON relay(relay_type);
```

Add forwarding cache:

```sql
CREATE TABLE gossip_forward_cache (
    event_id TEXT PRIMARY KEY,
    forwarded_at INTEGER NOT NULL,
    recipient_pubkey TEXT NOT NULL
);

-- Auto-prune entries older than 1 hour
DELETE FROM gossip_forward_cache WHERE forwarded_at < unixepoch() - 3600;
```

### API Example

```json
{
  "operation": "gossip.forward",
  "payload": {
    "eventId": "charlie_post_123",
    "authorPubkey": "npub_charlie",
    "recipientPubkeys": ["npub_bob", "npub_dave"]
  },
  "response": {
    "forwarded": ["npub_bob"],
    "skipped": [
      {
        "pubkey": "npub_dave",
        "reason": "already_in_cache"
      }
    ]
  }
}
```

### WoT Integration

Forwarding logic checks Web of Trust:

```go
func shouldForwardToRecipient(authorPub, recipientPub string) bool {
    // Check if recipient follows author
    if !isFollowing(recipientPub, authorPub) {
        return false
    }

    // Check if this client trusts recipient (prevent spam amplification)
    wotScore := getWoTScore(recipientPub, "general")
    if wotScore < 0.3 {
        return false  // Don't forward to low-trust users
    }

    return true
}
```

See **Simulation-Validated Algorithms** below for the specific relay selection and bridging algorithms validated through agent-based simulation.

### Links
- [[Rendezvous System]] - Relay discovery and selection
- [[WoT Filtering]] - Trust score calculation
- [[Core Nostr Infrastructure]] - NIP-65 implementation needed
- [[Network Graph]] - Friend relationship tracking

---

## 📋 Content-Specific Routing

Different types of content require different routing strategies.

### Global Tags (e.g., #architecture)

**Strategy:** Firehose + Local WoT Filtering

```
Client subscribes to broad relay with filter: {"tags": ["#architecture"]}
  → Relay streams all matching events (potentially from strangers)
  → Client filters locally using Web of Trust:
     - Distance 1 (friends): Show immediately
     - Distance 2 (friends-of-friends): Show with lower priority
     - Unknown authors: Hide or flag as "unverified"
```

**No gap detection required:**
- Continuous stream (not archival)
- Missing events are acceptable (like Twitter timeline)
- Client does not need perfect replication

**Database Query:**
```sql
SELECT p.*, u.wot_score
FROM post p
JOIN user u ON p.author_pub = u.pubkey
WHERE p.content LIKE '%#architecture%'
  AND u.wot_score > 0.3  -- WoT threshold
ORDER BY p.created_at DESC
LIMIT 50;
```

### Stories / Ephemeral Content

**Strategy:** Transient Gossip + NIP-40 Expiration

```
Story event includes NIP-40 expiration tag: ["expiration", "<timestamp>"]
  → Routed via Altruistic Rendezvous (see above)
  → Relay auto-prunes after expiration timestamp
  → Offline users miss content (no backfill requests)
  → No Tier 2 wantlist for expired events
```

**Event Structure:**
```json
{
  "kind": 1,
  "content": "My 24-hour story",
  "tags": [
    ["expiration", "1719086400"]  // Unix timestamp
  ],
  "created_at": 1719000000
}
```

**Client Behavior:**
- Subscribe to stories from WoT Distance 1 only (friends)
- Do NOT trigger wantlist for missing expired events
- Display stories in chronological order (no gap filling)

**Database Schema:**
```sql
-- Add expiration to post table
ALTER TABLE post ADD COLUMN expires_at INTEGER;

-- Auto-prune expired stories
DELETE FROM post WHERE expires_at IS NOT NULL AND expires_at < unixepoch();
```

### Wiki Articles (Archival)

**Strategy:** Tier 1 + Tier 2 Full Synchronization

```
Wiki articles require perfect replication:
  → Use Negentropy for efficient delta sync
  → Use wantlist for missing historical versions
  → Never prune wiki events (archival content)
  → Display "incomplete history" warning if DAG has gaps
```

**Content Type Summary:**

| Content Type | Routing | Gap Detection | Expiration | WoT Filter |
|--------------|---------|---------------|------------|------------|
| Global Tags  | Firehose | No | No | Distance 1-2 |
| Stories      | Gossip | No | Yes (24h) | Distance 1 |
| DMs          | Direct | Yes | No | N/A |
| Wiki         | Full Sync | Yes | No | Distance 1-2 |
| Posts        | Gossip | Yes | No | Distance 1-2 |

### Links
- [[Stories Module]] - Ephemeral content implementation
- [[WoT Filtering]] - Trust-based feed filtering
- [[Twitter Module]] - Post routing and display
- [[Wiki Module]] - Archival content requirements

---

## ✅ Simulation-Validated Algorithms

The following algorithms were validated through agent-based simulation (`models/simulation.py`) and should guide the Go implementation. The simulation models agents with limited relay connection budgets, NIP-65 inbox/outbox relays, and community-driven content bridging.

### Relay Selection: Greedy Set Cover

**Problem:** Each client has a limited connection budget (e.g., 4 relays). Two slots are fixed (inbox + outbox). The remaining topic slots must maximize follow coverage — the fraction of followed authors whose content is reachable.

**Algorithm:**
1. **Discover candidates** via relay profile notes (for topic interest) and follows' outbox relays (for follow coverage) — see Relay Profile Notes section
2. Pre-cover: compute follows reachable via inbox/outbox relays (outbox direct match OR fresh bridged content)
3. For each candidate relay, compute coverage set: which follows have their outbox there, or have freshly bridged content there
4. Greedy selection: pick the relay covering the most uncovered follows, break ties by candidate score (topic match + follow coverage + bridge availability)
5. Repeat until topic slots are filled

**Incremental variant** (prevents thrashing):
- Before greedy fill, evaluate current topic relays
- Sort by marginal coverage (descending)
- Keep relays that cover ≥1 unique follow not covered by home relays + other kept relays
- Only disconnect and re-pick dead-weight slots (0 marginal coverage)
- Run every 3 ticks (cheap with incremental — usually 0-1 swaps)

**Key insight:** Full teardown every N ticks destroys bridge freshness. Incremental reconnect preserves good relay choices and the bridging state built on top of them.

**Go implementation notes:**
- The "tick" maps to a periodic relay evaluation timer (e.g., every 30-60 seconds)
- Coverage check = query relay for NIP-65 relay lists of followed authors, or check if relay has recent events by them
- Topic-match tiebreaker = relay event history overlap with user's interest tags

### Announcement-Based Follow Bridging

**Problem:** With limited connections, most clients can't directly reach all their follows' outbox relays. Implicit bridging (where any client copies content it finds) leads to redundant work and doesn't reflect realistic protocol coordination.

**Design:** Clients use **replaceable Nostr notes with expiration** (NIP-40) to coordinate who bridges what. Each announcement says "I am bridging author X's content from their outbox relay to this relay."

**Algorithm — Announcement Phase:**
1. Each client checks their own follow list (NIP-02, `agent.friends`)
2. For each relay they're connected to, check each follow: is the follow's outbox a *different* relay they're also connected to?
3. If yes → they CAN bridge this author here from the outbox
4. Check existing announcements on the relay: count active (non-expired) announcements for this author. If ≥3 bridgers already, skip (avoid redundancy).
5. Publish/renew a replaceable announcement note with TTL expiration (e.g., 5 evaluation cycles)

**Algorithm — Bridging Phase:**
1. For each relay, collect active (non-expired) bridge announcements
2. Group announcements by bridger
3. Each bridger fulfills their announcements: copy events from the author's **outbox relay only** (single-hop, no multi-hop) to the target relay
4. Respect per-relay bandwidth limits and per-agent replication budget
5. Update bridge freshness timestamp as heartbeat (even when no new events to copy)

**Key constraints:**
- **Single-hop only:** Content is sourced exclusively from the author's outbox relay, not from intermediate relays
- **Max 3 bridgers per author per relay:** Prevents redundant bandwidth usage
- **Only bridge own follows:** Each client only bridges authors they personally follow (not all users on the relay)
- **Expiring announcements:** Announcements must be renewed periodically (TTL = 5 cycles). If a bridger disconnects or stops renewing, the slot opens for another client.

**Go implementation notes:**
- Announcements are replaceable Nostr events (NIP-16, kind 3xxxx) with NIP-40 expiration tags
- Clients scan `bridge_announcements` on connected relays before publishing their own
- NIP-02 contact lists determine what each client can bridge
- Budget: each client limits bridging to N events per cycle to prevent bandwidth abuse
- The 3-bridger cap is a soft coordination signal, not enforced by relays

### Relay Profile Notes (Gossip-Based Discovery)

**Problem:** Greedy set cover requires evaluating candidate relays, but clients can't realistically know about all relays. Global knowledge is unrealistic. Clients need a decentralized way to discover which relays carry content relevant to their interests.

**Design:** Each client publishes **replaceable notes** on their connected relays describing what topics are available on their OTHER connected relays. Format: "relay X has N posts about topic Y." This creates a decentralized map of relay content, spread through gossip — each relay accumulates profile notes from its connected users, building up a picture of the broader relay network.

**Algorithm — Publishing:**
1. For each relay a client is connected to (the "hosting relay"):
2. For each OTHER relay the client is connected to (the "described relay"):
3. Collect topic→event_count data from the described relay
4. Publish a replaceable note on the hosting relay: `(reporter_id, described_relay_id) → {topic: count, ...}`

**Algorithm — Discovery (used by relay selection):**
1. Collect relay profile notes from all connected relays → set of candidate relay IDs (for topics)
2. Collect outbox relays of all follows via NIP-02/NIP-65 → set of candidate relay IDs (for follow coverage)
3. Union = candidate set for greedy set cover evaluation

**Scoring candidates:**
- **Topic interest match:** For each topic in the profile note, multiply the agent's interest in that topic by the (capped) post count. Sum across topics.
- **Follow coverage:** Count how many follows have their outbox on this candidate relay.
- **Bridge availability:** Count active bridge announcements for the agent's follows on this candidate.
- Combined score used as tiebreaker when marginal follow coverage is equal.

**Key properties:**
- Profile notes are for **topics only** — follow coverage comes from NIP-02/NIP-65 (public follow lists with outbox relay hints)
- Information spreads organically: a well-connected user who visits relay A and relay B becomes a bridge of knowledge between them
- Notes are replaceable (one per reporter per described relay), keeping storage bounded
- Cold start: early in the simulation (or for new users), few profile notes exist → small candidate set → coverage builds gradually as the gossip map fills in

**Go implementation notes:**
- Profile notes are replaceable events (NIP-16) — one per described relay, tagged with relay URL and topic counts
- Clients read profile notes from connected relays using subscription filters
- Stale notes from disconnected users naturally get overwritten when they reconnect elsewhere
- Topic counts are approximate — exact counts aren't needed for relay selection heuristics

### Freshness-Based Coverage Metrics

**Problem:** Counting any historical event as "coverage" makes coverage look artificially high. Real coverage requires ongoing content delivery.

**Metrics validated in simulation:**
- **Topic coverage:** For each recent post (within freshness window), what fraction of interested users have it on a connected relay? User-centric — measures actual content reach per post.
- **Follow coverage:** For each (user, follow) pair, is the follow freshly reachable? Either: outbox relay directly connected, OR content by that author bridged on a connected relay within the freshness window, OR an active bridge announcement exists for that author on a connected relay.
- **Demand fulfillment:** For each (user, topic) pair, did at least one recent post reach them?

**Freshness window:** 5 evaluation cycles balances sensitivity vs stability. Too short = coverage jitters as posts arrive unevenly. Too long = stale content counts as "reachable."

### Scale-Free Follow Graph

The simulation uses preferential attachment to produce realistic hub-and-spoke topology, matching observed Nostr network structure:
- Follow weight = (follower_count + 1) × (topic_similarity + 0.1) × hub_attractiveness
- Hub attractiveness = 4× for hub accounts, 1× for normal
- Hubs follow 2-5 others; normal users follow 5 to N/5
- ~10% of accounts are hubs: fewer topics (1-2), higher post rate (80%), higher follow attractiveness

### Simulation Parameters and Observed Behavior

| Parameter | Default | Effect |
|-----------|---------|--------|
| max_connections | 4 | 2 topic slots; coverage reaches ~0.7-0.9 with bridging |
| max_connections | 6+ | Coverage reaches ~1.0 quickly (enough direct outbox coverage) |
| max_connections | 3 | Coverage improves slowly; bridging is critical |
| reconnect_interval | 3 cycles | Fast enough to adapt; cheap with incremental reconnect |
| freshness_window | 5 cycles | Balances sensitivity vs stability |
| hub_fraction | 10% | Matches real social network power-law distribution |

### Simulation Source

Full simulation code: `models/simulation.py` (marimo notebook). Run with `marimo edit models/simulation.py` to explore parameter sensitivity interactively.

---

## Implementation Roadmap

### Phase 1: Foundation (NIP-65 Implementation)
- Add `relay_type` column to `relay` table
- Implement relay list event publishing (Kind 10002)
- Add inbox/outbox relay selection logic
- Update relay pool to distinguish relay types

**Estimated Effort:** 20 hours

### Phase 2: Tier 1 Sync (Negentropy)
- Integrate Negentropy library (Go implementation)
- Add `negentropy.sync` API operation
- Update sync daemons to use Negentropy instead of historical backfill
- Test with large event sets (10k+ events)

**Estimated Effort:** 32 hours

### Phase 3: Tier 2 Sync (Wantlists)
- Define Kind 21000 ephemeral event schema
- Implement wantlist broadcast and fulfillment logic
- Add `wantlist_cache` table and LRU pruning
- Test spam protection (jitter + passive listening)

**Estimated Effort:** 24 hours

### Phase 4: DAG Enhancement
- Add `prev_event_id` column to content tables
- Update event publishing to include `["prev", ...]` tags
- Implement DAG gap detection
- Add multi-parent support for concurrent forks
- Update UI to show "incomplete chain" warnings

**Estimated Effort:** 16 hours

### Phase 5: Altruistic Routing
- Implement WoT-based forwarding logic
- Add `gossip_forward_cache` table
- Integrate with NIP-65 inbox/outbox relays
- Use greedy set cover for relay selection and multi-hop bridging as validated in simulation — see Simulation-Validated Algorithms section
- Test loop prevention and cache eviction
- Monitor bandwidth impact

**Estimated Effort:** 28 hours

**Total Estimated:** ~120 hours

---

## Testing Strategy

### Unit Tests
- Negentropy hash tree construction and reconciliation
- Wantlist jitter and backoff timing
- DAG gap detection with various fork patterns
- LRU cache eviction logic
- WoT-based forwarding decision tree

### Integration Tests
- Client A and Client B sync via Negentropy (no wantlist needed)
- Client A missing event triggers wantlist, Client B fulfills
- Concurrent fork creates multi-parent DAG node
- Altruistic forwarding delivers content without direct relay connection
- Story expiration auto-prunes after TTL

### E2E Tests
- Full sync workflow: Negentropy → Wantlist → DAG verification
- Gossip routing across 3+ clients with WoT graph
- Content-specific routing (tags vs stories vs wiki)

**Test Location:** `backend/pkg/sync/sync_test.go`, `backend/pkg/gossip/gossip_test.go`

---

## Performance Considerations

### Bandwidth
- Negentropy reduces sync bandwidth by ~90% (compressed hashes vs full event lists)
- Wantlists are ephemeral (no permanent storage)
- Gossip forwarding is selective (WoT-filtered, not broadcast to all)

### Storage
- DAG `prev_event_id` adds 32 bytes per event (~minimal overhead)
- Wantlist cache is bounded (10k events, auto-pruning)
- Gossip forward cache is bounded (10k events, 1-hour TTL)

### Connection Overhead
- Altruistic routing reduces websocket connections from O(followed_authors) to O(relay_types)
- Typical user: 1000 follows → 3 relays (inbox, outbox, general)

### Relay Load
- Negentropy offloads "what's missing" computation to client
- Ephemeral wantlists auto-expire (no relay storage burden)
- Gossip distributes load across peer network (not centralized relay)

---

## Known Limitations

1. **Negentropy Library Dependency**
   - Requires Go implementation of Negentropy protocol
   - Must match NIP-77 specification exactly

2. **Wantlist Spam Risk**
   - Malicious client could spam wantlist requests
   - Mitigation: Rate limiting + WoT filtering of requesters

3. **DAG Complexity**
   - Concurrent forks require UI for merge visualization
   - Large DAG histories may need pruning strategy

4. **Gossip Privacy**
   - Forwarding reveals social graph relationships
   - Mitigation: Optional forwarding (user preference)

5. **Relay Compatibility**
   - NIP-40 expiration requires relay support
   - NIP-77 Negentropy requires relay support (or client-side polyfill)

---

## Next Steps

1. **Phase 1** - Implement NIP-65 relay metadata (prerequisite for routing)
2. **Phase 2** - Add Negentropy sync protocol (Tier 1)
3. **Phase 3** - Implement ephemeral wantlists (Tier 2)
4. **Phase 4** - Enhance DAG with `prev` tags and concurrent fork merging
5. **Phase 5** - Build altruistic routing with WoT-based forwarding

---

Related: [[Core Nostr Infrastructure]], [[Advanced Features]], [[08-Advanced-Features#Sync Architecture]], [[Rendezvous System]], [[WoT Filtering]]
