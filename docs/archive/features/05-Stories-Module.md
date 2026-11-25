# Stories Module

Ephemeral 24-hour stories with reactions and replies.

## Status Summary

| Feature | Status | Notes |
|---------|--------|-------|
| Story Listing | 🚧 Partial | Stub returns empty |
| Story Reactions | ❌ Missing | Not implemented |
| Story Replies | ❌ Missing | Not implemented |
| Expiration Logic | ❌ Missing | 24h TTL |

---

## Current State

**Location:** `backend/pkg/stories/stories.go`

All operations are stubs:

```go
func (s *Service) list(payload json.RawMessage) (json.RawMessage, error) {
    return json.Marshal(map[string]interface{}{"items": []interface{}{}})
}

func (s *Service) react(payload json.RawMessage) (json.RawMessage, error) {
    return nil, nil  // No-op
}

func (s *Service) reply(payload json.RawMessage) (json.RawMessage, error) {
    return nil, nil  // No-op
}
```

---

## Needed Implementation

### 1. Story Storage

**Database Schema:**
```sql
CREATE TABLE stories (
    id TEXT PRIMARY KEY,
    author_pub TEXT NOT NULL,
    content TEXT NOT NULL,  -- Text or media URL
    media_type TEXT,        -- 'image', 'video', 'text'
    expires_at INTEGER NOT NULL,
    created_at INTEGER,
    FOREIGN KEY (author_pub) REFERENCES node(pubkey)
);

CREATE TABLE story_reactions (
    id TEXT PRIMARY KEY,
    story_id TEXT REFERENCES stories(id),
    reactor_pub TEXT NOT NULL,
    reaction_type TEXT,     -- emoji or text
    created_at INTEGER
);

CREATE TABLE story_replies (
    id TEXT PRIMARY KEY,
    story_id TEXT REFERENCES stories(id),
    reply_author TEXT NOT NULL,
    reply_content TEXT NOT NULL,
    created_at INTEGER
);
```

### 2. Operations

#### List Stories
```go
{
  "operation": "stories.list",
  "response": {
    "items": [
      {
        "id": "...",
        "author": {...},
        "content": "...",
        "createdAt": "...",
        "expiresAt": "...",
        "reactionCount": 5,
        "replyCount": 2
      }
    ]
  }
}
```

#### React to Story
```go
{
  "operation": "story.react",
  "payload": {
    "storyId": "...",
    "reaction": "🔥"  // or text reaction
  }
}
```

#### Reply to Story
```go
{
  "operation": "story.reply",
  "payload": {
    "storyId": "...",
    "content": "My response..."
  }
}
```

### 3. Expiration Logic

- Stories expire 24 hours after creation
- Auto-cleanup job or lazy deletion
- Frontend should filter expired stories
- Consider Nostr event expiration tag (NIP-?)

---

## Frontend Components

**Location:** `frontend/lib/modules/stories/`

### Implemented UI
- `stories_bar_widget.dart` - Top bar story indicators
- `stories_bar_provider.dart` - State management
- `story_view_screen.dart` - Full-screen story view
- `story_compose_screen.dart` - Create story
- `stories_module.dart` - Module registration

### Links
- [[Story Compose Screen]] - Creation UI
- [[Stories Bar]] - Display component

---

## Design Decisions Needed

1. **Media Storage**
   - Store images on IPFS?
   - Use Nostr media relays?
   - Local-only stories?

2. **Reaction Types**
   - Emoji only?
   - Text reactions like Twitter?
   - WoT-weighted reactions?

3. **Reply Visibility**
   - Public replies (like threads)?
   - Private DM replies?
   - Both?

---

## Next Steps

1. Implement database schema
2. Add story CRUD operations
3. Build expiration cleanup
4. Connect to frontend providers

---

Related: [[Twitter Module]], [[DM System]], [[Media Handling]]
