//go:build js

package main

// The headless daemon does not run in the browser; the stub keeps the shared
// composition root compilable without inventing an OPFS enrollment path.
func hyfaedExistingSlots(string) ([]Slot, error) { return nil, nil }
