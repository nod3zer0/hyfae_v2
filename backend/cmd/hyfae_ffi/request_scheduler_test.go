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
