//go:build !js

package post

// ingestSessionBudget on the native tiers: the node IS the archive, the
// full batch is the shape every native surface assumes.
const ingestSessionBudget = 100
