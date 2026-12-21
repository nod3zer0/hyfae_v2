//go:build !js

package main

func hyfaedExistingSlots(dataDir string) ([]Slot, error) {
	return newFileKeyStore(dataDir).Slots()
}
