# Hyfae Engine Backend API

The Flutter frontend communicates with the Rust/Go backend core via Foreign Function Interface (FFI). Communication is JSON-over-FFI, using a single asynchronous request/event architecture.

## Core Interaction Concept

The frontend **sends** requests using `HyfaeEngine.send(EngineRequest)` and **listens** for asynchronous responses and pushes via the `HyfaeEngine.events` stream.

### Request Payload (`EngineRequest`)

Sent from Flutter to Core:

```json
{
  "requestId": 123,
  "module": "twitter",     // "twitter", "reddit", "stories", "market", "wiki"
  "operation": "post.like",
  "type": "command",       // "query", "command", "job"
  "payload": {
    "postId": "p_12345",
    "wotRating": 4         // Important: All actions carry a WoT trust rating
  }
}
```

### Event Payload (`EngineEvent`)

Emitted from Core to Flutter streams:

```json
{
  "requestId": 123,        // Matches request ID if it's a direct response
  "module": "twitter",
  "operation": "post.like",
  "type": "result",        // "result" (for query/command), "event" (for pushes), "error"
  "payload": {
    "success": true,
    "items": []            // Returned for queries
  }
}
```

---

## Moduler Endpoints Overview

Below is the surface area currently expected by the frontend providers.

### 1. Feed Module (Twitter-style)
`module: "twitter"`

| Operation | Type | Payload Parameters | Description |
|-----------|------|--------------------|-------------|
| `feed.get` | `query` | `{"limit": 40}` | Fetches initial feed posts. |
| `post.create` | `command` | `{"content": "...", "tags": "..."}` | Publishes a new broadside post. |
| `post.like` | `command` | `{"postId": "...", "wotRating": int}` | Registers a positive network signal. |
| `post.repost` | `command` | `{"postId": "...", "wotRating": int}` | Boosts a post to followers. |
| `post.reply` | `command` | `{"postId": "...", "content": "...", "wotRating": int}` | Replies inline to a post. |

### 2. Boards Module (Reddit-style)
`module: "reddit"`

| Operation | Type | Payload Parameters | Description |
|-----------|------|--------------------|-------------|
| `communities.list`| `query` | `{}` | Lists known networked communities. |
| `feed.get` | `query` | `{"community": "...", "limit": 50}` | Gets threads for a specific board. |
| `post.vote` | `command` | `{"community": "...", "postId": "...", "direction": "up|down", "wotRating": int}` | Registers a threaded vote. |
| `post.comment` | `command` | `{"postId": "...", "content": "...", "parentCommentId": "...", "wotRating": int}` | Posts a nested comment. |

### 3. Stories Module
`module: "stories"`

| Operation | Type | Payload Parameters | Description |
|-----------|------|--------------------|-------------|
| `story.react` | `command` | `{"storyId": "...", "wotRating": int}` | Rates/reacts to an ephemeral story. |
| `story.reply` | `command` | `{"storyId": "...", "message": "..."}` | Sends direct message reply. |

### 4. Market Module
`module: "market"`

| Operation | Type | Payload Parameters | Description |
|-----------|------|--------------------|-------------|
| `order.complete` | `command` | `{"listingId": "...", "notes": "...", "wotRating": int}` | Initiates a peer-to-peer purchase. |

### 5. Network Module
`module: "network"`

| Operation | Type | Payload Parameters | Description |
|-----------|------|--------------------|-------------|
| `graph.get` | `query` | `{}` | Returns mapping of network nodes and edges from the local node's perspective. |

---

## Implementing the Backend Core

To implement the backend for the Flutter UI:
1. Export a C API with three methods: `hy_init`, `hy_shutdown`, and `hy_send_json`.
2. Implement an event dispatcher that calls back into Dart via `NativeCallable`.
3. Handle the JSON payload shapes defined above.
4. **Critical**: Incorporate the `wotRating` values into your local trust graph generation. The UI strictly enforces that nearly all network mutations must carry a numeric `wotRating` (1-5) to build peer accuracy maps.
