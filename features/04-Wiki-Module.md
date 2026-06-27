# Wiki Module

Federated wiki with version control, multi-author editing, and consensus negotiation.

## Status Summary

| Feature | Status | Notes |
|---------|--------|-------|
| Article Listing | ❌ Missing | Stub returns empty |
| Search | ❌ Missing | Stub returns empty |
| Version Control | ❌ Missing | Stub returns empty |
| Multi-Author Editing | ❌ Missing | Not implemented |
| Version Acceptance | ❌ Missing | Consensus mechanism |
| Context Attachment | ❌ Missing | Link wiki to posts |

---

## Current State

**Location:** `backend/pkg/wiki/wiki.go`

All operations are stubs returning empty/default values:

```go
func (s *Service) articlesTrending(payload json.RawMessage) (json.RawMessage, error) {
    return json.Marshal(map[string]interface{}{"items": []interface{}{}})
}

func (s *Service) articleEdit(payload json.RawMessage) (json.RawMessage, error) {
    return nil, nil  // No-op
}
```

### Operations Defined
- `articles.trending` - Trending articles
- `articles.search` - Search articles
- `article.edit` - Create/edit article
- `get_wiki_versions` - Get version history
- `accept_wiki_version` - Accept specific version
- `create_wiki_from_post` - Convert post to wiki
- `attach_wiki_context` - Attach wiki to post

---

## Needed Implementation

### 1. Article Storage

**Database Schema Needed:**
```sql
CREATE TABLE wiki_articles (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    slug TEXT UNIQUE NOT NULL,
    created_at INTEGER,
    updated_at INTEGER
);

CREATE TABLE wiki_versions (
    id TEXT PRIMARY KEY,
    article_id TEXT REFERENCES wiki_articles(id),
    author_pub TEXT NOT NULL,
    content TEXT NOT NULL,
    summary TEXT,
    created_at INTEGER,
    is_accepted BOOLEAN DEFAULT FALSE
);
```

### 2. Article Edit Flow

```
1. User fetches current versions (get_wiki_versions)
2. User edits content locally
3. User submits edit (article.edit)
4. Backend creates new version record
5. Frontend shows pending status
6. Other users see multiple versions
7. Users can accept/reject versions
```

### 3. Version Acceptance

```go
{
  "operation": "accept_wiki_version",
  "payload": {
    "articleId": "abc123",
    "versionId": "xyz789",
    "reason": "Most accurate representation"
  }
}
```

### 4. Context Attachment

Link wiki articles to posts for contextual annotations:

```go
{
  "operation": "attach_wiki_context",
  "payload": {
    "postId": "post123",
    "articleId": "wiki456",
    "section": "#evidence"  // Optional section link
  }
}
```

---

## Frontend Components

**Location:** `frontend/lib/modules/wiki/`

### Implemented UI (needs backend hooks)
- `wiki_home_screen.dart` - Browse trending/search
- `wiki_article_screen.dart` - View article
- `wiki_edit_screen.dart` - Edit/create article
- `wiki_revision_screen.dart` - Version history
- `wiki_page_screen.dart` - Full article view
- `WikiAlternateVersionsSheet` - Version selection
- `WotBadge` - WoT-weighted version display

### Links
- [[Wiki Block Model]] - Content structure
- [[Wiki Paragraph Block]] - Rich text
- [[WOT Badge]] - Trust integration

---

## Design Decisions Needed

1. **Consensus Algorithm**
   - Simple majority?
   - WoT-weighted voting?
   - Time-decay acceptance?

2. **Conflict Resolution**
   - Automatic merge?
   - Manual arbitration?
   - Fork-and-choose?

3. **Content Format**
   - Markdown only?
   - Custom wiki syntax?
   - Structured blocks (see [[Wiki Block]])?

---

## Next Steps

1. Design database schema
2. Implement article CRUD
3. Build version tracking
4. Add consensus mechanism
5. Integrate with context notes

---

Related: [[Distributed Reporting]], [[Context Notes]], [[Reddit Module]]
