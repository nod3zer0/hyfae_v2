# Advanced Features

Rendezvous system, content requests, and distributed reporting.

## Status Summary

| Feature | Status | Notes |
|---------|--------|-------|
| Rendezvous System | ❌ Missing | Ad-hoc relay selection |
| Content Request Protocol | ❌ Missing | Retroshare-style requests |
| Distributed Reporting | ❌ Missing | Community notes consensus |
| Sync Architecture | 🚧 Partial | E2E tests exist |

---

## ❌ Rendezvous System

Ad-hoc relay discovery and selection for ephemeral connections.

### Problem Statement

Users need to:
1. Discover nearby relays without central directory
2. Create temporary relays for group conversations
3. Bootstrap into network without pre-configured relays

### Proposed Design

#### 1. Relay Discovery via Nostr Metadata

```go
// Kind 10000: Relay advertisement (proposed)
{
  "kind": 10000,
  "tags": [
    ["r", "wss://relay.example.com"],
    ["name", "Local Community Relay"],
    ["location", "42.3601,-71.0589"],  // lat,lon
    ["radius", "50"],                    // km
    ["topics", "tech,local"]
  ]
}
```

#### 2. Proximity-Based Selection

```go
func findNearbyRelays(userLocation, maxDistance float64) ([]Relay, error) {
    // Query Nostr events with location tags
    // Calculate haversine distance
    // Return sorted by proximity + uptime
}
```

#### 3. Temporary Relay Creation

```go
{
  "operation": "rendezvous.create_temp_relay",
  "payload": {
    "duration": 3600,      // seconds
    "max_connections": 10,
    "topics": ["garden", "tools"]
  },
  "response": {
    "relayUrl": "ws://192.168.1.100:8080",
    "joinCode": "abc123"
  }
}
```

### Links
- [[Relay Pool]] - Connection management
- [[Node Status Screen]] - Relay health

---

## ❌ Content Request System

Retroshare/Freenet-style content fetching from network peers.

### Problem Statement

When user lacks content locally:
1. Request from friends first
2. Escalate to friends-of-friends
3. Cache received content for others

### Proposed Protocol

#### 1. Content Request Message

```go
{
  "type": "content_request",
  "request_id": "uuid",
  "content_type": "post|wiki|story",
  "content_id": "event_id_or_article_id",
  "ttl": 3600,  // seconds
  "hops_remaining": 3
}
```

#### 2. Request Forwarding Logic

```go
func handleContentRequest(req ContentRequest, senderPub string) {
    if hasContent(req.ContentID) {
        sendContent(req.RequestID, getStoredContent(req.ContentID))
        return
    }

    if req.HopsRemaining > 0 {
        // Forward to other friends
        for _, friend := range getFriendsExcept(senderPub) {
            forwardToPeer(friend, req)
        }
    }
}
```

#### 3. Response Handling

```go
func handleContentResponse(reqID, content []byte, sourcePub string) {
    storeContent(reqID, content)
    notifyOriginalRequester(reqID, content, sourcePub)

    // Optionally cache for future requests
    cacheContent(reqID, content, ttl: 24*hour)
}
```

### API Operations Needed

```go
{
  "operation": "content.request",
  "payload": {
    "contentType": "wiki",
    "contentId": "article_123"
  }
}

{
  "operation": "content.list_missing",
  "payload": {
    "contextId": "conversation_456"
  },
  "response": {
    "missingItems": [
      {"type": "post", "id": "...", "author": "..."},
      {"type": "wiki", "id": "...", "title": "..."}
    ]
  }
}
```

### Links
- [[DM System]] - Peer communication
- [[Caching Strategy]] - Storage optimization

---

## ❌ Distributed Reporting System

Community-driven fact-checking and context annotations.

### Problem Statement

Multiple users can add context notes to posts. Need:
1. Voting mechanism for note quality
2. WoT-weighted consensus
3. Visibility ranking algorithm
4. Anti-abuse measures

### Proposed Algorithm

#### 1. Note Scoring

