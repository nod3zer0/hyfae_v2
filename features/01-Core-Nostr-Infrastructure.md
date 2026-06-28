# Core Nostr Infrastructure

Foundation layer: identity generation, relay management, peer networking, and direct messaging.

## Status Summary

| Component | Status | Notes |
|-----------|--------|-------|
| Identity Generation | ✅ Complete | Dual-key (Nostr + Yggdrasil) via BIP39/BIP32 |
| Relay Management | ✅ Complete | CRUD operations, pool management |
| Friend System | ✅ Complete | NIP-02 contact list events |
| Direct Messaging | ✅ Complete | NIP-04 encrypted DMs |
| Network Graph | ✅ Complete | Node/edge visualization |

---

## ✅ Identity Management

**Location:** `backend/pkg/identity/identity.go`

### Implemented
- Mnemonic generation (256-bit entropy, BIP39)
- Dual-key derivation:
  - Nostr key (secp256k1, BIP44 m/44'/1237'/0'/0/0)
  - Yggdrasil key (Ed25519, SLIP-0010)
- Automatic user registration in database
- nsec/npub encoding (NIP-19)

### API
```json
{
  "operation": "generate",
  "response": {
    "mnemonic": "...",
    "nostrNpub": "npub1...",
    "nostrPriv": "nsec1...",
    "yggPubKey": "..."
  }
}
```

### Links
- [[Identity Provider]] - Frontend integration
- [[Database Schema]] - User storage

---

## ✅ Relay Management

**Location:** `backend/pkg/relay/relay.go`, `backend/pkg/relay/pool.go`

### Implemented
- Add/remove relays with URL validation
- Bootstrap default relay list
- Global pool for event publishing/subscribing
- Startup sync daemon
- Subscription merging for efficiency

### Operations
- `bootstrap` - Initialize with defaults
- `list` - Get configured relays
- `add` - Add custom relay
- `remove` - Remove relay

### Planned Upgrades
- **NIP-65:** Inbox/outbox relay metadata (prerequisite for [[09-Data-Routing-Sync-Architecture]])
- **NIP-77:** Negentropy-based efficient synchronization
- **Altruistic Routing:** WoT-based peer forwarding to reduce connection overhead

### Links
- [[09-Data-Routing-Sync-Architecture]] - Negentropy + gossip upgrade (planned)
- [[Rendezvous System]] - Ad-hoc relay selection (TODO)
- [[Relay Pool]] - Connection pooling implementation

---

## ✅ Friend System (Contact Lists)

**Location:** `backend/pkg/network/network.go` (lines 161-366)

### Implemented
- `add_friend` - Creates NIP-02 kind 3 contact list event
- `remove_friend` - Updates contact list on removal
- Automatic broadcast to all configured relays
- Database tracking of relationships
- Network graph visualization support

### API Example
```json
{
  "operation": "add_friend",
  "payload": {
    "npub": "npub1...",
    "activePriv": "nsec1..."
  }
}
```

### Links
- [[Network Graph]] - Visualization
- [[WoT Scoring]] - Trust calculations

---

## ✅ Direct Messaging

**Location:** `backend/pkg/chat/chat.go`

### Implemented
- NIP-04 encrypted messages (shared secret)
- Send/receive DMs
- Conversation listing
- Message history fetch from relays
- Background sync daemon
- Local SQLite storage

### Operations
- `list` - List conversations
- `get_messages` - Fetch chat history
- `send` - Send encrypted message

### Known Issues
- TODO: Better error handling for decryption failures
- TODO: Message status indicators (sent/read)

### Links
- [[DM Chat Screen]] - Frontend UI
- [[Twitter Module]] - Public posts vs private DMs

---

## 🚧 Network Graph

**Location:** `backend/pkg/network/network.go` (lines 52-159)

### Implemented
- Graph node/edge retrieval
- Friend classification (friend/relay/self)
- Dynamic relay edge attachment
- Trust score integration

### Missing
- Real-time graph updates when friends change
- Graph persistence between sessions
- Advanced filtering by trust level

### Links
- [[Network Provider]] - Frontend integration
- [[Trust Evaluation]] - WoT scores

---

## Next Steps

1. **Rendezvous System** - See [[Rendezvous System]]
2. **Content Request Protocol** - See [[Request System]]
3. **Distributed Reporting** - See [[Distributed Reporting]]

---

Related: [[Core Endpoints]], [[FFI Engine]], [[Database Queries]]
