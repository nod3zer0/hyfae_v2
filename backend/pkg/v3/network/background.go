package network

// BackgroundService is a long-lived worker that maintains network state across
// relay churn. Implementations own a run loop: Start launches it, Loop is the
// run body, and Stop tears it down. Subscriber and Healer implement it today;
// Gossip and FriendBridge will later.
//
// Contrast with ConnectionManager, whose Publish/Query/Fulfill are one-shot
// request/response. The rule is: request/response -> a method on
// ConnectionManager; long-lived -> a BackgroundService.
type BackgroundService interface {
	// Start launches Loop in the background. Non-blocking.
	Start() error
	// Loop is the run body; it runs until Stop is called.
	Loop()
	// Stop signals the loop to exit and releases its resources.
	Stop() error
}

// Compile-time checks that the concrete services satisfy the interface.
var (
	_ BackgroundService = (*Subscriber)(nil)
	_ BackgroundService = (*Healer)(nil)
	_ BackgroundService = (*Signaler)(nil)
	_ BackgroundService = (*DeliveryQueue)(nil)
	_ BackgroundService = (*Mirror)(nil)
	_ BackgroundService = (*Fulfiller)(nil)
	_ BackgroundService = (*Backfill)(nil)
	_ BackgroundService = (*Convergence)(nil)
)
