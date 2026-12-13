package main

import (
	"testing"
	"time"
)

func schedulerRequest(id int, requestType, intent string, at time.Time) *requestState {
	return &requestState{
		request:    EngineRequest{RequestID: id, Type: requestType},
		intentKey:  intent,
		enqueuedAt: at,
	}
}

func TestRequestSchedulerCommandsThenVisibleThenNormal(t *testing.T) {
	now := time.Now()
	var scheduler requestScheduler
	scheduler.add(schedulerRequest(1, "query", "", now))
	scheduler.add(schedulerRequest(2, "query", "feed:games", now))
	scheduler.add(schedulerRequest(3, "command", "", now))

	for _, want := range []int{3, 2, 1} {
		if got := scheduler.next(now); got == nil || got.request.RequestID != want {
			t.Fatalf("next request = %+v, want id %d", got, want)
		}
	}
	if got := scheduler.next(now); got != nil {
		t.Fatalf("empty scheduler returned %+v", got)
	}
}

func TestRequestSchedulerAgesNormalBeforeVisible(t *testing.T) {
	now := time.Now()
	var scheduler requestScheduler
	scheduler.add(schedulerRequest(10, "query", "", now.Add(-foregroundNormalAging)))
	scheduler.add(schedulerRequest(11, "query", "feed:news", now))

	if got := scheduler.next(now); got == nil || got.request.RequestID != 10 {
		t.Fatalf("aged normal request = %+v, want id 10 first", got)
	}
	if got := scheduler.next(now); got == nil || got.request.RequestID != 11 {
		t.Fatalf("visible request = %+v, want id 11 after aged normal", got)
	}
}

func TestRequestSchedulerInteractiveBeforeVisibleAndNormal(t *testing.T) {
	now := time.Now()
	var scheduler requestScheduler
	scheduler.add(schedulerRequest(20, "query", "", now))             // ordinary
	scheduler.add(schedulerRequest(21, "query", "feed:games", now))   // visible
	interactive := schedulerRequest(22, "query", "profile:view", now) // interactive + intent
	interactive.interactive = true
	scheduler.add(interactive)

	if got := scheduler.next(now); got == nil || got.request.RequestID != 22 {
		t.Fatalf("interactive request = %+v, want id 22 first", got)
	}
	if got := scheduler.next(now); got == nil || got.request.RequestID != 21 {
		t.Fatalf("visible request = %+v, want id 21 second", got)
	}
	if got := scheduler.next(now); got == nil || got.request.RequestID != 20 {
		t.Fatalf("ordinary request = %+v, want id 20 third", got)
	}
}

func TestRequestSchedulerCommandsBeforeInteractive(t *testing.T) {
	now := time.Now()
	var scheduler requestScheduler
	command := schedulerRequest(31, "command", "", now)
	interactive := schedulerRequest(32, "query", "", now)
	interactive.interactive = true
	scheduler.add(command)
	scheduler.add(interactive)

	if got := scheduler.next(now); got == nil || got.request.RequestID != 31 {
		t.Fatalf("command = %+v, want id 31 before interactive", got)
	}
	if got := scheduler.next(now); got == nil || got.request.RequestID != 32 {
		t.Fatalf("interactive = %+v, want id 32 after command", got)
	}
}

func TestRequestSchedulerInteractiveDoesNotAgeOrdinaryAhead(t *testing.T) {
	// An ordinary request aged past the deadline must still lose to a
	// waiting interactive query: the interactive lane outranks normal
	// regardless of aging.
	now := time.Now()
	var scheduler requestScheduler
	scheduler.add(schedulerRequest(40, "query", "", now.Add(-2*foregroundNormalAging)))
	scheduler.add(schedulerRequest(41, "query", "", now))
	scheduler.interactive = append(scheduler.interactive, schedulerRequest(42, "query", "", now))
	scheduler.interactive[0].interactive = true

	if got := scheduler.next(now); got == nil || got.request.RequestID != 42 {
		t.Fatalf("interactive = %+v, want id 42 ahead of aged normal", got)
	}
}
