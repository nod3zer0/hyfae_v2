package demoseed

// The DM surface: one conversation with fay, two messages, both
// directions — the thread the messaging screen renders from
// dm.history, oldest first.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestSeededDMThreadHoldsBothSides(t *testing.T) {
	demo, _ := seedAndBoot(t)
	fay := castPubkey(t, "fay")

	payload, err := json.Marshal(map[string]any{"peerPubkey": fay})
	if err != nil {
		t.Fatal(err)
	}
	out, err := demo.eng.Handle(context.Background(), "dm", "history", payload)
	if err != nil {
		t.Fatalf("dm.history: %v", err)
	}
	var resp struct {
		Messages []struct {
			Author  string `json:"author"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read dm.history: %v", err)
	}

	if len(resp.Messages) != 2 {
		t.Fatalf("messages = %d, want the two scripted ones: %+v", len(resp.Messages), resp.Messages)
	}
	fromFay, fromDemo := false, false
	for _, m := range resp.Messages {
		switch m.Author {
		case fay:
			fromFay = true
			if want := "Mine went cloudy"; !strings.Contains(m.Content, want) {
				t.Fatalf("fay's message = %q, want the cloudy-broth question", m.Content)
			}
		case demo.pubkey():
			fromDemo = true
			if want := "drop the heat"; !strings.Contains(m.Content, want) {
				t.Fatalf("demo's message = %q, want the broth reply", m.Content)
			}
		default:
			t.Fatalf("message from %s — a stranger inside the demo's DM thread", m.Author)
		}
	}
	if !fromFay || !fromDemo {
		t.Fatalf("thread is one-sided: fromFay=%v fromDemo=%v", fromFay, fromDemo)
	}
}
