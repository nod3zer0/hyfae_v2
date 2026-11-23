package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
)

// TestWebRTCSourceCoolsDownAfterFailedAttempt pins the fetch-side
// no-answer cooldown: a blob the swarm could not serve must not
// re-fan a who-has to every relay on every feed refresh (live
// 2026-11-22: one wasm client with one image request cycled four blobs
// through four relays every ~35 s, tripped the holder's intake budget,
// and never received a byte). One failed attempt buys the blob one
// quiet window; other blobs are unaffected; a success clears it.
func TestWebRTCSourceCoolsDownAfterFailedAttempt(t *testing.T) {
	src := &WebRTCSource{}
	calls := 0
	src.SetFetch(func(_ context.Context, _, _ string, _ []string) (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("rtc: no responder for who-has")
		}
		return "/tmp/hyfae-rtc-cooled", nil
	}, func(_ context.Context, _ string) []string { return []string{"peer"} })

	oldCool, oldRetry := noAnswerCool, retryCool
	noAnswerCool, retryCool = 20*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { noAnswerCool, retryCool = oldCool, oldRetry })

	// First attempt runs the closure and fails: the blob cools down.
	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "cafe"}); err == nil {
		t.Fatal("first attempt must surface the closure's failure")
	}

	// Inside the window the source declines without re-asking — the
	// ladder reads ErrNotExist and walks on to HTTP for free.
	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "cafe"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cooled repeat err = %v, want ErrNotExist without re-asking", err)
	}
	if calls != 1 {
		t.Fatalf("closure ran %d times inside the window, want 1", calls)
	}

	// A different blob is not cooled by cafe's failure.
	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "beef"}); err != nil || calls != 2 {
		t.Fatalf("cooldown leaked across blobs (err=%v calls=%d)", err, calls)
	}

	// Window over: the next attempt runs again — and succeeds, which
	// clears the entry, so a fourth attempt runs immediately too.
	time.Sleep(30 * time.Millisecond)
	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "cafe"}); err != nil || calls != 3 {
		t.Fatalf("expired window still suppressed the fetch (err=%v calls=%d)", err, calls)
	}
	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "cafe"}); err != nil || calls != 4 {
		t.Fatalf("success did not clear the window (err=%v calls=%d)", err, calls)
	}
}

// TestWebRTCSourceNoResponderCoolsLonger pins the split: a window that
// closed with no holder at all rests five minutes (nobody has the
// bytes — asking again is pure storm), while a transport failure after
// a holder claimed rests only one (the bytes exist; ICE may connect
// next time).
func TestWebRTCSourceNoResponderCoolsLonger(t *testing.T) {
	src := &WebRTCSource{}
	calls := 0
	src.SetFetch(func(_ context.Context, _, _ string, _ []string) (string, error) {
		calls++
		if calls == 1 {
			return "", fmt.Errorf("%w: cafe", rtc.ErrNoResponder)
		}
		return "", errors.New("rtc: waiting for answer: deadline")
	}, func(_ context.Context, _ string) []string { return []string{"peer"} })

	oldCool, oldRetry := noAnswerCool, retryCool
	noAnswerCool, retryCool = 30*time.Millisecond, 5*time.Minute
	t.Cleanup(func() { noAnswerCool, retryCool = oldCool, oldRetry })

	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "cafe"}); err == nil {
		t.Fatal("no-responder attempt must fail")
	}
	// Still inside the no-responder window.
	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "cafe"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cooled repeat err = %v, want ErrNotExist", err)
	}
	time.Sleep(40 * time.Millisecond) // no-responder window over

	// Now a transport failure: it must cool cafe under retryCool, not
	// the (already elapsed) noAnswerCool.
	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "cafe"}); err == nil || calls != 2 {
		t.Fatalf("transport attempt did not run (err=%v calls=%d)", err, calls)
	}
	if _, err := src.Fetch(context.Background(), FetchQuery{SHA256: "cafe"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("post-failure repeat err = %v, want ErrNotExist under retry window", err)
	}
}
