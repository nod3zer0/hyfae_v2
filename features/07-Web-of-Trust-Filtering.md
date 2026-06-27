# Web of Trust Filtering

Tag-based trust evaluation and content filtering system.

## Status Summary

| Feature | Status | Notes |
|---------|--------|-------|
| Trust Evaluation API | ✅ Complete | Per-tag weight storage |
| WoT Score Calculation | ✅ Complete | Recursive tag hierarchy |
| Bulk Score Fetching | ✅ Complete | Feed optimization |
| Tag Hierarchy Fallback | ✅ Complete | Parent tag inheritance |
| Trust Compass UI | 🚧 Partial | Evaluation interface |
| Tag-Based Filtering | ❌ Missing | Feed filtering logic |
| WoT History View | 🚧 Partial | User evaluations display |

---

## ✅ Core Trust System

**Location:** `backend/pkg/network/network.go` (lines 368-680)

### Implemented Operations

#### Trust Evaluation
```go
{
  "operation": "trust.evaluate",
  "payload": {
    "subjectPub": "npub1...",
    "tag": "tech/programming/dart",
    "weight": 0.8,      // 0.0 - 1.0
    "source": "manual",  // or "compass"
    "note": "Great contributor"
  }
}
```

#### Trust Retrieval
- `trust.get` - Single author+tag score
- `trust.get_all` - All scores for author
- `trust.bulk_get` - Multiple evaluations (feed optimization)
- `trust.get_profile` - Full trust profile with breakdown
- `trust.get_my_evaluations` - User's own ratings

### Links
- [[Trust Evaluation Provider]] - Frontend state
- [[WoT Rating Model]] - Data structure

---

## ✅ WoT Score Algorithm

**Location:** `backend/pkg/network/network.go` (lines 556-603)

### Tag Hierarchy Fallback

```go
func calculateWoTScoreRecursive(ctx, subjectPub, tag string) float64 {
    // Try exact match
    if eval := getTrustEvaluation(subjectPub, tag); eval != nil {
        return eval.Weight
    }
    // Fallback to parent: "tech/programming/dart" → "tech/programming" → "tech" → ""
    return calculateWoTScoreRecursive(ctx, subjectPub, getParentTag(tag))
}
```

### Overall WoT Calculation

```go
func CalculateOverallWoT(ctx, authorPub string) float64 {
    evals := getAllEvaluations(authorPub)
    if len(evals) == 0 {
        return 2.5  // Neutral default (0-5 scale)
    }
    sum := Σ(eval.Weight for eval in evals)
    return (sum / len(evals)) * 5.0
}
```

### Links
- [[WoT Score Badge]] - Display widget
- [[Accuracy Slider]] - Input control

---

## 🚧 Trust Compass

**Location:** `frontend/lib/shared/widgets/trust_compass_sheet.dart`

### Current State

Multi-dimensional trust evaluation UI:
- X-axis: Technical vs Creative
- Y-axis: Reliable vs Experimental
- Quadrant-based assessment

### Needed Backend Support
- POST `/wot/evaluate` with multi-axis result
- Store quadrant weights separately
- Compute composite scores

### Links
- [[Trust Compass Sheet]] - Full-screen UI
- [[Compass Grid]] - Visual selector
- [[Reputation Radar Chart]] - Multi-axis display

---

## 🚧 WoT History

**Location:** `frontend/lib/modules/wot_history/wot_history_screen.dart`

### Current State

Displays user's trust evaluations:
- List of evaluated subjects
- Tag breakdown per subject
- Score history over time

### Needed Backend Support
- Enhanced `trust.get_my_evaluations` with post context
- Filter by tag/date/score range
- Export/import evaluations

### Links
- [[WOT History Screen]] - Full view
- [[Profile Screen]] - Individual evaluation UI

---

## ❌ Tag-Based Content Filtering

**Location:** TBD

### Needed Implementation

#### Filter Operations
```go
{
  "operation": "feed.filter",
  "payload": {
    "tags": ["tech/programming", "art/digital"],
    "minWoT": 3.0,       // Minimum WoT score
    "includeExtended": true  // Include friends-of-friends
  }
}
```

#### Filtering Logic
1. Fetch posts matching tag criteria
2. Calculate WoT score per post (based on author + tags)
3. Filter out posts below minWoT threshold
4. Optionally extend to extended network

### Database Indexing
```sql
CREATE INDEX idx_posts_tags ON posts(author_pub, created_at);
CREATE INDEX idx_trust_evaluations ON trust_evaluations(subject_pub, tag);
```

### Links
- [[Topic Autocomplete]] - Tag selection
- [[Feed Filtering]] - UI integration

---

## ❌ Distributed Reporting (Community Notes)

**Location:** TBD

### Needed Implementation

#### Reporting Workflow
1. User adds context note to post
2. Note enters pending state
3. Trusted users evaluate helpfulness
4. Consensus algorithm determines visibility
5. Approved notes shown with WoT-weighted prominence

#### Scoring Algorithm
```
noteScore = Σ (evaluator.wotScore * helpfulness_rating)
visibility_threshold = base_threshold * network_distance_factor
```

### Links
- [[Context Note Model]] - Data structure
- [[Aggregated Context Box]] - Display
- [[Add Context Sheet]] - Creation UI

---

## Next Steps

1. **Tag Filtering** - Implement feed filtering API
2. **Distributed Reporting** - Build consensus algorithm
3. **Trust Compass Backend** - Multi-axis storage
4. **WoT Export/Import** - Portability feature

---

Related: [[Twitter Module]], [[Reddit Module]], [[Trust Service]], [[Network Provider]]
