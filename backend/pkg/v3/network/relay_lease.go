package network

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
)

// RelayRole is the lifetime and admission class of a logical relay lease. Roles
// share ConnectionManager's physical sockets; they never own separate pools.
type RelayRole uint8

const (
	RoleHome RelayRole = iota
	RoleAttention
	RoleNotice
	RoleMaintenance
)

func (r RelayRole) String() string {
	switch r {
	case RoleHome:
		return "home"
	case RoleAttention:
		return "attention"
	case RoleNotice:
		return "notice"
	case RoleMaintenance:
		return "maintenance"
	default:
		return "unknown"
	}
}

const (
	homeAnchorTarget       = 2
	maintenanceQueryLimit  = 2
	leaseRecoverySuccesses = 8
	leaseFailureThreshold  = 3
)

// RelayCapacityError is an explicit coverage refusal, not an empty successful
// plan. Its text is safe to return through surfaceStand and diagnostics.
type RelayCapacityError struct {
	Role     RelayRole
	Active   int
	Limit    int
	Reserved int
	Reason   string
}

func (e *RelayCapacityError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("relay capacity: %s lease refused: %s", e.Role, e.Reason)
	}
	return fmt.Sprintf("relay capacity: %s lease refused: %d/%d relays active (%d reserved for home)", e.Role, e.Active, e.Limit, e.Reserved)
}

// RelayCapacityHealth makes a resource shortfall visible instead of allowing a
// smaller accepted set to masquerade as complete coverage.
type RelayCapacityHealth struct {
	Active           int            `json:"active"`
	Limit            int            `json:"limit"`
	ConfiguredLimit  int            `json:"configuredLimit"`
	HomeRelays       int            `json:"homeRelays"`
	ReservedForHome  int            `json:"reservedForHome"`
	MaintenanceReads int            `json:"maintenanceReads"`
	Reduced          bool           `json:"reduced"`
	LastDenied       string         `json:"lastDenied,omitempty"`
	Roles            map[string]int `json:"roles"`
}

type relayLeaseKind uint8

const (
	leaseHold relayLeaseKind = iota
	leaseSubscription
	leaseQuery
)

type relayLeaseHandle struct {
	id        uint64
	relayID   string
	role      RelayRole
	kind      relayLeaseKind
	cancel    func()
	cancelled bool
}

type relayLeaseState struct {
	handles   map[uint64]*relayLeaseHandle
	roles     [4]int
	queries   int
	requested int
}

type relayLeaseBook struct {
	mu       sync.Mutex
	nextID   uint64
	now      func() time.Time
	active   map[string]*relayLeaseState
	ceiling  int
	limit    int
	lastDeny string

	pressureStarted  time.Time
	pressureFailures int
	reduced          bool
	lastReduced      time.Time
	successes        int
	homeExpected     int
}

// expectHomes makes reservation real only when Home is actually
// configured. Day-zero reads must not be refused because of two
// hypothetical anchors they have not chosen yet.
func (b *relayLeaseBook) expectHomes(count int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.homeExpected = min(homeAnchorTarget, count)
}

func conservativeRelayLimit() int {
	switch runtime.GOOS {
	case "android", "ios":
		return 8
	default:
		return 24
	}
}

func newRelayLeaseBook() *relayLeaseBook {
	limit := conservativeRelayLimit()
	return &relayLeaseBook{now: time.Now, active: make(map[string]*relayLeaseState), ceiling: limit, limit: limit}
}

func (b *relayLeaseBook) setCeiling(limit int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if limit < 1 {
		limit = conservativeRelayLimit()
	}
	b.ceiling = limit
	b.limit = limit
	b.reduced = false
	b.successes = 0
	b.pressureFailures = 0
}

