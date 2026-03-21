# Hyfae Backend Engine — API Contract

This document is **the source of truth** for writing the Hyfae backend.  
It is derived directly from the Flutter front-end source code — every field shown here is exactly what the provider reads or writes.

---

## Protocol Overview

The engine communicates over a **bidirectional JSON message bus** exposed via FFI.

```
Flutter → send(EngineRequest) → Backend
Backend → emit(EngineEvent)  → Flutter
```

### EngineRequest (Flutter → Backend)
```json
{
  "requestId": 42,
  "module":    "twitter",
  "operation": "feed.get",
  "type":      "query",
  "payload":   {}
}
```

| Field | Type | Description |
|-------|------|-------------|
| `requestId` | `int` | Monotonically increasing per provider. Echo it back in the response so the right FutureProvider resolves. |
| `module` | `string` | `twitter`, `reddit`, `wiki`, `stories`, `network`, `market`, `relay` |
| `operation` | `string` | Operation name (see sections below) |
| `type` | `string` | `"query"` (read-only) · `"command"` (mutates state) · `"job"` (long-running background) |
| `payload` | `object` | Module-specific arguments |

### EngineEvent (Backend → Flutter)
```json
{
  "type":      "result",
  "module":    "twitter",
  "operation": "feed.get",
  "requestId": 42,
  "jobId":     null,
  "payload":   {}
}
```

| `type` | Meaning |
|--------|---------|
| `"result"` | Direct response to a query or command |
| `"event"` | Unsolicited push (e.g. new post arrived from network) |
| `"error"` | Failure. Set `payload.message` with a human-readable error. |
| `"ack"` | Optional lightweight acknowledgement for commands |

> **Important**: The frontend's `networkGraphProvider` uses a 2-second timeout — backend must respond within that window or the UI falls back to stub data.

---

## Module: `twitter` — Microblog

### `feed.get` · query
Fetch WoT-ranked microblog feed.

**Request**
```json
{ "limit": 40 }
```

**Response event** (`type: "result"`, `operation: "feed.get"`)
```json
{
  "items": [
    {
      "id":                "string",
      "content":           "string",
      "timestamp":         "2024-01-15T10:30:00Z",
      "imageUrl":          "string|null",
      "wotScore":          4.2,
      "boostedByNetwork":  false,
      "replyCount":        3,
      "repostCount":       1,
      "likeCount":         11,
      "author": {
        "pubkey":   "npub1...",
        "nickname": "alice",
        "avatarUrl": null,
        "wotScore": 4.8
      }
    }
  ]
}
```

**Push event** (`type: "event"`, `operation: "event.new"`)  
Emitted whenever a new post arrives from the network. Single-item payload:
```json
{ "item": { /* same shape as feed item */ } }
```

---

### `post.create` · command
Publish a new post.
```json
{ "content": "string" }
```
No result event required; UI uses optimistic local insert.

---

### `post.like` · command
```json
{
  "postId":    "string",
  "wotRating": 4
}
```
`wotRating` is an integer 1–5. UI applies optimistic update immediately.

---

### `post.repost` · command
```json
{
  "postId":    "string",
  "wotRating": 4
}
```

---

### `post.reply` · command
```json
{
  "postId":    "string",
  "content":   "string",
  "wotRating": 4
}
```

---

## Module: `reddit` — Boards / Communities

### `communities.list` · query
Fetch communities the user subscribes to.
```json
{}
```

**Response event** (`type: "result"`, `operation: "communities.list"`)
```json
{ "items": ["mycology", "p2p", "science"] }
```

---

### `feed.get` · query  
Fetch posts for a specific community.
```json
{ "community": "mycology", "limit": 50 }
```

**Response event** (`type: "result"`, `operation: "feed.get"`)  
⚠️ Must include `"community"` field so the frontend can route to the correct provider instance.
```json
{
  "community": "mycology",
  "items": [
    {
      "id":               "string",
      "content":          "string",
      "timestamp":        "ISO8601",
      "wotScore":         4.1,
      "boostedByNetwork": false,
      "commentCount":     7,
      "author": {
        "pubkey":    "npub...",
        "nickname":  "alice",
        "avatarUrl": null
      }
    }
  ]
}
```
> Note: The frontend reads `json['commentCount']` (not `replyCount`) for Reddit posts.

---

### `post.vote` · command
```json
{
  "community": "mycology",
  "postId":    "string",
  "direction": "up",
  "wotRating": 4
}
```
`direction` is `"up"` or `"down"`.

---

### `post.comment` · command
```json
{
  "postId":    "string",
  "content":   "string",
  "wotRating": 4
}
```

---

### `post.create` · command
```json
{
  "community": "mycology",
  "title":     "string",
  "content":   "string",
  "link":      "string|null"
}
```

---

## Module: `wiki` — Federated Wiki

### `articles.trending` · query
```json
{}
```

**Response event** (`type: "result"`, `operation: "articles.trending"`)
```json
{
  "items": [
    { "id": "string", "title": "string", "wotScore": 4.3 }
  ]
}
```

