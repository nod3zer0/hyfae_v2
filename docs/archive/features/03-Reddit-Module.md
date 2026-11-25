# Reddit Module

Community boards with voting, comments, and federated communities.

## Status Summary

| Feature | Status | Notes |
|---------|--------|-------|
| Community Listing | 🚧 Partial | Stub returns hardcoded list |
| Feed Retrieval | 🚧 Partial | Returns empty items |
| Post Creation | ❌ Missing | Not implemented |
| Voting | ❌ Missing | Not implemented |
| Comments | ❌ Missing | Not implemented |

---

## 🚧 Communities

**Location:** `backend/pkg/reddit/reddit.go` (lines 36-40)

### Current State
```go
func (s *Service) communitiesList(payload json.RawMessage) (json.RawMessage, error) {
    return json.Marshal(map[string]interface{}{
        "items": []string{"hyfae_dev"},
    })
}
```

### Needed
- Database-backed community storage
- Community creation API
- Member/join functionality
- Community metadata (description, icon, rules)

### Links
- [[Reddit Home Screen]] - Community browser
- [[Community Model]] - Data structure

---

## 🚧 Feed Operations

**Location:** `backend/pkg/reddit/reddit.go` (lines 42-51)

### Current State
Returns empty items array:
```go
return json.Marshal(map[string]interface{}{
    "community": pStruct.Community,
    "items":     []interface{}{},
})
```

### Needed
- Query posts by community
- Sort by hot/new/top/rising
- WoT scoring per post
- Engagement count aggregation

### Links
- [[Reddit Feed Screen]] - UI
- [[Post Model]] - Shared schema

---

## ❌ Post Creation

**Location:** TBD

### Needed
- `post.create` operation
- Title + content fields
- Community assignment
- Media attachments (images/links)
- Crossposting support

### Proposed API
```json
{
  "operation": "post.create",
  "payload": {
    "community": "hyfae_dev",
    "title": "My post title",
    "content": "Post body...",
    "kind": "text" // or "link", "image"
  }
}
```

### Links
- [[Reddit Compose Screen]] - Frontend
- [[Nostr Event Mapping]] - Storage format

---

## ❌ Voting System

**Location:** TBD

### Needed
- `post.vote` - Upvote/downvote
- Score calculation algorithm
- Anti-brigading measures
- WoT-weighted voting

### Proposed Algorithm
```
postScore = Σ (vote.weight * user.wotScore)
```

### Links
- [[WoT Scoring]] - Trust integration
- [[Trust Compass]] - Multi-axis voting

---

## ❌ Comments

**Location:** TBD

### Needed
- `post.comment` - Nested comments
- Thread depth limiting
- Comment sorting (best/new/top)
- Reply notifications

### Links
- [[Reddit Comment Widget]] - Display
- [[Thread Reconstruction]] - Algorithm

---

## Next Steps

1. **Database Schema** - Add communities table
2. **Post Storage** - Extend Nostr event mapping
3. **Voting Logic** - Implement WoT-weighted scoring

---

Related: [[Twitter Module]], [[Wiki Module]], [[Stories Module]]