func (b *relayLeaseBook) reservedLocked() int {
	if b.homeExpected == 0 {
		return 0
	}
	home := 0
	for _, state := range b.active {
		if state.roles[RoleHome] > 0 {
			home++
		}
	}
	needed := b.homeExpected - home
	if needed < 0 {
		return 0
	}
	return needed
}

func (b *relayLeaseBook) usableLocked(role RelayRole) (int, int) {
	reserved := 0
	if role != RoleHome {
		reserved = b.reservedLocked()
	}
	limit := b.limit - reserved
	if limit < 0 {
		limit = 0
	}
	return limit, reserved
}

func (b *relayLeaseBook) denyLocked(role RelayRole, reason string) error {
	limit, reserved := b.usableLocked(role)
	err := &RelayCapacityError{Role: role, Active: len(b.active), Limit: limit, Reserved: reserved, Reason: reason}
	b.lastDeny = err.Error()
	return err
}

// acquire counts requested as well as accepted REQs against a NIP-11 cap. A
// higher-priority caller may preempt an idle Maintenance lease, but never an
// in-flight query or another role.
func (b *relayLeaseBook) acquire(role RelayRole, relayID string, kind relayLeaseKind, maxSubscriptions, liveSubscriptions int) (*RelayLease, error) {
	if relayID == "" {
		return nil, fmt.Errorf("relay lease: empty relay ID")
	}
	for {
		b.mu.Lock()
		state := b.active[relayID]
		newPhysical := state == nil
		limit, _ := b.usableLocked(role)
		var victims []func()
		if newPhysical && len(b.active) >= limit {
			victims = b.idleMaintenanceVictimsLocked(role)
			if len(victims) == 0 {
				err := b.denyLocked(role, "resource ceiling reached; required coverage is degraded")
				b.mu.Unlock()
				return nil, err
			}
		}
		if kind == leaseQuery && role == RoleMaintenance {
			reads := 0
			for _, candidate := range b.active {
				for _, handle := range candidate.handles {
					if handle.kind == leaseQuery && handle.role == RoleMaintenance {
						reads++
					}
				}
			}
			if reads >= maintenanceQueryLimit {
				err := b.denyLocked(role, "two maintenance reads already in flight")
				b.mu.Unlock()
				return nil, err
			}
		}
		if maxSubscriptions > 0 && kind != leaseHold && liveSubscriptions+b.requestedLocked(relayID) >= maxSubscriptions {
			err := b.denyLocked(role, fmt.Sprintf("relay %s NIP-11 maximum of %d requested/live subscriptions reached", relayID, maxSubscriptions))
			b.mu.Unlock()
			return nil, err
		}
		if len(victims) == 0 {
			if state == nil {
				state = &relayLeaseState{handles: make(map[uint64]*relayLeaseHandle)}
				b.active[relayID] = state
			}
			b.nextID++
			handle := &relayLeaseHandle{id: b.nextID, relayID: relayID, role: role, kind: kind}
			state.handles[handle.id] = handle
			if kind == leaseQuery {
				state.queries++
			} else {
				state.roles[role]++
			}
			if kind != leaseHold {
				state.requested++
			}
			b.mu.Unlock()
			return &RelayLease{book: b, handle: handle}, nil
		}
		b.mu.Unlock()
		for _, cancel := range victims {
			cancel()
		}
	}
}

func (b *relayLeaseBook) requestedLocked(relayID string) int {
	if state := b.active[relayID]; state != nil {
		return state.requested
	}
	return 0
}

func (b *relayLeaseBook) idleMaintenanceVictimsLocked(requester RelayRole) []func() {
	if requester == RoleMaintenance {
		return nil
	}
	var victims []func()
	for _, state := range b.active {
		if state.roles[RoleMaintenance] == 0 || state.queries > 0 || len(state.handles) == 0 {
			continue
		}
		occupiedByHigherRole := false
		for role, count := range state.roles {
			if RelayRole(role) != RoleMaintenance && count > 0 {
				occupiedByHigherRole = true
				break
			}
		}
		if occupiedByHigherRole {
			continue
		}
		var cancels []func()
		for _, handle := range state.handles {
			if handle.cancel == nil {
				cancels = nil // handshake or active work is protected
				break
			}
			cancels = append(cancels, handle.cancel)
		}
		victims = append(victims, cancels...)
	}
	return victims
}

