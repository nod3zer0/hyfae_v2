// Command hyffamily moves enrollment proofs and rosters as signed JSON files.
// Secrets arrive through environment variables, never command-line arguments.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, getenv func(string) string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hyffamily proof|enroll|revoke|verify [flags]")
	}
	switch args[0] {
	case "proof":
		fs := flag.NewFlagSet("proof", flag.ContinueOnError)
		familyID := fs.String("family", "", "social family pubkey")
		deviceID := fs.String("device-id", "node", "operator-chosen device label")
		version := fs.Uint64("version", 1, "roster version this proof enrolls into")
		out := fs.String("out", "", "proof JSON output (default stdout)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *familyID == "" {
			return fmt.Errorf("proof: -family is required")
		}
		device, err := identity.RestoreMnemonic(getenv("HYFAE_DEVICE_MNEMONIC"))
		if err != nil {
			return fmt.Errorf("proof: HYFAE_DEVICE_MNEMONIC: %w", err)
		}
		proof, err := family.NewDeviceProofForFamily(*familyID, device.Signer, *deviceID, *version, time.Now())
		if err != nil {
			return err
		}
		return writeJSON(*out, stdout, proof)
	case "enroll", "revoke":
		fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
		proofPath := fs.String("proof", "", "device proof JSON")
		currentPath := fs.String("current-list", "", "current roster JSON")
		device := fs.String("device", "", "device pubkey to revoke")
		out := fs.String("out", "", "new roster JSON (default stdout)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		master, err := identity.RestoreMnemonic(getenv("HYFAE_MASTER_MNEMONIC"))
		if err != nil {
			return fmt.Errorf("%s: HYFAE_MASTER_MNEMONIC: %w", args[0], err)
		}
		current, err := readCurrentList(*currentPath)
		if err != nil {
			return err
		}
		var next *family.DeviceList
		if args[0] == "enroll" {
			if *proofPath == "" {
				return fmt.Errorf("enroll: -proof is required")
			}
			var proof nostr.Event
			if err := readJSON(*proofPath, &proof); err != nil {
				return err
			}
			next, err = family.EnrollWithProof(master.Signer, proof, current, time.Now())
		} else {
			if *device == "" {
				return fmt.Errorf("revoke: -device is required")
			}
			next, err = family.Revoke(master.Signer, current, *device, time.Now())
		}
		if err != nil {
			return err
		}
		return writeJSON(*out, stdout, next.Event)
	case "verify":
		fs := flag.NewFlagSet("verify", flag.ContinueOnError)
		listPath := fs.String("list", "", "roster JSON")
		device := fs.String("device", "", "device pubkey that must be active")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *listPath == "" {
			return fmt.Errorf("verify: -list is required")
		}
		var evt nostr.Event
		if err := readJSON(*listPath, &evt); err != nil {
			return err
		}
		list, err := family.ParseDeviceList(evt)
		if err != nil {
			return err
		}
		if *device != "" {
			directory := family.NewDirectory()
			if _, err := directory.Apply(evt); err != nil {
				return err
			}
			if !directory.ActiveMember(list.Family, *device) {
				return fmt.Errorf("verify: %s is not active in %s", *device, list.Family)
			}
		}
		_, err = fmt.Fprintf(stdout, "family=%s version=%d active=%d\n", list.Family, list.Version, len(list.ActiveDeviceIDs()))
		return err
	default:
		return fmt.Errorf("hyffamily: unknown command %q", args[0])
	}
}

func readCurrentList(path string) (*family.DeviceList, error) {
	if path == "" {
		return nil, nil
	}
	var evt nostr.Event
	if err := readJSON(path, &evt); err != nil {
		return nil, err
	}
	return family.ParseDeviceList(evt)
}

func readJSON(path string, into any) error {
	bytes, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(bytes, into)
}

func writeJSON(path string, stdout io.Writer, value any) error {
	bytes, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	bytes = append(bytes, '\n')
	if path == "" {
		_, err = stdout.Write(bytes)
		return err
	}
	return os.WriteFile(path, bytes, 0o600)
}
