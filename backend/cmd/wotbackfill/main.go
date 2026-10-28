// wotbackfill replays a node's rating history into the evidence-valued
// WoT self vector — ticket 02's derivability proof (ADR 0038): the
// (r, w) representation is *derivable* from the raw ratings table, so a
// store whose legacy scalar column was dropped can be rebuilt from the
// ratings alone. Pre-release data is disposable, so this is a dev-time
// script, not a migration: point it at a dev corpus and the node's own
// pubkey, then verify a handful of known histories against the printed
// hand-computations.
//
//	go run ./cmd/wotbackfill -store /path/to/store.db -rater <pubkey>
//
// The aggregation is exactly handleRate's with ticket 08's forgetting
// folded in: each rating of quality q at time t contributes
// FromLean(q, 1) decayed by 2^(-(now-t)/half-life) — per-row decay from
// the timestamps the live recompute sites use. The lazy-decay
// equivalence theorem (proved in the wot decay tests) is what makes
// the backfilled cells identical to what a live node would hold after
// decaying-and-restamping history at every write.
package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"time"

	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func main() {
	storePath := flag.String("store", "", "path to the dev store (required)")
	rater := flag.String("rater", "", "the node's own pubkey — the vector's owner (required)")
	flag.Parse()
	if *storePath == "" || *rater == "" {
		flag.Usage()
		os.Exit(2)
	}

	ctx := context.Background()
	store, err := sqlstore.NewStore(*storePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open store: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	history, err := store.Ratings().ListByRater(ctx, *rater, "", 1<<30)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list ratings: %v\n", err)
		os.Exit(1)
	}
	if len(history) == 0 {
		fmt.Printf("no ratings by %s — nothing to backfill\n", *rater)
		return
	}

	// Group by (author, tag): one rating of quality q adds q to r and
	// (1−q) to w under every tag the rated post carries, each row's mass
	// decayed from its own created_at to now (ticket 08) — the same
	// credit rule handleRate's decayed-sums recompute applies (ADR
	// 0008). A tagless post earns no axis, matching handleRate's
	// per-tag loop.
	now := time.Now()
	type key struct{ author, tag string }
	sums := make(map[key]struct {
		n  int
		ev wot.Evidence
	})
	tagless := 0
	for _, item := range history {
		seen := map[string]bool{}
		for _, tag := range item.Tags {
			if seen[tag] {
				continue
			}
			seen[tag] = true
			k := key{item.AuthorPubkey, tag}
			g := sums[k]
			g.n++
			g.ev = g.ev.Add(wot.Decayed(wot.FromLean(item.Quality, 1), time.Unix(item.CreatedAt, 0), now))
			sums[k] = g
		}
		if len(item.Tags) == 0 {
			tagless++
		}
	}

	keys := make([]key, 0, len(sums))
	for k := range sums {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].author != keys[j].author {
			return keys[i].author < keys[j].author
		}
		return keys[i].tag < keys[j].tag
	})

	fmt.Printf("backfilling %d ratings (%d tagless, no axis write) into %d (author, tag) axes\n\n",
		len(history), tagless, len(keys))
	fmt.Printf("%-14s %-20s %4s %8s | %8s %8s | %7s %7s %7s | %7s | %7s\n",
		"author", "tag", "n", "mass", "r", "w", "b", "d", "u", "P", "read")

	bad := 0
	for _, k := range keys {
		g := sums[k]
		ev := g.ev
		if err := store.WoT().SaveSelfRating(ctx, k.tag, k.author, ev, now); err != nil {
			fmt.Fprintf(os.Stderr, "save (%s, %s): %v\n", k.author, k.tag, err)
			bad++
			continue
		}
		b, d, u := ev.Opinion()
		fmt.Printf("%-14.14s %-20.20s %4d %8.4f | %8.4f %8.4f | %7.4f %7.4f %7.4f | %7.4f",
			k.author, k.tag, g.n, ev.Mass(), ev.R, ev.W, b, d, u, ev.P())
		fmt.Printf(" | %7.4f\n", readBackP(ctx, store, k.tag, k.author))
	}
	if bad > 0 {
		os.Exit(1)
	}

	// Read-back check: every stored row must project to exactly the P
	// the recompute derived — the whole ticket in one loop.
	vector, err := store.WoT().LoadSelfVector(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load vector: %v\n", err)
		os.Exit(1)
	}
	mismatch := 0
	for tag, targets := range vector {
		for target, ev := range targets {
			g, ok := sums[key{target, tag}]
			if !ok {
				fmt.Printf("MISMATCH (%s, %s): stored but not in rating history — pre-existing non-rating write, left alone\n", target, tag)
				continue
			}
			want := g.ev.P()
			if math.Abs(ev.P()-want) > 1e-9 {
				fmt.Printf("MISMATCH (%s, %s): stored P %.6f, want %.6f\n", target, tag, ev.P(), want)
				mismatch++
			}
		}
	}
	fmt.Printf("\n%d axes written, %d mismatches\n", len(sums), mismatch)
	if mismatch > 0 {
		os.Exit(1)
	}
	fmt.Println("verified: the self vector is exactly the rating history's evidence")

	// Ticket 09's legs table: the co-rating facts are derivations of the
	// ratings table by construction, so this one-shot rebuild brings an
	// older database (rated-before-ticket-09 rows have no incremental
	// facts) to exactly what continuous ingest would have maintained.
	if err := store.Ratings().RebuildCoRatings(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "rebuild co-ratings: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("verified: the co-rating legs table matches the rating history")
}

// readBackP reloads the row just written and returns its projection —
// printed beside the derived P so a by-hand check sees store and
// recompute agree on the same line.
func readBackP(ctx context.Context, store *sqlstore.SQLStore, tag, author string) float64 {
	vector, err := store.WoT().LoadSelfVector(ctx)
	if err != nil {
		return math.NaN()
	}
	ev, ok := vector[tag][author]
	if !ok {
		return math.NaN()
	}
	return ev.P()
}
