package hyfsim_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// A deterministic exposure test, not a popularity test: six followed local
// creators, one ten-post celebrity, two other wider creators, and three
// newcomers. The celebrity gets three reposts per post and everyone in Wider
// gets a real quality rating. The composed viewport must still make room for
// every lane and must not let the celebrity's ten-post wall dominate it.
func TestHyfsim_LocalizedViewportBreaksHubExposureDeterministically(t *testing.T) {
	personas := []hyfsim.PersonaConfig{{Name: "viewer", Card: "deterministic reader"}}
	follows := make([][2]string, 0, 6)
	for i := 1; i <= 6; i++ {
		name := "local-" + string(rune('0'+i))
		personas = append(personas, hyfsim.PersonaConfig{
			Name: name, Card: "followed local creator",
			Script: []hyfsim.ScriptedAction{{Module: "post", Op: "create", Request: raw(`{"content":"` + name + `","tags":["art"]}`)}},
		})
		follows = append(follows, [2]string{"viewer", name})
	}
	celebrityActions := make([]hyfsim.ScriptedAction, 0, 10)
	for i := range 10 {
		celebrityActions = append(celebrityActions, hyfsim.ScriptedAction{
			Module: "post", Op: "create",
			Request: raw(`{"content":"celebrity-` + string(rune('0'+i)) + `","tags":["art"]}`),
		})
	}
	personas = append(personas, hyfsim.PersonaConfig{Name: "celebrity", Card: "highly reposted creator", Script: celebrityActions})
	for i := 1; i <= 2; i++ {
		name := "wider-" + string(rune('0'+i))
		personas = append(personas, hyfsim.PersonaConfig{
			Name: name, Card: "rated wider creator",
			Script: []hyfsim.ScriptedAction{{Module: "post", Op: "create", Request: raw(`{"content":"` + name + `","tags":["art"]}`)}},
		})
	}
	for i := 1; i <= 3; i++ {
		name := "new-" + string(rune('0'+i))
		personas = append(personas, hyfsim.PersonaConfig{
			Name: name, Card: "unrated newcomer",
			Script: []hyfsim.ScriptedAction{{Module: "post", Op: "create", Request: raw(`{"content":"` + name + `","tags":["art"]}`)}},
		})
	}

	cfg := &hyfsim.Config{
		Clock: hyfsim.ClockVirtual, Seed: 42, MaxTurns: 140,
		TurnInterval: time.Millisecond, Personas: personas, SeedFollows: follows,
	}
	world, _, _ := runUntilDone(t, cfg, tempRunDir(t))
	viewer := world.Persona("viewer")

	var all post.FeedResponse
	if err := viewer.ActJSON(context.Background(), "post", "feed", post.FeedRequest{
		Tag: "art", Limit: 50, IncludeRead: true,
	}, &all); err != nil {
		t.Fatalf("read scenario posts: %v", err)
	}
	ids := make(map[string]string, len(all.Posts))
	for _, row := range all.Posts {
		ids[row.Note.Content] = row.Note.ID
	}
	if len(ids) != 21 {
		t.Fatalf("scenario holds %d distinct posts, want 21", len(ids))
	}

	for i := 1; i <= 3; i++ {
		newcomer := world.Persona("new-" + string(rune('0'+i)))
		for j := range 10 {
			target := ids["celebrity-"+string(rune('0'+j))]
			if err := newcomer.ActJSON(context.Background(), "post", "repost", post.RepostRequest{PostID: target}, &post.RepostResponse{}); err != nil {
				t.Fatalf("%s reposts celebrity %d: %v", newcomer.Name, j, err)
			}
		}
	}
	rater := world.Persona("new-1")
	for _, content := range []string{
		"celebrity-0", "celebrity-1", "celebrity-2", "celebrity-3", "celebrity-4",
		"celebrity-5", "celebrity-6", "celebrity-7", "celebrity-8", "celebrity-9",
		"wider-1", "wider-2",
	} {
		if err := rater.ActJSON(context.Background(), "rating", "rate", rating.RateRequest{
			PostID: ids[content], Agreement: 0, Quality: 0.9,
		}, &rating.RateResponse{}); err != nil {
			t.Fatalf("rate %s: %v", content, err)
		}
	}

	readViewport := func() post.FeedResponse {
		var feed post.FeedResponse
		if err := viewer.ActJSON(context.Background(), "post", "feed", post.FeedRequest{
			Tag: "art", Limit: 10, IncludeRead: true,
			Rank: &post.FeedRankParams{ExploreSeed: "hyfsim-locality-v1"},
		}, &feed); err != nil {
			t.Fatalf("composed viewport: %v", err)
		}
		return feed
	}
	first := readViewport()
	second := readViewport()
	if len(first.Posts) != 10 {
		t.Fatalf("viewport has %d posts, want 10 (sparse=%v)", len(first.Posts), first.SparseLocality)
	}
	firstIDs := make([]string, len(first.Posts))
	secondIDs := make([]string, len(second.Posts))
	for i := range first.Posts {
		firstIDs[i] = first.Posts[i].Note.ID
		secondIDs[i] = second.Posts[i].Note.ID
	}
	if !reflect.DeepEqual(firstIDs, secondIDs) {
		t.Fatalf("same seed changed the viewport:\nfirst  %v\nsecond %v", firstIDs, secondIDs)
	}

	lanes := map[string]int{}
	authors := map[string]bool{}
	widerAuthors := map[string]bool{}
	celebritySlots := 0
	celebrityPubkey := world.Persona("celebrity").Pubkey()
	for _, row := range first.Posts {
		lanes[row.Locality]++
		authors[row.Note.Author.Node.Pubkey] = true
		if row.Locality == post.LocalityWider {
			widerAuthors[row.Note.Author.Node.Pubkey] = true
		}
		if row.Note.Author.Node.Pubkey == celebrityPubkey {
			celebritySlots++
		}
	}
	if lanes[post.LocalityNear] != 6 || lanes[post.LocalityWider] != 3 || lanes[post.LocalityExplore] != 1 {
		t.Fatalf("lane exposure = %v, want near=6 wider=3 explore=1", lanes)
	}
	if len(authors) != 10 {
		t.Fatalf("unique authors = %d, want 10 distinct voices", len(authors))
	}
	if len(widerAuthors) != 3 {
		t.Fatalf("Wider served %d authors, want celebrity plus both other wider creators", len(widerAuthors))
	}
	if celebritySlots != 1 {
		t.Fatalf("celebrity occupied %d/10 slots, want exactly one despite ten posts and thirty reposts", celebritySlots)
	}
	if len(first.SparseLocality) != 0 {
		t.Fatalf("all lanes had enough candidates, sparse lanes = %v", first.SparseLocality)
	}
	t.Logf("locality exposure: lanes=%v uniqueAuthors=%d widerAuthors=%d celebritySlots=%d deterministic=true", lanes, len(authors), len(widerAuthors), celebritySlots)
}
