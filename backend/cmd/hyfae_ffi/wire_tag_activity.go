package main

import (
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// tagActivityAtlas adapts the store to the network package's durable
// tag-activity seam (network-resilience ticket 02). The type assertion
// is nil-safe by construction — SQLStore is the only repository.Store
// implementation — but the adapter exists so the seed call site reads
// as a policy ("if there is an atlas, seed from it") rather than a
// dependency ("the store is an atlas").
func tagActivityAtlas(store repository.Store) network.TagActivityAtlas {
	if ta, ok := store.(interface {
		TagActivity() repository.TagActivityRepository
	}); ok {
		return ta.TagActivity()
	}
	return nil
}

// Compile-time proof that repository's interface is the network seam:
// no adapter boilerplate would be safe without it.
var _ network.TagActivityAtlas = repository.TagActivityRepository(nil)
