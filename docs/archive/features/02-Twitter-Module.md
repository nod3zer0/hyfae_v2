# Twitter Module

Microblog functionality with Nostr events, WoT scoring, and engagement tracking.

## Status Summary

| Feature | Status | Notes |
|---------|--------|-------|
| Feed Retrieval | ✅ Complete | Global, friends-only, by-author |
| Post Creation | ✅ Complete | Kind 1 events with hashtags |
| Replies | ✅ Complete | NIP-10 root/reply markers |
| Likes/Reactions | ✅ Complete | Kind 7 (NIP-25) |
| Reposts | ✅ Complete | Kind 6 (NIP-18) |
| WoT Scoring | ✅ Complete | Tag-based trust scores |
| Context Notes | ✅ Complete | Community-style annotations |
| Engagement Counts | ✅ Complete | Real DB aggregations |

---

## ✅ Feed Operations

**Location:** `backend/pkg/twitter/twitter.go` (lines 82-256)

### Implemented
- `feed.get` - Global feed (last 40 posts)
- `feed.friends` - Friends-only feed
- `feed.by_author` - Author profile feed
- Automatic tag extraction from content
- WoT score calculation per post
- Real engagement counts (likes/replies/reposts)

### Tag Extraction
```dart
// Extracts hashtags, lowercases for Nostr compatibility
"Hello #dart #Programming" → ["dart", "programming"]
```

### Links
- [[WoT Scoring]] - Trust integration
- [[Twitter Feed Provider]] - Frontend state

---

## ✅ Post Creation

**Location:** `backend/pkg/twitter/twitter.go` (lines 345-396)

### Implemented
- `post.create` - Publish Kind 1 event
- Optional hashtag tags (stored as NIP-23 't' tags)
- Automatic relay broadcasting
- Local SQLite persistence
- Event signing with user key

### NIP Compliance
- NIP-01: Basic event structure
- NIP-23: Long-form content tags

### Links
- [[Twitter Compose Screen]] - UI
- [[Relay Pool]] - Broadcasting

---

## ✅ Replies (NIP-10)

**Location:** `backend/pkg/twitter/twitter.go` (lines 398-460)

### Implemented
- `post.reply` - Reply with NIP-10 markers
- Root marker (`rel="root"`)
- Reply marker (`rel="reply"`)
- Reply relationship tracking in DB
- Thread retrieval via `post.get_replies`

### NIP-10 Tags
```go
Tags: nostr.Tags{
    {"e", req.PostID, "", "root"},
    {"e", req.PostID, "", "reply"},
}
```

### Links
- [[Post Replies]] - Thread view
- [[NIP-10 Implementation]] - Spec details

---

## ✅ Reactions & Reposts

**Location:** `backend/pkg/twitter/twitter.go` (lines 462-532)

### Implemented
- `post.like` - Kind 7 reaction (NIP-25)
  - Content "+" = like, "-" = dislike
  - Emoji support
- `post.repost` - Kind 6 repost (NIP-18)
  - Empty content, e-tag reference

### NIP Compliance
- NIP-18: Reposts
- NIP-25: Reactions

### Links
- [[Engagement Counts]] - DB aggregation
- [[NIP-18]], [[NIP-25]] - Specs

---

## ✅ WoT Scoring Integration

**Location:** `backend/pkg/twitter/twitter.go` + `backend/pkg/network/network.go`

### Implemented
- Per-post WoT score based on author's tags
- Average across multiple tags in post
- Fallback to overall WoT if no tags
- Hierarchical tag scoring (parent fallback)
- Bulk scoring for feed rendering

### Algorithm
```go
// For each tag in post content:
score += trustSvc.CalculateWoTScore(ctx, authorPub, tag)
wotScore = totalScore / numTags
```

### Links
- [[Web of Trust Filtering]] - Tag filtering
- [[Trust Evaluation]] - Score computation

---

## ✅ Context Notes (Community Notes)

**Location:** `backend/pkg/twitter/twitter.go` (lines 668-707)

### Implemented
- `post.context` - Add context annotation
- X/Y coordinates for positioning
- Local storage for consensus building
- Emergency flag support

### Missing
- Distributed consensus algorithm
- Voting/ranking system
- Multi-author aggregation

### Links
- [[Distributed Reporting]] - Consensus system (TODO)
- [[Context List Widget]] - Display

---

## 📋 Advanced Features (Missing)

### Trending Topics
- Hashtag frequency analysis
- Time-windowed trending calculation
- Geographic/spatial clustering

### Post Search
- Full-text search over content
- Tag-based filtering
- Author filtering

### Thread Views
- Complete thread reconstruction
- Nested reply rendering
- Thread depth limiting

---

## Next Steps

1. **Distributed Reporting** - See [[Distributed Reporting]]
2. **Trending Algorithm** - Implement hashtag analytics
3. **Thread Optimization** - Reduce DB queries for deep threads

---

Related: [[Reddit Module]], [[Stories Module]], [[Feed Cards]]
