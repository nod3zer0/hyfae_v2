package main

// buildStamp names the engine binary that is actually loaded. It is set
// by the Makefile with -X; a hand-run `go build` keeps the dev fallback,
// which is itself diagnostic: "the Flutter bundle does not carry the
// library I just edited" is a build-system bug, not a network bug.
var buildStamp = "dev"
