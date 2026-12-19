package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

func TestSignedFileEnrollmentFlow(t *testing.T) {
	master, _ := identity.Generate()
	device, _ := identity.Generate()
	env := map[string]string{
		"HYFAE_MASTER_MNEMONIC": master.Mnemonic,
		"HYFAE_DEVICE_MNEMONIC": device.Mnemonic,
	}
	getenv := func(key string) string { return env[key] }
	dir := t.TempDir()
	proofPath := filepath.Join(dir, "proof.json")
	if err := run([]string{"proof", "-family", master.Signer.Pubkey(), "-device-id", "pc", "-out", proofPath}, getenv, &bytes.Buffer{}); err != nil {
		t.Fatalf("proof: %v", err)
	}
	listPath := filepath.Join(dir, "list.json")
	if err := run([]string{"enroll", "-proof", proofPath, "-out", listPath}, getenv, &bytes.Buffer{}); err != nil {
		t.Fatalf("enroll: %v", err)
	}
	var evt nostr.Event
	raw := readFile(t, listPath)
	if err := json.Unmarshal(raw, &evt); err != nil {
		t.Fatal(err)
	}
	list, err := family.ParseDeviceList(evt)
	if err != nil {
		t.Fatalf("signed roster invalid: %v", err)
	}
	proof := list.Members[device.Signer.Pubkey()].Proof
	if !proof.CheckID() {
		t.Fatal("device proof missing or malformed")
	}
	var out bytes.Buffer
	if err := run([]string{"verify", "-list", listPath, "-device", device.Signer.Pubkey()}, getenv, &out); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if out.String() == "" {
		t.Fatal("verify printed no roster summary")
	}
	revokePath := filepath.Join(dir, "revoked.json")
	if err := run([]string{"revoke", "-device", device.Signer.Pubkey(), "-current-list", listPath, "-out", revokePath}, getenv, &bytes.Buffer{}); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if err := run([]string{"verify", "-list", revokePath, "-device", device.Signer.Pubkey()}, getenv, &bytes.Buffer{}); err == nil {
		t.Fatal("revoked device still verifies as active")
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
