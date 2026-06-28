package inspect

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/twitter"
)

type FeedItem struct {
	EventID   string    `json:"eventId"`
	Content   string    `json:"content"`
	Author    string    `json:"author"`
	AuthorPub string    `json:"authorPub"`
	WoTScore  float64   `json:"wotScore"`
	Timestamp time.Time `json:"timestamp"`
	Replies   int64     `json:"replies"`
	Likes     int64     `json:"likes"`
	Reposts   int64     `json:"reposts"`
}

type TrustNode struct {
	Pubkey   string  `json:"pubkey"`
	Nickname string  `json:"nickname"`
	Kind     string  `json:"kind"`
}

type TrustEdge struct {
	From   string  `json:"from"`
	To     string  `json:"to"`
	Weight float64 `json:"weight"`
	Tag    string  `json:"tag"`
}

type TrustGraph struct {
	Nodes []TrustNode `json:"nodes"`
	Edges []TrustEdge `json:"edges"`
}

type UserProfile struct {
	Pubkey       string                    `json:"pubkey"`
	Nickname     string                    `json:"nickname"`
	FriendCount  int                       `json:"friendCount"`
	PostCount    int                       `json:"postCount"`
	TrustScores  map[string]float64        `json:"trustScores"`
}

type Inspector struct {
	db         *store.DB
	twitterSvc *twitter.Service
	networkSvc *network.Service
}

func NewInspector(db *store.DB, twitterSvc *twitter.Service, networkSvc *network.Service) *Inspector {
	return &Inspector{
		db:         db,
		twitterSvc: twitterSvc,
		networkSvc: networkSvc,
	}
}

// GetFeed retrieves the feed for a user
func (i *Inspector) GetFeed(userPub string, limit int) ([]FeedItem, error) {
	payload := map[string]interface{}{
		"limit": limit,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	resp, err := i.twitterSvc.Handle("feed.get", payloadJSON)
	if err != nil {
		return nil, err
	}

	var result struct {
		Items []struct {
			ID          string  `json:"id"`
			Content     string  `json:"content"`
			Timestamp   string  `json:"timestamp"`
			ReplyCount  int64   `json:"replyCount"`
			RepostCount int64   `json:"repostCount"`
			LikeCount   int64   `json:"likeCount"`
			WotScore    float64 `json:"wotScore"`
			Author      struct {
				Pubkey   string `json:"pubkey"`
				Nickname string `json:"nickname"`
			} `json:"author"`
		} `json:"items"`
	}

	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}

	items := make([]FeedItem, len(result.Items))
	for idx, item := range result.Items {
		// Parse RFC3339 timestamp
		timestamp, _ := time.Parse(time.RFC3339, item.Timestamp)

		items[idx] = FeedItem{
			EventID:   item.ID,
			Content:   item.Content,
			Author:    item.Author.Nickname,
			AuthorPub: item.Author.Pubkey,
			WoTScore:  item.WotScore,
			Timestamp: timestamp,
			Replies:   item.ReplyCount,
			Likes:     item.LikeCount,
			Reposts:   item.RepostCount,
		}
	}

	return items, nil
}

// GetTrustGraph retrieves the trust network graph
func (i *Inspector) GetTrustGraph(userPub string, depth int) (*TrustGraph, error) {
	resp, err := i.networkSvc.Handle("graph.get", []byte("{}"))
	if err != nil {
		return nil, err
	}

	var result struct {
		Nodes []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
			Kind  string `json:"kind"`
		} `json:"nodes"`
		Edges []struct {
			From string `json:"from"`
			To   string `json:"to"`
			Kind string `json:"kind"`
		} `json:"edges"`
	}

	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}

	graph := &TrustGraph{
		Nodes: make([]TrustNode, len(result.Nodes)),
		Edges: make([]TrustEdge, len(result.Edges)),
	}

	for idx, node := range result.Nodes {
		graph.Nodes[idx] = TrustNode{
			Pubkey:   node.ID,
			Nickname: node.Label,
			Kind:     node.Kind,
		}
	}

	ctx := context.Background()
	for idx, edge := range result.Edges {
		// Get trust evaluation if exists
		weight := 0.5 // Default neutral
		tag := "default"

		eval, err := i.db.Q.GetTrustEvaluationsBySubject(ctx, edge.To)
		if err == nil && len(eval) > 0 {
			weight = eval[0].Weight
			tag = eval[0].Tag
		}

		graph.Edges[idx] = TrustEdge{
			From:   edge.From,
			To:     edge.To,
			Weight: weight,
			Tag:    tag,
		}
	}

	return graph, nil
}

