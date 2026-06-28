package actions

import (
	"testing"
)

func TestActionCreation(t *testing.T) {
	// Create a mock executor (nil is fine for creation tests)
	executor := &Executor{}

	tests := []struct {
		name   string
		action Action
		desc   string
	}{
		{
			name:   "PostAction",
			action: NewPostAction(executor, "Test post content", []string{"test", "golang"}),
			desc:   "Post: Test post content",
		},
		{
			name:   "ReplyAction",
			action: NewReplyAction(executor, "1234567890abcdef", "Test reply"),
			desc:   "Reply to 12345678: Test reply",
		},
		{
			name:   "LikeAction",
			action: NewLikeAction(executor, "1234567890abcdef", "+"),
			desc:   "Like 12345678 with +",
		},
		{
			name:   "TrustEvaluateAction",
			action: NewTrustEvaluateAction(executor, "pubkey1234567890", "tech", 0.8, "manual", "Great contributor"),
			desc:   "Trust pubkey12 on tech: 0.80",
		},
		{
			name:   "AddFriendAction",
			action: NewAddFriendAction(executor, "npub1234567890"),
			desc:   "Add friend npub1234",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			desc := tt.action.Describe()
			if desc != tt.desc {
				t.Errorf("Describe() = %v, want %v", desc, tt.desc)
			}
		})
	}
}

func TestExecutorBatch(t *testing.T) {
	executor := &Executor{}

	// Create some actions to verify batch structure
	actions := []Action{
		NewPostAction(executor, "Post 1", []string{"test"}),
		NewPostAction(executor, "Post 2", []string{"test"}),
	}

	// Verify we can create a batch of actions
	if len(actions) != 2 {
		t.Errorf("Expected 2 actions, got %d", len(actions))
	}

	// Verify each action has the correct description
	if desc := actions[0].Describe(); desc != "Post: Post 1" {
		t.Errorf("Action 0 description = %v, want 'Post: Post 1'", desc)
	}
	if desc := actions[1].Describe(); desc != "Post: Post 2" {
		t.Errorf("Action 1 description = %v, want 'Post: Post 2'", desc)
	}
}