---

### `articles.search` · query
```json
{ "query": "mushroom", "limit": 40 }
```
**Response event** (`type: "result"`, `operation: "articles.search"`)  
Same shape as `articles.trending`, filtered by query.

---

### `article.edit` · command
Submit a new version of an article.
```json
{
  "articleId": "string",
  "markdown":  "string",
  "wotRating": 4
}
```

---

### `get_wiki_versions` · query
Fetch all subjective versions of an article authored by nodes in the trust graph.
```json
{ "dTag": "string" }
```

**Response event** (`type: "result"`, `operation: "get_wiki_versions"`)
```json
{
  "items": [
    {
      "authorPub":      "npub...",
      "authorNickname": "alice",
      "dTag":           "string",
      "content":        "string (markdown)",
      "wotScore":       4.5,
      "createdAt":      "ISO8601",
      "sections":       []
    }
  ]
}
```

---

### `accept_wiki_version` · command
Accept a specific author's version as your canonical view.
```json
{
  "authorPub": "npub...",
  "dTag":      "string",
  "score":     4
}
```

---

### `create_wiki_from_post` · command
Create a new anonymous wiki article bound to a post.
```json
{
  "postId":   "string",
  "title":    "string",
  "markdown": "string"
}
```

---

### `attach_wiki_context` · command (cross-module)
Link an existing wiki article to a post as context annotation.
```json
{
  "postId":    "string",
  "articleId": "string",
  "wotRating": 4
}
```

---

## Module: `stories` — Ephemeral Stories

### `stories.list` · query
Fetch active stories from the trust graph.
```json
{ "limit": 30 }
```

**Response event** (`type: "result"`, `operation: "stories.list"`)
```json
{
  "items": [
    {
      "id":        "string",
      "nickname":  "alice",
      "avatarUrl": null,
      "expiresAt": "ISO8601",
      "wotScore":  4.7
    }
  ]
}
```
Frontend filters out expired stories (`expiresAt < now`) and sorts by `wotScore` descending, then `expiresAt` ascending.

---

### `story.react` · command
React to a story with a WoT rating.
```json
{
  "storyId": "string",
  "rating":  4.0
}
```
`rating` is a double (from the `AccuracySlider`), not an integer.

---

### `story.reply` · command
Reply to a story.
```json
{
  "storyId": "string",
  "message": "string"
}
```

---

## Module: `network` — Trust Graph

### `graph.get` · query
Fetch the user's local trust graph.
```json
{}
```

**Response event** (`type: "result"`, `operation: "graph.get"`)  
⚠️ Must arrive within **2 seconds** or the UI falls back to stub data.
```json
{
  "nodes": [
    {
      "id":      "0",
      "kind":    "self",
      "label":   "you",
      "sub":     "local node",
      "trusted": true
    }
  ],
  "edges": [
    { "a": "0", "b": "1", "kind": "friend" }
  ]
}
```

**Node `kind` values**: `"self"`, `"friend"`, `"extended"`, `"relay"`  
**Edge `kind` values**: `"friend"`, `"extended"`, `"relay"`

---

## Module: `market` — Marketplace

### `order.complete` · command
Confirm an order and optionally rate the seller.
```json
{
  "listingId":     "string",
  "deliveryNotes": "string",
  "wotRating":     4
}
```

---

## Module: `relay` — Relay Negotiation

### `bootstrap` · command
Initiate relay bootstrap / peer discovery.
```json
{}
```

**Push event** (`type: "event"`, `operation: "relay.negotiation.update"`)  
Emitted during bootstrapping. Used to update the `relayNegotiationsProvider` state.
```json
{
  "friendNickname": "alice",
  "status":         "pending",
  "proposedRelays": ["nos.lol", "relay1.example.com"]
}
```

---

## Module: `core` — Shared Utilities

### `get_topic_tree` · query
Fetch the topic/tag taxonomy for autocomplete.
```json
{}
```
Response: `{ "topics": ["string"] }` — flat list or nested tree.

---

## Data Model Reference

### Post (shared across twitter/reddit)
```json
{
  "id":               "string",
  "content":          "string",
  "timestamp":        "ISO8601",
  "imageUrl":         "string|null",
  "wotScore":         4.2,
  "boostedByNetwork": false,
  "replyCount":       3,
  "repostCount":      1,
  "likeCount":        11,
  "author":           { "pubkey": "string", "nickname": "string", "avatarUrl": "string|null", "wotScore": 0.0 }
}
```
> Reddit posts use `commentCount` instead of `replyCount`. `repostCount`, `likeCount` are optional for reddit.

### Profile
```json
{ "pubkey": "npub...", "nickname": "string", "avatarUrl": "string|null", "wotScore": 0.0 }
```

### WoT Rating
All `wotRating` fields are **integer 1–5** from the slider unless noted as `double` (story.react).

---

## FFI Integration — C ABI Contract

The backend must export the following C functions from `libhyfae.so` / `libhyfae.dylib` / `hyfae.dll`:

