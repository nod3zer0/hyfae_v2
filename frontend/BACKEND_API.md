# Hyfae Backend Engine API Specification

This document is auto-derived from the Flutter frontend. It lists every `module + operation` call the UI makes, the request payload it sends, and the event format it expects back.

The engine uses a message-passing protocol:
- **Requests** are sent via `HyfaeEngine.send(EngineRequest)` — serialized as JSON.
- **Events** are received on an event stream as `EngineEvent` — also JSON.
- Every request carries a `requestId` that the backend echoes in the response event's `requestId` field (where possible).

```json
// EngineRequest shape
{
  "requestId": 123,
  "module": "twitter",
  "operation": "feed.get",
  "type": "query",        // "query" | "command" | "job"
  "payload": {}
}

// EngineEvent shape
{
  "type": "result",       // "result" | "event" | "error"
  "module": "twitter",
  "operation": "feed.get",
  "requestId": 123,
  "jobId": null,
  "payload": {}
}
```

---

## Module: `twitter` — Microblog feed

### `feed.get` · query
Fetch the user's WoT-ranked microblog feed.

**Request payload:**
```json
{ "limit": 40 }
```

**Response event** (`type: "result"`, `operation: "feed.get"`):
```json
{
  "items": [
    {
      "id": "string",
      "content": "string",
      "timestamp": "ISO8601",
      "imageUrl": "string|null",
      "wotScore": 4.2,
      "boostedByNetwork": false,
      "replyCount": 3,
      "repostCount": 1,
      "likeCount": 11,
      "author": {
        "pubkey": "npub...",
        "nickname": "alice",
        "avatarUrl": "string|null",
        "wotScore": 4.8
      }
    }
  ]
}
```

**Push event** (`type: "event"`, `operation: "event.new"`):
Streamed when a new post arrives from the network. Payload is a single `item` with the same shape as a feed item.
```json
{ "item": { /* same as feed item above */ } }
```

---

### `post.create` · command
Publish a new post.

**Request payload:**
```json
{ "content": "string" }
```

**Response event** (`type: "result"`, `operation: "post.create"`):
```json
{ "id": "string" }
```

---

### `post.like` · command
Rate/endorse a post (WoT-aware).

**Request payload:**
```json
{ "postId": "string", "wotRating": 5 }
```
`wotRating` is 1–5. May be omitted for a simple tap (default neutral).

---

### `post.repost` · command
Repost and optionally rate.

**Request payload:**
```json
{ "postId": "string", "wotRating": 4 }
```

---

### `post.reply` · command
Reply to a tweet-style post with optional WoT context rating.

**Request payload:**
```json
{ "postId": "string", "content": "string", "wotRating": 4 }
```

---

### `post.context` · command
Attach a free-text context annotation to a post.

**Request payload:**
```json
{ "postId": "string", "content": "string", "wotRating": 4 }
```

---

## Module: `reddit` — Boards / communities

### `communities.list` · query
List communities the user is subscribed to.

**Request payload:** _(empty)_

**Response event** (`operation: "communities.list"`):
```json
{ "items": ["nostr", "flutter", "hyfae"] }
```

---

### `feed.get` · query
Get posts for a specific community.

**Request payload:**
```json
{ "community": "nostr", "limit": 50 }
```

**Response event** (`operation: "feed.get"`):
Matches the feed item shape from the twitter module, plus:
```json
{
  "community": "nostr",
  "items": [
    {
      "id": "string",
      "content": "string",
      "timestamp": "ISO8601",
      "wotScore": 4.0,
      "commentCount": 12,
      "boostedByNetwork": false,
      "author": { "pubkey": "npub...", "nickname": "string", "avatarUrl": "string|null" }
    }
  ]
}
```

---

### `post.vote` · command
Vote on a board post, with WoT quality rating.

**Request payload:**
```json
{ "community": "nostr", "postId": "string", "direction": "up|down", "wotRating": 4 }
```

---

### `post.comment` · command
Comment on a board post with WoT rating.

**Request payload:**
```json
{ "postId": "string", "content": "string", "wotRating": 4 }
```

---

## Module: `wiki` — Collaborative knowledge base

### `articles.trending` · query
Get a ranked list of trending wiki articles.

**Request payload:** _(empty)_

**Response event** (`operation: "articles.trending"`):
```json
{
  "items": [
    { "id": "string", "title": "string", "wotScore": 4.7 }
  ]
}
```

---

### `articles.search` · query
Search wiki articles by title/content.

