# Architecture Overview

System architecture, data flow, and cross-cutting concerns.

---

## System Diagram

```
┌─────────────────────────────────────────────────────────────────┐
│                        FRONTEND (Flutter)                        │
├─────────────────────────────────────────────────────────────────┤
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐        │
│  │ Twitter  │  │  Reddit  │  │   Wiki   │  │  Stories │        │
│  │  Module  │  │  Module  │  │  Module  │  │  Module  │        │
│  └────┬─────┘  └────┬─────┘  └────┬─────┘  └────┬─────┘        │
│       │             │              │             │               │
│       └─────────────┴──────────────┴─────────────┘               │
│                           │                                       │
│                  ┌────────▼────────┐                             │
│                  │  Engine Provider │                            │
│                  │  (FFI Bridge)    │                            │
│                  └────────┬────────┘                             │
└───────────────────────────┼──────────────────────────────────────┘
                            │ FFI (cgo)
┌───────────────────────────┼──────────────────────────────────────┐
│                    BACKEND (Go)                                   │
├───────────────────────────┼──────────────────────────────────────┤
│                  ┌────────▼────────┐                             │
│                  │   Router/Hub    │                              │
│                  └────────┬────────┘                             │
│       ┌───────────────────┼───────────────────┐                  │
│       │                   │                   │                  │
│  ┌────▼────┐      ┌───────▼───────┐    ┌──────▼──────┐          │
│  │ Identity│      │    Twitter    │    │    Network  │          │
│  │ Service │      │    Service    │    │   Service   │          │
│  └─────────┘      └───────────────┘    └─────────────┘          │
│       │                   │                   │                  │
│  ┌────▼───────────────────▼───────────────────▼──────┐          │
│  │              Relay Pool (Nostr)                    │          │
│  │  - Event publishing                                 │          │
│  │  - Subscription management                          │          │
│  │  - Sync daemon                                      │          │
│  └─────────────────────┬─────────────────────────────┘          │
│                        │                                         │
│  ┌─────────────────────▼─────────────────────────────┐          │
│  │              SQLite Database                       │          │
│  │  - posts, comments, reactions                       │          │
│  │  - wiki_articles, wiki_versions                     │          │
│  │  - users, trust_graph                               │          │
│  │  - relays, network_peers                            │          │
│  └────────────────────────────────────────────────────┘          │
└──────────────────────────────────────────────────────────────────┘
                            │
                    ┌───────▼───────┐
                    │   Nostr       │
                    │   Relays      │
                    └───────────────┘
```

---

## Core Components

### FFI Bridge

**Location:** `backend/cmd/hyfae_ffi/`, `frontend/lib/src/core/ffi/`

#### Contract
```c
int  hy_init(const char* config_json);
int  hy_last_error_json(void);          /* const char* return */
int  hy_send_json(const char* json);    /* const char* return */
int  hy_set_event_callback(void (*cb)(const char*));
void hy_free_string(const char* ptr);
const char* hy_slots_json(void);
const char* hy_demo_seed_json(const char* config_json);
int  hy_shutdown(void);
```

Eight exports in `backend/cmd/hyfae_ffi/main.go` plus the demo-seed
export (`hy_demo_seed_json`, implemented in `demo_seed.go`) — the retired
`hy_poll_event_json` poll stub is gone; events ride
`hy_set_event_callback` (or the wasm tier's poller).

#### Request/Response Flow
```
Flutter sends EngineRequest { module, operation, payload }
  → FFI receives via hy_send_json()
  → Router dispatches to module service
  → Service returns EngineEvent { type, data }
  → Callback pushed to Flutter
```

### Links
- [[Hyfae Engine]] - Dart bindings
- [[Hyfae Bindings]] - C FFI layer
- [[Backend Endpoints]] - Operation registry

---

## Data Models

### Post
```dart
{
  "id": string,           // Nostr event ID
  "content": string,
  "authorPub": string,
  "createdAt": int64,
  "tags": string[],
  "wotScore": float,
  "replyCount": int,
  "repostCount": int,
  "likeCount": int
}
```

### Profile
```dart
{
  "pubkey": string,
  "nickname": string?,
  "avatarUrl": string?,
  "wotScore": float
}
```

### ContextNote
```dart
{
  "id": string,
  "postId": string,
  "authorPub": string,
  "content": string,
  "xCoord": float?,
  "yCoord": float?,
  "isEmergency": bool
}
```

### Links
- [[Post Model]] - Full definition
- [[Profile Model]] - User data
- [[Context Note]] - Annotations

---

## Module Registry

**Location:** `frontend/lib/src/module_host/`

### Module Lifecycle

1. **Registration** - Module descriptor defines capabilities
2. **Activation** - Module host creates runtime context
3. **Communication** - Messages routed via engine provider
4. **Cleanup** - Resources released on deactivation

### Registered Modules
- TwitterModule
- RedditModule
- WikiModule
- StoriesModule
- MarketModule
- BazaarModule

### Links
- [[Module Registry]] - Backend registration
- [[Module Descriptor]] - Frontend interface

---

## Trust System Integration

### WoT Score Flow

```
User evaluates author on tag "tech/programming"
  → Stored in trust_evaluations table
  → When rendering feed:
     - Extract tags from post content
     - Query trust.bulk_get for all authors
     - Calculate average per post
     - Display WoT badge
```

### Links
- [[WoT Scoring]] - Algorithm details
- [[Trust Service]] - Backend implementation
- [[WoT Badge]] - UI component

---

## Error Handling

### FFI Error Propagation

```
Backend error → EngineEvent { type: "error", data: {...} }
  → Flutter catches in event stream
  → Shows snackbar/alert
  → Logs to diagnostics
```

### Retry Strategy

- Network failures: Exponential backoff (max 5 retries)
- Relay disconnect: Reconnect after 30s
- DB lock: Queue and retry after 100ms

---

## Testing Strategy

### Backend Tests
- Unit tests in each package (`*_test.go`)
- E2E chat sync test (`chat_e2e_test.go`)
- Test coverage target: 80%

### Frontend Tests
- Widget tests for critical UI
- Integration tests for user flows
- Mock FFI for isolated testing

### Links
- [[Twitter Tests]] - Backend unit tests
- [[Widget Tests]] - Frontend tests
- [[E2E Tests]] - End-to-end scenarios

---

## Performance Considerations

### Feed Rendering
- Bulk WoT scoring (avoid N queries)
- Virtual scrolling for long feeds
- Image lazy loading

### Database
- WAL mode for concurrent access
- Indexes on frequently queried columns
- Connection pooling

### Nostr
- Merged subscriptions (reduce WebSocket load)
- Event deduplication
- Lazy history fetch

---

Related: [[Core Nostr Infrastructure]], [[FFI Engine]], [[Database Schema]]
