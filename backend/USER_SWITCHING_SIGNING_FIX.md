# User Switching Signing Fix

## Problem

When switching users in the TUI or CLI, posting would fail with:

```
Error creating post: sign failed: Sign called with invalid secret key 
'nsec13rp2wfkrp2ptscma99au9x8wws4y04qv3u5dynd7znr3dxcnrnksu5crxj': 
encoding/hex: invalid byte: U+006E 'n'
```

## Root Cause

**Data Format Mismatch Between Storage and Usage**

1. **Identity Service** generates keys and:
   - Stores `privHex` (hex format) in database as `EncryptedNostrPriv`
   - Returns `nsec` (bech32 format) in JSON response as `nostrPriv`

2. **TestUser Struct** captured only the nsec format:
   ```go
   NostrPriv: result.NostrPriv  // nsec format from JSON
   ```

3. **SwitchActiveUser** wrote nsec to database expecting hex:
   ```go
   EncryptedNostrPriv: user.NostrPriv,  // ❌ nsec, but DB needs hex
   ```

4. **Signing Functions** expected hex format:
   ```go
   // nip01.Sign() expects hex private key
   // nsec starts with 'n' → hex decoder fails on 'n'
   ```

## Solution

Store **both formats** in TestUser:

```go
type TestUser struct {
    NostrPriv    string  // nsec format (bech32) for display
    NostrPrivHex string  // hex format for database/signing
}
```

### Changes Made

**File**: `pkg/testbench/users/manager.go`

1. **Added NostrPrivHex field to TestUser**:
   ```go
   type TestUser struct {
       Nickname     string
       NostrPub     string
       Npub         string
       NostrPriv    string        // nsec format
       NostrPrivHex string        // ← NEW: hex format
       Archetype    UserArchetype
       CreatedAt    time.Time
   }
   ```

2. **Capture hex private key during user creation**:
   ```go
   testUser := &TestUser{
       NostrPriv:    result.NostrPriv,        // nsec from JSON
       NostrPrivHex: user.EncryptedNostrPriv, // ← hex from DB
   }
   ```

3. **Use hex format when switching users**:
   ```go
   err = m.db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
       EncryptedNostrPriv: user.NostrPrivHex, // ← Use hex, not nsec
   })
   ```

## Key Formats Explained

### Hex Format (Database/Signing)
```
Example: 8c7e1c4b2a9f3e5d6a8b9c7e1c4b2a9f3e5d6a8b9c7e1c4b2a9f3e5d6a8b9c7e
Length: 64 characters
Charset: 0-9, a-f
Used by: Database storage, cryptographic signing
```

### Bech32 Format (Display/Nostr Protocol)
```
Example: nsec13rp2wfkrp2ptscma99au9x8wws4y04qv3u5dynd7znr3dxcnrnks...
Prefix: nsec1 (private key) or npub1 (public key)
Charset: a-z, 0-9 (no uppercase, no mixed case)
Used by: User display, Nostr client interop, copy/paste
```

### Why Both Are Needed

- **Hex**: Required by signing functions (`nip01.Sign()`)
- **Bech32**: Standard Nostr format for keys, human-friendly
- **Database**: Stores hex for performance (no conversion on every sign)
- **Display**: Shows bech32 for user familiarity

## Testing

```bash
# Create users
testbench user create alice --archetype=trusted
testbench user create bob --archetype=regular

# Post as alice (active user after creation)
testbench action post --user=alice --content="Alice's post"
# ✅ Works - alice is active, hex key in DB

# Switch to bob and post
testbench action post --user=bob --content="Bob's post"
# ✅ Works - bob's hex key correctly written to DB

# Switch back to alice
testbench action post --user=alice --content="Alice again"
# ✅ Works - alice's hex key correctly restored

# Verify posts from different authors
testbench inspect feed --user=alice
# Shows both posts from different users
```

## Impact

### Before Fix
- ❌ First user (created) could post
- ❌ Switching users broke signing
- ❌ Only one user effectively usable
- ❌ TUI unusable for multi-user testing

### After Fix
- ✅ All users can post
- ✅ User switching works correctly
- ✅ Multiple users fully functional
- ✅ TUI works for realistic testing scenarios

## Persistence

The fix is **automatically persisted** via the existing user persistence mechanism:

```go
func (m *Manager) saveUserToDB(user *TestUser) error {
    userJSON, _ := json.Marshal(user)  // Includes NostrPrivHex
    m.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
        Key: fmt.Sprintf("testbench_user_%s", user.Nickname),
        Value: string(userJSON),  // Both nsec and hex saved
    })
}
```

Users loaded from database will have both formats available.

## Related Components

This fix affects:

1. **User Creation** (`CreateUser`) - Captures both formats
2. **User Switching** (`SwitchActiveUser`) - Uses hex format
3. **User Persistence** (`saveUserToDB`) - Stores both formats
4. **TUI User Actions** - Now works correctly
5. **CLI Actions** - User switching now reliable

## Summary

**Problem**: nsec format (bech32) used where hex expected → signing fails  
**Solution**: Store both formats, use hex for database/signing  
**Result**: ✅ User switching works, all users can post  
**Files Changed**: `pkg/testbench/users/manager.go` (3 lines)  
**Effort**: 10 minutes  

User switching is now fully functional for multi-user testing!