```c
// Initialise the engine. config_json may contain node keypair, relay list, etc.
// Returns 0 on success.
int  hy_init(const char* config_json);

// Send a request from Dart → Go. json is a UTF-8 encoded EngineRequest.
// Must be non-blocking; enqueue and return immediately.
// Returns 0 on success.
int  hy_send_json(const char* json);

// === Primary event delivery (REQUIRED) ======================================
//
// Register the Dart callback. Go calls this function pointer on every event.
// The pointer is valid for the lifetime of the Dart isolate — do not cache
// it across hy_shutdown/hy_init cycles.
//
// MEMORY: the `event_json` pointer is owned by Go's CGo allocator.
//   - Dart will read it synchronously during the callback.
//   - Dart will NOT call hy_free_string on it.
//   - You MAY free it immediately after the callback returns.
//
// Returns 0 on success.
int  hy_set_event_callback(void (*callback)(const char* event_json));

// === Legacy poll (OPTIONAL — keep for debugging/tests only) =================
// Returns a heap-allocated UTF-8 JSON string, or NULL if queue is empty.
// Caller must free with hy_free_string.
const char* hy_poll_event_json(void);

// Free a string previously returned by hy_poll_event_json.
void hy_free_string(const char* ptr);

// Flush pending events, close connections, free resources. Returns 0.
int  hy_shutdown(void);
```

### Go / CGo Implementation Pattern

```go
//export hy_set_event_callback
func hy_set_event_callback(cb *C.EventCallback) C.int {
    globalCb = cb   // store safely; called from any goroutine
    return 0
}

// Call this whenever a new EngineEvent is ready:
func emitEvent(jsonBytes []byte) {
    if globalCb == nil { return }
    cs := C.CString(string(jsonBytes))
    C.call_event_callback(globalCb, cs)
    // cs is safe to free after callback returns (Dart has read it)
    C.free(unsafe.Pointer(cs))
}
```

### Dart Side

The Dart bridge (`HyfaeEventBridge`) uses `NativeCallable.listener(fn)` to create a
safe cross-thread function pointer. It passes the `.nativeFunction` pointer to the
backend via `hy_set_event_callback`. Go may call it from any OS thread.

```dart
_nativeCallable = NativeCallable<Void Function(Pointer<Utf8>)>.listener(
  _onNativeEvent,   // called on the Dart isolate event loop
);
_bindings.setEventCallback(_nativeCallable!.nativeFunction);
```

---

## Latency Requirements

The frontend enforces aggressive timeouts derived from the provider source. Violating
these will cause the UI to silently fall back to stub data — the user will see no live
data from your backend.

| Module | Operation | Dart timeout | Notes |
|--------|-----------|-------------|-------|
| `network` | `graph.get` | **2 000 ms** | Hard `Stream.timeout` in `networkGraphProvider`. Optimise SQLite trust-graph query with index on `pubkey`. |
| `twitter` | `feed.get` | None (best-effort) | Feed replaces stub on arrival; no timeout, but >3 s feels broken. |
| `reddit` | `feed.get` | None | Same as above. |
| `wiki` | `articles.trending` | None | — |
| `wiki` | `get_wiki_versions` | None | — |
| All modules | `hy_send_json` | sync | Must return near-instantly (< 1 ms). Enqueue internally; never block the FFI call. |

### Optimisation Checklist for the Backend Developer
- [ ] `hy_send_json` enqueues to a buffered Go channel and returns — never touches IO on the caller.
- [ ] SQLite WAL mode enabled (`PRAGMA journal_mode=WAL`).
- [ ] Trust-graph query: index on `(src_pubkey, dst_pubkey)`.
- [ ] `graph.get` handler completes SQLite work off the main channel goroutine.
- [ ] Feed queries use `LIMIT` and are indexed on `(created_at DESC)`.
- [ ] Callback (`hy_set_event_callback`) is called before the first `hy_send_json` that expects a response.

---

## Local Development

1. Implement and compile `libhyfae.so` exposing all symbols above.
2. Place the `.so` in the platform build dir (e.g. `linux/x86_64/`).
3. In `bootstrap.dart`, swap `MockHyfaeEngine` → `FfiHyfaeEngine`.
4. `HyfaeEventBridge.start()` will call `hy_set_event_callback` — make sure the backend is fully initialised before returning from `hy_init`.
5. All providers automatically promote from stub data to live data when the first matching `"result"` event arrives.

> **No polling required.** The old `hy_poll_event_json` path is retained only for debugging. Production builds must use `hy_set_event_callback`.


## Module: `identity` — Account Management

### `generate` · command
Generate a deterministic dual-key identity from a fresh 24-word BIP39 mnemonic. Returns a Yggdrasil Ed25519 public key and Nostr secp256k1 keypair.
```json
{}
```

**Response event** (`type: "result"`, `operation: "generate"`)
```json
{
  "mnemonic":  "word word word...",
  "nostrNpub": "npub1...",
  "nostrPriv": "nsec1...",
  "yggPubKey": "hex..."
}
```