func (b *relayLeaseBook) setCancel(handle *relayLeaseHandle, cancel func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if state := b.active[handle.relayID]; state != nil {
		if current := state.handles[handle.id]; current != nil {
			current.cancel = cancel
		}
	}
}

func (b *relayLeaseBook) release(handle *relayLeaseHandle) {
	b.mu.Lock()
	defer b.mu.Unlock()
	state := b.active[handle.relayID]
	if state == nil || state.handles[handle.id] == nil {
		return
	}
	delete(state.handles, handle.id)
	if handle.kind == leaseQuery {
		state.queries--
	} else {
		state.roles[handle.role]--
	}
	if handle.kind != leaseHold {
		state.requested--
	}
	if len(state.handles) == 0 {
		delete(b.active, handle.relayID)
	}
}

func (b *relayLeaseBook) protected(relayID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.active[relayID] != nil
}

func (b *relayLeaseBook) health() RelayCapacityHealth {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, reserved := b.usableLocked(RoleAttention)
	out := RelayCapacityHealth{Active: len(b.active), Limit: b.limit, ConfiguredLimit: b.ceiling, ReservedForHome: reserved, Reduced: b.reduced, LastDenied: b.lastDeny, Roles: make(map[string]int, 4)}
	for _, state := range b.active {
		for role, count := range state.roles {
			if count > 0 {
				out.Roles[RelayRole(role).String()]++
			}
		}
		if state.roles[RoleHome] > 0 {
			out.HomeRelays++
		}
		for _, handle := range state.handles {
			if handle.kind == leaseQuery && handle.role == RoleMaintenance {
				out.MaintenanceReads++
			}
		}
	}
	return out
}

// recordOutcome adapts only to sustained resource pressure. One success never
// restores capacity; recovery is one step after a quiet, successful series.
func (b *relayLeaseBook) recordOutcome(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if err == nil {
		b.pressureFailures = 0
		b.pressureStarted = time.Time{}
		b.successes++
		if b.reduced && b.successes >= leaseRecoverySuccesses && now.Sub(b.lastReduced) >= 5*time.Minute && b.limit < b.ceiling {
			b.limit++
			b.successes = 0
			if b.limit == b.ceiling {
				b.reduced = false
			}
		}
		return
	}
	b.successes = 0
	if !isResourcePressure(err) {
		return
	}
	if b.pressureFailures == 0 {
		b.pressureStarted = now
	}
	b.pressureFailures++
	minimum := 2
	if b.ceiling < minimum {
		minimum = b.ceiling
	}
	if b.pressureFailures >= leaseFailureThreshold && now.Sub(b.pressureStarted) >= 10*time.Second && now.Sub(b.lastReduced) >= 30*time.Second && b.limit > minimum {
		b.limit = max(minimum, b.limit*3/4)
		b.lastReduced = now
		b.reduced = true
		b.successes = 0
		b.pressureFailures = 0
		b.pressureStarted = time.Time{}
	}
}

func isResourcePressure(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	for _, fragment := range []string{"too many open files", "too many files", "no buffer space", "cannot allocate memory", "resource temporarily unavailable", "out of memory", "file descriptor"} {
		if strings.Contains(text, fragment) {
			return true
		}
	}
	return false
}

// RelayLease releases exactly one role/query reference. Its zero value is safe.
type RelayLease struct {
	book   *relayLeaseBook
	handle *relayLeaseHandle
}

func (l *RelayLease) Release() {
	if l == nil || l.book == nil || l.handle == nil {
		return
	}
	l.book.release(l.handle)
}
