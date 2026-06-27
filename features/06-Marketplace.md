# Marketplace Modules

Bazaar (neighborly sharing) and Market (decentralized commerce).

## Status Summary

| Feature | Status | Notes |
|---------|--------|-------|
| Bazaar Item Listing | 🚧 Partial | Dummy data returned |
| Bazaar Item Creation | 🚧 Partial | Stub implementation |
| Market Orders | ❌ Missing | Minimal stub only |
| Trust-Based Filtering | ❌ Missing | WoT integration needed |

---

## Bazaar Module

**Location:** `backend/pkg/bazaar/bazaar.go`

### Current State

Dummy implementations return hardcoded data:

```go
func (s *Service) listItems(payload json.RawMessage) (json.RawMessage, error) {
    return json.Marshal(map[string]interface{}{
        "items": []map[string]interface{}{
            {"id": "1", "title": "Power Drill", "type": "available", ...},
            {"id": "2", "title": "Garden Hose", "type": "needed", ...},
        },
    })
}
```

### Needed Implementation

#### Database Schema
```sql
CREATE TABLE bazaar_items (
    id TEXT PRIMARY KEY,
    owner_pub TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT,
    item_type TEXT,         -- 'available' | 'needed'
    category TEXT,
    price REAL,             -- 0 for borrowing
    currency TEXT,
    location TEXT,
    expires_at INTEGER,
    created_at INTEGER,
    status TEXT DEFAULT 'active'  -- active/filled/expired
);
```

#### Operations Needed
- `items.list` - List nearby items (filter by type/category)
- `items.create` - Create new listing
- `items.update` - Update existing listing
- `items.delete` - Deactivate listing
- `items.request` - Request to borrow/buy
- `items.complete` - Mark as fulfilled

### Links
- [[Bazaar Home Screen]] - Browse items
- [[Bazaar Module]] - Frontend registration

---

## Market Module

**Location:** `backend/pkg/market/market.go`

### Current State

Single stub operation:

```go
func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
    switch operation {
    case "order.complete":
        return s.orderComplete(payload)
    }
    return nil, fmt.Errorf("unknown market operation: %s", operation)
}

func (s *Service) orderComplete(payload json.RawMessage) (json.RawMessage, error) {
    return nil, nil  // No-op
}
```

### Needed Implementation

#### Database Schema
```sql
CREATE TABLE market_listings (
    id TEXT PRIMARY KEY,
    seller_pub TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT,
    price REAL NOT NULL,
    currency TEXT DEFAULT 'sat',  -- satoshis or fiat
    category TEXT,
    shipping_available BOOLEAN,
    created_at INTEGER,
    status TEXT DEFAULT 'active'
);

CREATE TABLE market_orders (
    id TEXT PRIMARY KEY,
    listing_id TEXT REFERENCES market_listings(id),
    buyer_pub TEXT NOT NULL,
    seller_pub TEXT NOT NULL,
    amount REAL NOT NULL,
    status TEXT DEFAULT 'pending',  -- pending/accepted/rejected/completed/disputed
    created_at INTEGER,
    completed_at INTEGER
);
```

#### Operations Needed
- `listings.create` - Create product listing
- `listings.get` - Fetch listing details
- `orders.create` - Place order
- `orders.complete` - Confirm completion (escrow release)
- `orders.dispute` - Open dispute
- `reviews.add` - Leave feedback

### Links
- [[Market Home Screen]] - Browse listings
- [[Market Order Screen]] - Checkout flow
- [[Market Seller Screen]] - Vendor dashboard

---

## Trust Integration

### Needed Features

1. **WoT-Based Trust Scores**
   - Show seller trust rating
   - Filter by minimum trust threshold
   - Weight reviews by reviewer WoT

2. **Escrow System**
   - Multi-sig escrow for high-value trades
   - Dispute resolution workflow
   - Automatic release after timeout

3. **Reputation System**
   - Transaction history
   - Review aggregation
   - Trust score updates based on successful trades

### Links
- [[Web of Trust Filtering]] - Trust thresholds
- [[Trust Evaluation]] - Score computation
- [[Reputation Radar]] - Visual metrics

---

## Design Decisions Needed

1. **Payment Method**
   - Lightning Network (sats)?
   - Traditional payment links?
   - Cash on pickup only?

2. **Escrow Requirement**
   - Always use escrow?
   - Optional for trusted users?
   - Threshold-based (amount > X)?

3. **Dispute Resolution**
   - Random arbitrator selection?
   - WoT-weighted voting?
   - Professional arbitrators?

---

## Next Steps

1. Implement Bazaar CRUD operations
2. Build Market listing system
3. Add order management
4. Integrate WoT filtering
5. Design escrow flow (if needed)

---

Related: [[Twitter Module]], [[Reddit Module]], [[WoT Scoring]]
