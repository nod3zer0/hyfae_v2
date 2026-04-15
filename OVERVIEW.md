# Hyfae - Project Overview

A decentralized social platform inspired by mycology networks, combining multiple content sources (Twitter-like feeds, Reddit-like communities, federated wiki) with a Web of Trust (WoT) reputation system. Built on Nostr protocol for federated communication.

---

## Architecture

### Tech Stack
- **Frontend**: Flutter/Dart (mobile app)
- **Backend**: Go library compiled as FFI binary
- **Database**: SQLite (local storage)
- **Communication**: Nostr protocol (NIP implementations)
- **Integration**: C FFI (no sockets - direct library linking)

### Core Design Principles
- **FFI-only integration**: Backend runs as native library, no network sockets
- **Stream-first UI**: Real-time event-driven updates via callback bridge
- **Thin frontend**: Business logic in Go, Flutter handles presentation
- **Modular features**: Independent modules for stories, twitter, reddit, wiki, market

---

## Project Structure

```
hyfae/
├── frontend/                 # Flutter application
│   ├── lib/
│   │   ├── modules/         # Feature modules (twitter, reddit, wiki, etc.)
│   │   ├── src/
│   │   │   ├── app/         # App shell & bootstrap
│   │   │   ├── core/        # FFI bindings, contracts, domain models
│   │   │   └── module_host/ # Module registration system
│   │   └── shared/          # Shared widgets & models
│   └── BACKEND_API.md       # Backend API contract (source of truth)
│
└── backend/                  # Go FFI library
    ├── cmd/hyfae_ffi/       # FFI entry point (C exports)
    ├── pkg/
    │   ├── core/            # Shared utilities (topic tree)
    │   ├── identity/        # Dual-key identity (Nostr + Yggdrasil)
    │   ├── network/         # Network/graph operations
    │   ├── relay/           # Relay pool management
    │   ├── chat/            # DM/chat functionality
    │   ├── store/           # SQLite database layer
    │   ├── twitter/         # Twitter-like microblog
    │   ├── reddit/          # Community boards
    │   ├── wiki/            # Federated wiki
    │   ├── stories/         # Ephemeral stories
    │   ├── market/          # Marketplace
    │   └── bazaar/          # Additional marketplace
    └── libhyfae.h           # C ABI header
```

---

## Key Features

### Modules

| Module | Purpose | Status |
|--------|---------|--------|
| **Twitter** | Microblog feed with WoT scoring | Implemented |
| **Reddit** | Community boards with voting | Implemented |
| **Wiki** | Federated wiki with version negotiation | Implemented |
| **Stories** | Ephemeral story reactions | Implemented |
| **Market** | Decentralized marketplace | In progress |
| **Bazaar** | Extended marketplace | In progress |
| **Chat/DM** | Direct messaging via Nostr | Implemented |
| **Identity** | Dual-key generation (Nostr + Ygg) | Implemented |

### Trust & Reputation System
- **Web of Trust (WoT)**: 1-5 star ratings propagated through trust graph
- **Trust Compass**: Multi-dimensional reputation evaluation
- **Reputation Radar**: Visual trust metrics display
- **Context Aggregation**: Layered context notes on content

### Cross-Module Features
- **Wiki-to-Post Context**: Attach wiki articles as contextual annotations
- **Unified WoT Scoring**: Consistent reputation across all modules
- **Network Visualization**: Trust graph explorer

---

## Communication Protocol

### FFI Contract (C ABI)
```c
int  hy_init(const char* config_json);              // Initialize engine
int  hy_send_json(const char* json);                // Send request
int  hy_set_event_callback(void (*cb)(const char*)); // Register callback
const char* hy_poll_event_json(void);               // Legacy polling
void hy_free_string(const char* ptr);               // Free strings
int  hy_shutdown(void);                              // Shutdown
```

### Message Bus (JSON over FFI)
```
Flutter --EngineRequest--> Backend
Backend --EngineEvent--> Flutter (via callback)
```

See `frontend/BACKEND_API.md` for complete API specification.

---

## Data Models

### Core Entities
- **Post**: Content with WoT score, author, engagement metrics
- **Profile**: Public key, nickname, avatar, WoT score
- **WikiVersion**: Author-specific article versions (subjective consensus)
- **ContextNote**: Layered annotations on posts
- **TrustCompassResult**: Multi-axis reputation evaluation

### Database Schema
SQLite with WAL mode. Key tables:
- `posts`, `comments`, `reactions`
- `wiki_articles`, `wiki_versions`
- `users`, `trust_graph`
- `relays`, `network_peers`

---

## Development Status

### Recent Changes (from git history)
- Race condition fixes in async handlers
- NIP-10 tag implementation for Nostr events
- Database schema improvements
- New trust evaluation widgets (compass grid, radar charts)
- Context aggregation system

### Current State
- **Frontend**: Active development with modular architecture
- **Backend**: Working FFI binary (`hyfae_ffi`) compiled and linked
- **Database**: Local SQLite instance (`hyfae.db`)
- **Tests**: Unit tests present in most backend packages

---

## Running the Project

### Build Backend
```bash
cd backend
make build  # or go build -buildmode=c-shared ./cmd/hyfae_ffi
```

### Run Frontend
```bash
cd frontend
flutter pub get
flutter run
```

### Requirements
- Go 1.25+
- Flutter SDK 3.9+
- Dart 3.9+
- Platform-specific build tools (for native binary)

---

## Dependencies

### Backend (Go)
- `github.com/nbd-wtf/go-nostr` - Nostr protocol implementation
- `modernc.org/sqlite` - Pure-Go SQLite driver
- `github.com/decred/dcrd/dcrec/secp256k1` - Cryptography
- `bip32/bip39` - Mnemonic generation

### Frontend (Flutter)
- `flutter_riverpod` - State management
- `shared_preferences` - Local storage
- `ffi` - Foreign function interface
- `timeago` - Relative time formatting

---

## Notes

- This appears to be a diploma thesis project (Skola Vysoka muni = Masaryk University)
- The "mycology networks" inspiration suggests fungal/mycelium-inspired information propagation
- Dual-key system (Nostr + Yggdrasil) provides both mainstream compatibility and alternative network routing
- The trust compass/reputation radar suggest research into alternative moderation/reputation systems