```go
func calculateNoteScore(noteID string) float64 {
    evaluations := getNoteEvaluations(noteID)

    var weightedSum, totalWeight float64
    for _, ev := range evaluations {
        weight := getWoTScore(ev.EvaluatorPub, "moderation")
        weightedSum += ev.HelpfulnessRating * weight
        totalWeight += weight
    }

    if totalWeight == 0 {
        return 0  // New note, no votes yet
    }

    return weightedSum / totalWeight
}
```

#### 2. Visibility Threshold

```go
func shouldShowNote(note PostContextNote, postAuthorPub string) bool {
    score := calculateNoteScore(note.ID)

    // Hide self-serving notes
    if note.AuthorPub == postAuthorPub {
        return score > 0.8  // Higher threshold
    }

    // Standard threshold
    return score > 0.5
}
```

#### 3. Consensus State Machine

```
PENDING → APPROVED (score > threshold)
PENDING → REJECTED (score < negative_threshold)
PENDING → DISPUTED (conflicting high-WoT votes)
APPROVED → REJECTED (new evidence)
```

### Database Schema

```sql
CREATE TABLE context_notes (
    id TEXT PRIMARY KEY,
    post_id TEXT NOT NULL,
    author_pub TEXT NOT NULL,
    content TEXT NOT NULL,
    x_coord REAL,
    y_coord REAL,
    is_emergency BOOLEAN DEFAULT FALSE,
    created_at INTEGER
);

CREATE TABLE context_evaluations (
    id TEXT PRIMARY KEY,
    note_id TEXT REFERENCES context_notes(id),
    evaluator_pub TEXT NOT NULL,
    helpfulness_rating REAL,  -- -1.0 to 1.0
    wot_score_at_eval REAL,   -- Snapshot for audit
    created_at INTEGER
);
```

### API Operations

```go
{
  "operation": "context.add",
  "payload": {
    "postId": "post123",
    "content": "Actually, the study cited here was retracted...",
    "isEmergency": false
  }
}

{
  "operation": "context.evaluate",
  "payload": {
    "noteId": "note456",
    "helpfulnessRating": 0.8  // -1.0 to 1.0
  }
}

{
  "operation": "context.get_aggregated",
  "payload": {
    "postId": "post123"
  },
  "response": {
    "notes": [
      {
        "content": "...",
        "score": 0.75,
        "evaluationCount": 12,
        "isConsensus": true
      }
    ]
  }
}
```

### Links
- [[Context Note Model]] - Data structure
- [[Aggregated Context Box]] - Display
- [[Distributed Reporting]] - Backend logic

---

## 🚧 Sync Architecture

**Location:** `backend/pkg/chat/sync.go`, `backend/pkg/chat/chat_e2e_test.go`

### Current State

- Background sync daemon fetches peer message history
- Event bridge pushes updates to frontend
- E2E tests verify sync behavior

### Proposed Replacement

See [[09-Data-Routing-Sync-Architecture]] for comprehensive two-tier synchronization model:
- **Tier 1:** Negentropy (NIP-77) for efficient client-to-relay delta sync
- **Tier 2:** Ephemeral wantlists for peer-assisted gap filling
- **DAG Chaining:** `prev` tags for precise gap detection
- **Altruistic Routing:** NIP-65 inbox/outbox for reduced connection overhead

Current basic historical backfill will be superseded by this architecture.

### Needed Improvements (Current System)

1. **Incremental Sync**
   - Track last seen event ID per peer
   - Only fetch new events
   - Handle relay disconnects gracefully

2. **Conflict Resolution**
   - Last-write-wins for messages
   - Vector clocks for causal ordering

3. **Bandwidth Optimization**
   - Compress large payloads
   - Batch small requests

### Links
- [[09-Data-Routing-Sync-Architecture]] - Full protocol specification
- [[Event Bridge]] - FFI callback system
- [[SimplePool]] - Nostr subscription management

---

## Next Steps

1. **Rendezvous** - Design relay discovery protocol
2. **Content Requests** - Implement request/response cycle
3. **Distributed Reporting** - Build voting algorithm
4. **Sync Optimization** - Reduce redundant fetches

---

Related: [[Core Nostr Infrastructure]], [[Wiki Module]], [[WoT Filtering]]
