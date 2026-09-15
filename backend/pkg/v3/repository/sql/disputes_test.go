package sql_test

import (
	"context"
	"errors"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestDisputes_SaveThenGetRoundTripsAsPending(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("p1", 100, "golang")); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}

	d := repository.TagDispute{PostID: "p1", Tag: "golang", DisputerPubkey: "disputer1", CreatedAt: 100}
	if err := store.Disputes().Save(ctx, d); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Disputes().Get(ctx, "p1", "golang", "disputer1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != repository.DisputePending {
		t.Fatalf("Get.Status = %q, want pending", got.Status)
	}
}

func TestDisputes_GetOnAbsentDisputeReturnsErrNotFound(t *testing.T) {
	store := openTestStore(t)
	_, err := store.Disputes().Get(context.Background(), "nobody", "tag", "nobody")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("error = %v, want repository.ErrNotFound", err)
	}
}

func TestDisputes_ResolveMarksValidOrInvalid(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("p1", 100, "golang")); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}
	if err := store.Disputes().Save(ctx, repository.TagDispute{PostID: "p1", Tag: "golang", DisputerPubkey: "d1", CreatedAt: 1}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if err := store.Disputes().Resolve(ctx, "p1", "golang", "d1", false); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	got, err := store.Disputes().Get(ctx, "p1", "golang", "d1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != repository.DisputeInvalid {
		t.Fatalf("Get.Status = %q, want invalid", got.Status)
	}
}

func TestDisputes_ResolveVeryValid(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("p1", 100, "golang")); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}
	if err := store.Disputes().Save(ctx, repository.TagDispute{PostID: "p1", Tag: "golang", DisputerPubkey: "d1", CreatedAt: 1}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Disputes().Resolve(ctx, "p1", "golang", "d1", true); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	got, err := store.Disputes().Get(ctx, "p1", "golang", "d1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != repository.DisputeValid {
		t.Fatalf("Get.Status = %q, want valid", got.Status)
	}
}

func TestDisputes_ResavingDoesNotResetAnExistingResolution(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("p1", 100, "golang")); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}
	if err := store.Disputes().Save(ctx, repository.TagDispute{PostID: "p1", Tag: "golang", DisputerPubkey: "d1", CreatedAt: 1}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Disputes().Resolve(ctx, "p1", "golang", "d1", false); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	// Re-disputing (e.g. the disputer re-asserts) must not silently reopen
	// an already-resolved dispute.
	if err := store.Disputes().Save(ctx, repository.TagDispute{PostID: "p1", Tag: "golang", DisputerPubkey: "d1", CreatedAt: 2}); err != nil {
		t.Fatalf("Save (re-dispute): %v", err)
	}
	got, err := store.Disputes().Get(ctx, "p1", "golang", "d1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != repository.DisputeInvalid {
		t.Fatalf("Get.Status = %q, want invalid to survive the re-save", got.Status)
	}
	if got.CreatedAt != 2 {
		t.Fatalf("Get.CreatedAt = %d, want the refreshed timestamp", got.CreatedAt)
	}
}

func TestDisputes_ResolvingAnAlreadyResolvedDisputeReturnsErrAlreadyResolved(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("p1", 100, "golang")); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}
	if err := store.Disputes().Save(ctx, repository.TagDispute{PostID: "p1", Tag: "golang", DisputerPubkey: "d1", CreatedAt: 1}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Disputes().Resolve(ctx, "p1", "golang", "d1", false); err != nil {
		t.Fatalf("Resolve (first): %v", err)
	}

	// A second resolution, in either direction, must be rejected outright
	// — resolution is a one-way, terminal transition. Without this, a
	// caller could compound a trust penalty by resolving invalid twice, or
	// flip a verdict later without ever reversing the first penalty.
	if err := store.Disputes().Resolve(ctx, "p1", "golang", "d1", false); !errors.Is(err, repository.ErrAlreadyResolved) {
		t.Fatalf("Resolve (second, invalid again): error = %v, want repository.ErrAlreadyResolved", err)
	}
	if err := store.Disputes().Resolve(ctx, "p1", "golang", "d1", true); !errors.Is(err, repository.ErrAlreadyResolved) {
		t.Fatalf("Resolve (second, flipped to valid): error = %v, want repository.ErrAlreadyResolved", err)
	}

	got, err := store.Disputes().Get(ctx, "p1", "golang", "d1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != repository.DisputeInvalid {
		t.Fatalf("Get.Status = %q, want the original invalid verdict to survive both rejected re-resolutions", got.Status)
	}
}

func TestDisputes_ListReturnsEveryDisputeMostRecentFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("p1", 100, "golang")); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}
	if err := store.Disputes().Save(ctx, repository.TagDispute{PostID: "p1", Tag: "golang", DisputerPubkey: "old", CreatedAt: 1}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Disputes().Save(ctx, repository.TagDispute{PostID: "p1", Tag: "golang", DisputerPubkey: "new", CreatedAt: 2}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Disputes().List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 || got[0].DisputerPubkey != "new" || got[1].DisputerPubkey != "old" {
		t.Fatalf("List = %+v, want [new old]", got)
	}
}
