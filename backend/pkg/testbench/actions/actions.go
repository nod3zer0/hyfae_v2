package actions

import (
	"context"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/chat"
	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/users"
	"nod3zer0/hyfae-v2/backend/pkg/twitter"
)

// Action represents an executable user action
type Action interface {
	Execute(ctx context.Context, user *users.TestUser) (ActionResult, error)
	Describe() string
}

// ActionResult contains the result of an action execution
type ActionResult struct {
	Success bool            `json:"success"`
	EventID string          `json:"eventId,omitempty"`
	Error   error           `json:"error,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Executor executes actions using backend services
type Executor struct {
	twitterSvc *twitter.Service
	networkSvc *network.Service
	chatSvc    *chat.Service
}

func NewExecutor(twitterSvc *twitter.Service, networkSvc *network.Service, chatSvc *chat.Service) *Executor {
	return &Executor{
		twitterSvc: twitterSvc,
		networkSvc: networkSvc,
		chatSvc:    chatSvc,
	}
}

// Execute runs a single action
func (e *Executor) Execute(ctx context.Context, user *users.TestUser, action Action) (ActionResult, error) {
	return action.Execute(ctx, user)
}

// ExecuteBatch runs multiple actions sequentially
func (e *Executor) ExecuteBatch(ctx context.Context, user *users.TestUser, actions []Action) ([]ActionResult, error) {
	results := make([]ActionResult, 0, len(actions))
	for _, action := range actions {
		result, err := action.Execute(ctx, user)
		if err != nil {
			return results, err
		}
		results = append(results, result)
	}
	return results, nil
}

// PostAction creates a new post
type PostAction struct {
	executor *Executor
	Content  string
	Tags     []string
}

func NewPostAction(executor *Executor, content string, tags []string) *PostAction {
	return &PostAction{
		executor: executor,
		Content:  content,
		Tags:     tags,
	}
}

func (a *PostAction) Describe() string {
	return fmt.Sprintf("Post: %s", a.Content)
}

func (a *PostAction) Execute(ctx context.Context, user *users.TestUser) (ActionResult, error) {
	payload := map[string]interface{}{
		"content": a.Content,
		"tags":    a.Tags,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	resp, err := a.executor.twitterSvc.Handle("post.create", payloadJSON)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	var result struct {
		Success bool   `json:"success"`
		EventID string `json:"eventId"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	return ActionResult{
		Success: result.Success,
		EventID: result.EventID,
		Data:    resp,
	}, nil
}

// ReplyAction creates a reply to a post
type ReplyAction struct {
	executor *Executor
	PostID   string
	Content  string
}

func NewReplyAction(executor *Executor, postID, content string) *ReplyAction {
	return &ReplyAction{
		executor: executor,
		PostID:   postID,
		Content:  content,
	}
}

func (a *ReplyAction) Describe() string {
	return fmt.Sprintf("Reply to %s: %s", a.PostID[:8], a.Content)
}

func (a *ReplyAction) Execute(ctx context.Context, user *users.TestUser) (ActionResult, error) {
	payload := map[string]interface{}{
		"postId":  a.PostID,
		"content": a.Content,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	resp, err := a.executor.twitterSvc.Handle("post.reply", payloadJSON)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	var result struct {
		Success bool   `json:"success"`
		EventID string `json:"eventId"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	return ActionResult{
		Success: result.Success,
		EventID: result.EventID,
		Data:    resp,
	}, nil
}

// LikeAction likes/reacts to a post
type LikeAction struct {
	executor *Executor
	PostID   string
	Reaction string
}

func NewLikeAction(executor *Executor, postID, reaction string) *LikeAction {
	return &LikeAction{
		executor: executor,
		PostID:   postID,
		Reaction: reaction,
	}
}

func (a *LikeAction) Describe() string {
	return fmt.Sprintf("Like %s with %s", a.PostID[:8], a.Reaction)
}

func (a *LikeAction) Execute(ctx context.Context, user *users.TestUser) (ActionResult, error) {
	payload := map[string]interface{}{
		"postId":  a.PostID,
		"content": a.Reaction,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	resp, err := a.executor.twitterSvc.Handle("post.like", payloadJSON)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	return ActionResult{
		Success: true,
		Data:    resp,
	}, nil
}

// TrustEvaluateAction sets trust for a user
type TrustEvaluateAction struct {
	executor   *Executor
	SubjectPub string
	Tag        string
	Weight     float64
	Source     string
	Note       string
}

func NewTrustEvaluateAction(executor *Executor, subjectPub, tag string, weight float64, source, note string) *TrustEvaluateAction {
	return &TrustEvaluateAction{
		executor:   executor,
		SubjectPub: subjectPub,
		Tag:        tag,
		Weight:     weight,
		Source:     source,
		Note:       note,
	}
}

func (a *TrustEvaluateAction) Describe() string {
	return fmt.Sprintf("Trust %s on %s: %.2f", a.SubjectPub[:8], a.Tag, a.Weight)
}

func (a *TrustEvaluateAction) Execute(ctx context.Context, user *users.TestUser) (ActionResult, error) {
	payload := map[string]interface{}{
		"subjectPub": a.SubjectPub,
		"tag":        a.Tag,
		"weight":     a.Weight,
		"source":     a.Source,
		"note":       a.Note,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	resp, err := a.executor.networkSvc.Handle("trust.evaluate", payloadJSON)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	return ActionResult{
		Success: true,
		Data:    resp,
	}, nil
}

// AddFriendAction adds a friend
type AddFriendAction struct {
	executor  *Executor
	TargetPub string
}

func NewAddFriendAction(executor *Executor, targetPub string) *AddFriendAction {
	return &AddFriendAction{
		executor:  executor,
		TargetPub: targetPub,
	}
}

func (a *AddFriendAction) Describe() string {
	return fmt.Sprintf("Add friend %s", a.TargetPub[:8])
}

func (a *AddFriendAction) Execute(ctx context.Context, user *users.TestUser) (ActionResult, error) {
	payload := map[string]interface{}{
		"npub":       a.TargetPub,
		"activePriv": user.NostrPriv,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	resp, err := a.executor.networkSvc.Handle("add_friend", payloadJSON)
	if err != nil {
		return ActionResult{Success: false, Error: err}, err
	}

	return ActionResult{
		Success: true,
		Data:    resp,
	}, nil
}