**Request payload:**
```json
{ "query": "string", "limit": 40 }
```

**Response event** (`operation: "articles.search"`):
Same shape as `articles.trending` response.

---

### `article.edit` · command
Submit a new version of an existing wiki article.

**Request payload:**
```json
{ "articleId": "string", "markdown": "string", "wotRating": 4 }
```
`wotRating` is optional (user's self-assessed quality).

---

### `accept_wiki_version` · command
Accept a specific author's version as the canonical view (records in WoT graph).

**Request payload:**
```json
{ "authorPub": "npub...", "dTag": "string", "score": 5 }
```

---

### `create_wiki_from_post` · command
Create an anonymous wiki article bound to a specific post (from Add Context sheet).

**Request payload:**
```json
{
  "eventId": "postId",
  "title": "string",
  "content": "Markdown string",
  "anonymous": true
}
```

**Response event** (`operation: "create_wiki_from_post"`):
```json
{ "articleId": "string" }
```

---

## Module: `post` — Cross-module post actions

### `attach_wiki_context` · command
Link an existing wiki article as context for a post.

**Request payload:**
```json
{ "postId": "string", "articleId": "string" }
```

---

## Module: `stories` — Ephemeral stories

### `stories.list` · query
List stories from the user's network.

**Request payload:** _(empty)_

**Response event** (`operation: "stories.list"`):
```json
{
  "items": [
    {
      "id": "string",
      "authorNickname": "string",
      "authorPubkey": "npub...",
      "mediaUrl": "string",
      "wotScore": 4.0,
      "expiresAt": "ISO8601"
    }
  ]
}
```

---

### `story.react` · command
Rate/react to a story with a WoT quality rating.

**Request payload:**
```json
{ "storyId": "string", "wotRating": 5 }
```

---

### `story.reply` · command
Send a direct reply to a story.

**Request payload:**
```json
{ "storyId": "string", "message": "string" }
```

---

## Module: `market` — P2P marketplace

### `order.complete` · command
Mark an order as completed and rate the seller.

**Request payload:**
```json
{ "listingId": "string", "deliveryNotes": "string", "wotRating": 4 }
```

---

## Module: `network` — Trust graph / social graph

### `graph.get` · query
Fetch the user's social/trust network graph.

**Request payload:** _(empty)_

**Response event** (`operation: "graph.get"`):
```json
{
  "nodes": [
    { "id": "string", "kind": "self|friend|extended|relay", "label": "string", "sub": "string", "trusted": true }
  ],
  "edges": [
    { "a": "nodeId", "b": "nodeId", "kind": "friend|relay|extended" }
  ]
}
```

Node kinds:
- `self` — the local user
- `friend` — first-degree WoT contact
- `extended` — second-degree contact
- `relay` — nostr relay server

Edge kinds:
- `friend` — direct WoT trust edge
- `relay` — routing edge through a relay
- `extended` — indirect peer connection

---

## Module: `core` / `topics`

### `get_topic_tree` · query
Fetch the topic classification tree.

**Request payload:** _(empty)_

---

## Module: `relay` — Nostr relay management

### `bootstrap` · command
Trigger relay discovery and connection bootstrapping.

**Request payload:** _(empty)_

**Response events** (`operation: "relay.negotiation.update"`):
Expected to stream negotiation status updates:
```json
{
  "relayUrl": "wss://nos.lol",
  "status": "connecting|connected|failed",
  "ping": 42
}
```

---

## WoT Rating Convention

All commands that accept `wotRating` use a 1–5 integer scale:

| Score | Meaning |
|---|---|
| 5 | Excellent — high quality, trustworthy |
| 4 | Good |
| 3 | Neutral / unsure |
| 2 | Low quality |
| 1 | Harmful / misinformation |

When `wotRating` is omitted, the backend should treat it as a neutral signal (score 3) or ignore it entirely depending on context.

---

## Notes for Backend Implementation

1. **All operations are fire-and-forget from the UI perspective.** The UI sends a request and listens for a matching `EngineEvent` by `module + operation`. It does NOT await a return value from `send()`.
2. **Local-first design.** The UI shows stub/dummy data immediately and replaces it when a backend event arrives. Don't rely on the UI blocking on a response.
3. **requestId matching** is used in `networkGraphProvider` (timeout-based fallback). Other providers match by `module + operation` only.
4. **`anonymous: true`** in wiki article creation means the article should be published without linking to the user's pubkey.
5. **`wotRating` is always optional** — the UI makes both tap (ratingless) and hold (with rating) paths available.