// GetUserProfile retrieves a user's profile with statistics
func (i *Inspector) GetUserProfile(userPub string) (*UserProfile, error) {
	ctx := context.Background()

	// Get user node
	node, err := i.db.Q.GetNodeByPub(ctx, userPub)
	if err != nil {
		return nil, err
	}

	// Get friend count
	friends, _ := i.db.Q.GetFriends(ctx, userPub)

	// Get post count
	posts, _ := i.db.Q.GetPostsByAuthor(ctx, dbgen.GetPostsByAuthorParams{
		AuthorPub: userPub,
		Limit:     1000,
	})

	// Get trust evaluations
	evals, _ := i.db.Q.GetTrustEvaluationsBySubject(ctx, userPub)
	trustScores := make(map[string]float64)
	for _, eval := range evals {
		trustScores[eval.Tag] = eval.Weight * 5.0
	}

	return &UserProfile{
		Pubkey:      node.NostrPub,
		Nickname:    node.Nickname,
		FriendCount: len(friends),
		PostCount:   len(posts),
		TrustScores: trustScores,
	}, nil
}

// ExportToJSON exports data to JSON format
func (i *Inspector) ExportToJSON(data interface{}) ([]byte, error) {
	return json.MarshalIndent(data, "", "  ")
}

// FormatFeedTable formats feed items as ASCII table
func FormatFeedTable(items []FeedItem) string {
	if len(items) == 0 {
		return "No posts in feed"
	}

	var sb strings.Builder
	sb.WriteString("╔═══════════════════════════════════════════════════════════════════════════════╗\n")
	sb.WriteString("║                                    FEED                                       ║\n")
	sb.WriteString("╠═════════════╦═══════════════════════════════════════════════╦════════╦════════╣\n")
	sb.WriteString("║   Author    ║                   Content                     ║  WoT   ║  Time  ║\n")
	sb.WriteString("╠═════════════╬═══════════════════════════════════════════════╬════════╬════════╣\n")

	for _, item := range items {
		author := truncate(item.Author, 12)
		content := truncate(item.Content, 46)
		wot := fmt.Sprintf("%.1f", item.WoTScore)
		timestamp := item.Timestamp.Format("15:04")

		sb.WriteString(fmt.Sprintf("║ %-11s ║ %-45s ║ %6s ║ %6s ║\n", author, content, wot, timestamp))
	}

	sb.WriteString("╚═════════════╩═══════════════════════════════════════════════╩════════╩════════╝\n")
	return sb.String()
}

// FormatTrustGraph formats trust graph as ASCII
func FormatTrustGraph(graph *TrustGraph) string {
	var sb strings.Builder

	sb.WriteString("Trust Network Graph:\n\n")
	sb.WriteString("Nodes:\n")
	for _, node := range graph.Nodes {
		sb.WriteString(fmt.Sprintf("  [%s] %s (%s)\n", node.Pubkey[:8], node.Nickname, node.Kind))
	}

	sb.WriteString("\nEdges:\n")
	for _, edge := range graph.Edges {
		fromNick := findNodeNickname(graph.Nodes, edge.From)
		toNick := findNodeNickname(graph.Nodes, edge.To)
		sb.WriteString(fmt.Sprintf("  %s → %s (trust: %.1f on %s)\n", fromNick, toNick, edge.Weight*5.0, edge.Tag))
	}

	return sb.String()
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func findNodeNickname(nodes []TrustNode, pubkey string) string {
	for _, node := range nodes {
		if node.Pubkey == pubkey {
			return node.Nickname
		}
	}
	if len(pubkey) >= 8 {
		return pubkey[:8]
	}
	return pubkey
}
