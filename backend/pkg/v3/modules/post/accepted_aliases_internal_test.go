package post

import (
	"context"
	"errors"
	"testing"
)

type countingAliasQuerier struct {
	calls int
	group []string
	err   error
}

func (q *countingAliasQuerier) ResolveAliasGroup(context.Context, string) ([]string, error) {
	q.calls++
	return q.group, q.err
}

func TestAcceptedAliasesRequestCacheSharesSuccessAndFailure(t *testing.T) {
	querier := &countingAliasQuerier{group: []string{"art", "arts"}}
	post := &Post{aliases: querier}
	ctx := withAcceptedAliasCache(context.Background())
	for range 3 {
		group, err := post.acceptedAliases(ctx, "art")
		if err != nil || len(group) != 2 {
			t.Fatalf("acceptedAliases = %v, %v; want the resolved group", group, err)
		}
	}
	if querier.calls != 1 {
		t.Fatalf("resolver calls = %d, want one per request", querier.calls)
	}

	wantErr := errors.New("alias storage failed")
	failure := &countingAliasQuerier{err: wantErr}
	post.aliases = failure
	for range 2 {
		if _, err := post.acceptedAliases(ctx, "games"); !errors.Is(err, wantErr) {
			t.Fatalf("cached error = %v, want %v", err, wantErr)
		}
	}
	if failure.calls != 1 {
		t.Fatalf("failed resolver calls = %d, want one cached failure", failure.calls)
	}
}
