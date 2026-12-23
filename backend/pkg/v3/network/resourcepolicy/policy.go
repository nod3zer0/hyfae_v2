// Package resourcepolicy is the device-level spend policy: how much of
// this device a node may use for background networking, evaluated from
// the condition the host reports (network metered, battery, charging)
// and a user-set daily cap.
//
// The design's axis is a condition → posture mapping, not a boolean.
// Serving peers from already-held content is the last thing gated: it
// is nearly free, and it is what makes a node useful. Proactive
// fetching (the backfill sweep and its rotations) is the first thing
// gated: it is radio wakeups plus the full ingest pipeline per note.
// The live pump's standing subscriptions are never gated — push ingest
// is cheaper than polling, and stopping it does not save the device
// anything the pacing of its delivery doesn't already save.
//
// Pure core: Effective is a table over (Policy, Condition) and carries
// no I/O, so the whole policy is unit-testable without a device. The
// host supplies observations; the engine never guesses them.
package resourcepolicy

import "time"

// Posture is what the node is doing with its background spend right now.
type Posture int

const (
	// Full is today's shape: every spender at its budget.go cadence.
	Full Posture = iota
	// MaintenanceOff stops the proactive half (sweep, rotations,
	// healer probes) and leaves serving and the live pump running.
	// The "Serve only" choice in the settings UI.
	MaintenanceOff
	// Quiet stops the proactive half AND slows the background ingest
	// pacing (the sweep sink's note-admission limiter) — the posture
	// for a metered plan the user wants untouched, or a dying battery.
	// Serving and the live pump stay on.
	Quiet
)

// String names the posture for logs and diagnostics. The names are the
// settings UI's vocabulary; keep them in step with the screen.
func (p Posture) String() string {
	switch p {
	case MaintenanceOff:
		return "maintenance-off"
	case Quiet:
		return "quiet"
	default:
		return "full"
	}
}

// Condition is one observation of the device, as the host reports it.
// Unknown readings are zero-values and fall open (toward Full): a host
// that cannot report battery state must not silently silence a node —
// fail toward usefulness, and fail toward spend only when the user's
// own rule says so.
type Condition struct {
	// Metered reports the network's billing class: true on cellular
	// data plans, false on wifi/ethernet. False also when unknown —
	// an unreadable network is not evidence of a metered plan.
	Metered bool
	// Charging reports external power. True means the battery rule
	// never applies: charging devices get Full regardless of level.
	Charging bool
	// BatteryPct is 0-100, or -1 when unknown. -1 fails open: the
	// battery rule needs a reading to fire.
	BatteryPct int
	// Now is the evaluation instant; injectable for tests. Zero means
	// "now" at call time.
	Now time.Time
}

// Policy is the user's configuration. The zero value is the default
// posture: Full everywhere, no cap, serving on. Every field's zero is
// therefore "no restriction" — a policy nobody set restricts nobody.
type Policy struct {
	// MeteredPosture is the posture on a metered network when the
	// battery rule is not in force. Zero (Full) keeps the default.
	MeteredPosture Posture
	// UnmeteredPosture is the posture on an unmetered network (and
	// the fallback when metering is unknown). Zero (Full).
	UnmeteredPosture Posture
	// BatteryPosture is the posture when not charging and at or
	// below BatteryThresholdPct. Zero (Full) means the user set no
	// battery rule; a saver choice here is MaintenanceOff or Quiet.
	BatteryPosture Posture
	// BatteryThresholdPct is the level at or below which the battery
	// rule applies (not charging). Zero means no battery rule — even
	// with BatteryPosture set — because a zero threshold can never
	// be reached by a non-negative reading, which makes "0" an
	// explicit off rather than an accident.
	BatteryThresholdPct int
	// DailyCapBytes caps the metered day's wire spend. Zero = no cap.
	// Exceeding it forces MaintenanceOff until the local-midnight
	// reset, regardless of every other rule.
	DailyCapBytes int64
	// RelayCapacity limits admitted relay leases. Zero selects the platform's
	// conservative default; positive values are validated by the host.
	RelayCapacity int
	// ServeParticipation is the explicit serving switch (default
	// true). False declines the Fulfiller's discovery offers in every
	// posture — the one gate that outranks posture, because the user
	// asked the device to stop serving, not to spend less.
	ServeParticipation bool
}

// DefaultPolicy is the value a fresh install runs: full participation,
// no cap, serving on — byte-for-byte the pre-policy behavior.
func DefaultPolicy() Policy {
	return Policy{ServeParticipation: true}
}

// DailyCapExceeded reports whether the policy's cap binds at the given
// usage. A no-cap policy never binds.
func (p Policy) DailyCapExceeded(usedBytes int64) bool {
	return p.DailyCapBytes > 0 && usedBytes >= p.DailyCapBytes
}

// Effective evaluates the posture for one condition at the given metered
// day's usage. The precedence is fixed and ordered, so the table reads
// the same way it runs:
//
//  1. The daily cap, when exceeded — spend already spent binds hardest,
//     on every network class, charging or not.
//  2. The battery rule — a device at its threshold is the condition the
//     metered/unmetered split cannot see, and it applies on both
//     network classes (the user's rule is about the battery, not the
//     plan). Needs a reading (BatteryPct >= 0), a set rule (threshold
//     > 0 and a non-Full posture), and not charging.
//  3. The network-class posture — metered or unmetered, with unknown
//     metering reading as unmetered.
//
// Postures only ever step DOWN (Full → MaintenanceOff → Quiet) as
// conditions worsen; no rule ever widens another's restriction. That is
// structural here: each step returns the *narrower* of itself and the
// previous step's result via narrowerOf, so a user who sets
// UnmeteredPosture=Quiet cannot have the battery rule widen it to
// MaintenanceOff.
func Effective(p Policy, c Condition, usedBytes int64) Posture {
	posture := Full
	if p.DailyCapExceeded(usedBytes) {
		posture = MaintenanceOff
	}
	if batteryRuleApplies(p, c) {
		posture = narrowerOf(posture, p.BatteryPosture)
	}
	if c.Metered {
		posture = narrowerOf(posture, p.MeteredPosture)
	} else {
		posture = narrowerOf(posture, p.UnmeteredPosture)
	}
	return posture
}

// batteryRuleApplies reports whether the battery rule is armed for this
// condition: a set threshold, a set posture, a usable reading, and the
// device not on external power.
func batteryRuleApplies(p Policy, c Condition) bool {
	if p.BatteryThresholdPct <= 0 || p.BatteryPosture == Full || c.Charging {
		return false
	}
	return c.BatteryPct >= 0 && c.BatteryPct <= p.BatteryThresholdPct
}

// narrowerOf returns the more restrictive of two postures, in the
// fixed order Full > MaintenanceOff > Quiet.
func narrowerOf(a, b Posture) Posture {
	if b > a {
		return b
	}
	return a
}
