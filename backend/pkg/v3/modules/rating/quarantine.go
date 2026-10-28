package rating

import (
	"context"
	"log/slog"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// The vouching freeze (ADR 0041, docs/nips/compromise-and-migration.md).
//
// In a trust-ranked network the cheapest thing an attacker does with a stolen
// key is not spam, it is spending the victim's reputation: ratings,
// endorsements and trust shares issued under a good name make a fresh key look
// legitimate. Suppressing the victim's *posts* while leaving their vouching
// live defends the wrong thing, so the two places where somebody else's
// testimony becomes this node's trust — a friend's trust-share and a graph
// member's endorsement — ask moderation first whether this viewer holds a
// compromise alarm about the sender.
//
// Frozen, not zeroed. The evidence a key already earned stays in the engine
// and keeps scoring; only new accrual stops. That distinction is what lets an
// exonerated owner, or one who migrates to a successor others vouch for,
// resume where they stopped: destroying the history would hand the attack its
// worst version for free, under the victim's own alarm.

// quarantineChecker is moderation's exported predicate, resolved as a sibling
// seam the way post resolves rating's aliasQuerier and moderation resolves
// rating's trustSharer: asserted to a local interface so rating never imports
// moderation's package.
//
// It is optional by design. An engine booted without moderation has no
// quarantine to honour and the freeze is inert — which is the honest answer,
// rather than a local reimplementation of a verdict whose derivation (which
// label values count, whose signature is required) belongs to one module.
type quarantineChecker interface {
	Quarantined(ctx context.Context, pubkey string) (bool, error)
}

// resolveQuarantine looks the sibling up at Provision time, when sibling
// modules are reachable; a host that registers no moderation leaves the seam
// nil.
func resolveQuarantine(ctx module.Context) quarantineChecker {
	anyMod, err := ctx.Module("moderation")
	if err != nil {
		return nil
	}
	q, ok := anyMod.(quarantineChecker)
	if !ok {
		return nil
	}
	return q
}

// vouchingFrozen reports whether testimony from pubkey must not accrue for
// this node.
//
// It takes the module.Context rather than a bare one because it logs, and the
// logger lives on that type — a subscription handler is handed it, an
// operation handler is not (which is why moderation's side keeps its own
// capture from Provision).
//
// It fails open on a storage error, deliberately and loudly. The alternative
// — freeze everybody's vouching while one predicate is unreadable — turns a
// disk hiccup into a network-wide trust outage, and a mechanism whose failure
// mode is "the WoT stops moving" will be switched off within a week. What a
// failed check costs here is one vouch from one already-flagged key, which is
// bounded by the flag that could not be read.
func (st state) vouchingFrozen(ctx module.Context, pubkey string) bool {
	if st.quarantine == nil || pubkey == "" || pubkey == st.self {
		return false
	}
	flagged, err := st.quarantine.Quarantined(ctx, pubkey)
	if flagged {
		st.logger(ctx).Info("rating: vouching from a quarantined key was not applied", "pubkey", shortKey(pubkey))
		return true
	}
	if err != nil {
		st.logger(ctx).Warn("rating: could not read the quarantine state of a vouching key, accepting its testimony",
			"pubkey", shortKey(pubkey), "err", err)
	}
	return false
}

// logger prefers the host's logger and falls back to the default one, for a
// hand-built module.Context in a test harness (which is also the reason the
// predicate is checked before the log line: a nil logger must not turn a
// blocked vouch into a panic).
func (st state) logger(ctx module.Context) *slog.Logger {
	if ctx.Log != nil {
		return ctx.Log
	}
	return slog.Default()
}

// shortKey keeps a pubkey identifiable in a log line without reproducing the
// whole thing, the same reasoning as every other truncated identifier here.
func shortKey(pubkey string) string { return pubkey[:min(len(pubkey), 8)] }
