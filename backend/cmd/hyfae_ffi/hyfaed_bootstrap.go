package main

import (
	"fmt"
	"os"

	"golang.org/x/term"
)

const defaultHyfaedDataDir = "./hyfaed-data"

// loadHyfaedEnrollmentConfig makes the copied first-proof command standalone.
// A supplied config keeps its explicit meaning; without one, the first run
// creates a device slot and later runs unlock the same slot.
func loadHyfaedEnrollmentConfig(path string) (engineConfigSpec, error) {
	if path != "" {
		return loadHyfaedConfig(path)
	}
	slots, err := hyfaedExistingSlots(defaultHyfaedDataDir)
	if err != nil {
		return engineConfigSpec{}, fmt.Errorf("hyfaed: inspect device slots: %w", err)
	}
	create := len(slots) == 0
	password := os.Getenv("HYFAED_PASSWORD")
	if password == "" {
		password, err = promptHyfaedDevicePassword(create)
		if err != nil {
			return engineConfigSpec{}, err
		}
	}
	return engineConfigSpec{
		DataDir: defaultHyfaedDataDir, CreateAccount: create, Password: password,
	}, nil
}

func promptHyfaedDevicePassword(create bool) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", fmt.Errorf("hyfaed: set HYFAED_PASSWORD for non-interactive enrollment")
	}
	prompt := "Hyfae device password: "
	if create {
		prompt = "Choose a new hyfaed device password: "
	}
	fmt.Fprint(os.Stderr, prompt)
	first, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("hyfaed: read device password: %w", err)
	}
	if len(first) == 0 {
		return "", fmt.Errorf("hyfaed: device password cannot be empty")
	}
	if !create {
		return string(first), nil
	}
	fmt.Fprint(os.Stderr, "Confirm device password: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("hyfaed: confirm device password: %w", err)
	}
	if string(first) != string(second) {
		return "", fmt.Errorf("hyfaed: device passwords do not match")
	}
	return string(first), nil
}
