package identity_test

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/ncryptsec"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// exportPassword clears the sealing package's floor, which the export enforces
// too — see the reason beside ExportEncryptedRequest.
const exportPassword = "an export password"

// exportedKeyHex is the NIP-06 key (m/44'/1237'/0'/0/0) the all-abandon BIP-39
// vector derives, which is what an export of custodyStub{phrase: revealPhrase}
// must contain.
//
// Pinned rather than recomputed on purpose: calling PrivateKeyFromMnemonic here
// would assert that a function agrees with itself. This is a regression lock, not
// external verification — if the derivation moves, this line moves, loudly, in
// review.
const exportedKeyHex = "5f29af3b9676180290e77a4efad265c4c2ff28a5302461f73597fda26bb25731"

type exportResponse struct {
	NCryptsec string `json:"ncryptsec"`
	Reason    string `json:"reason"`
}

func exportEncrypted(t *testing.T, mod module.Module, password string) (exportResponse, error) {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"password": password})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	raw, err := invoke(t, mod, "exportEncrypted", string(payload))
	var out exportResponse
	if raw != nil {
		if uerr := json.Unmarshal(raw, &out); uerr != nil {
			t.Fatalf("decode export response: %v (payload %s)", uerr, raw)
		}
	}
	return out, err
}

// TestExportEncryptedProducesTheAccountsKey is the whole point of the operation:
// the ciphertext opens to *this account's* key, not merely to a key.
func TestExportEncryptedProducesTheAccountsKey(t *testing.T) {
	mod, _, _ := newModule(t, &custodyStub{phrase: revealPhrase, ok: true})

	res, err := exportEncrypted(t, mod, exportPassword)
	if err != nil {
		t.Fatalf("exportEncrypted: %v", err)
	}
	if res.Reason != "" {
		t.Fatalf("export refused with reason %q", res.Reason)
	}
	if !strings.HasPrefix(res.NCryptsec, ncryptsec.HRP+"1") {
		t.Fatalf("got %q, want an %s string", res.NCryptsec, ncryptsec.HRP)
	}

	priv, err := ncryptsec.Decrypt(res.NCryptsec, exportPassword)
	if err != nil {
		t.Fatalf("the export this module just made would not open: %v", err)
	}
	if got := hex.EncodeToString(priv); got != exportedKeyHex {
		t.Errorf("exported key = %s, want %s", got, exportedKeyHex)
	}
	if len(priv) != 32 {
		t.Errorf("exported key is %d bytes, want the 32 raw bytes NIP-49 mandates", len(priv))
	}

	// A wrong password must not open it either — the export is not decoration
	// around a plaintext key.
	if _, err := ncryptsec.Decrypt(res.NCryptsec, "not the export password"); err == nil {
		t.Error("the export opened under a password nobody typed")
	}
}

func TestExportEncryptedRefusesAWeakPassword(t *testing.T) {
	mod, _, logs := newModule(t, &custodyStub{phrase: revealPhrase, ok: true})

	res, err := exportEncrypted(t, mod, "short")
	if err != nil {
		t.Fatalf("a weak password must be a refusal in the payload, not a transport error: %v", err)
	}
	if res.NCryptsec != "" {
		t.Error("a refused export still produced a key")
	}
	if res.Reason != "weak-passphrase" {
		t.Errorf("reason = %q, want weak-passphrase (the word the gate already localises)", res.Reason)
	}
	if strings.Contains(logs.all(), exportPassword) {
		t.Error("the log quoted a password")
	}
}

// TestExportEncryptedRefusesWhereRevealRefuses pins that the two operations share
// a gate. An export path with its own idea of "who may take the key" is how a
// second, weaker door appears beside the one that was reviewed.
func TestExportEncryptedRefusesWhereRevealRefuses(t *testing.T) {
	t.Run("no custody handle", func(t *testing.T) {
		mod, _, _ := newModule(t, nil)
		if _, err := exportEncrypted(t, mod, exportPassword); err == nil {
			t.Error("a host with no custody produced an export")
		}
		if _, err := invoke(t, mod, "reveal", `{}`); err == nil {
			t.Error("reveal answered where export refused, so the two are not one gate")
		}
	})

	t.Run("extension identity", func(t *testing.T) {
		mod, _, _ := newModule(t, &custodyStub{ok: false})
		if _, err := exportEncrypted(t, mod, exportPassword); err == nil {
			t.Error("an extension-backed identity produced an export of a key this device does not hold")
		}
		if _, err := invoke(t, mod, "reveal", `{}`); err == nil {
			t.Error("reveal answered where export refused, so the two are not one gate")
		}
	})
}

// TestExportEncryptedLogsTheActNotTheArtifact mirrors reveal's rule: an act that
// moves key material out of the process belongs in diagnostics, and what moved
// does not.
func TestExportEncryptedLogsTheActNotTheArtifact(t *testing.T) {
	mod, id, logs := newModule(t, &custodyStub{phrase: revealPhrase, ok: true})

	res, err := exportEncrypted(t, mod, exportPassword)
	if err != nil {
		t.Fatalf("exportEncrypted: %v", err)
	}

	line := ""
	for _, l := range logs.text() {
		if strings.Contains(l, "exported") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("the export was not logged as an act:\n%s", logs.all())
	}
	if !strings.Contains(line, "pubkey="+id.Signer.Pubkey()) {
		// The provisioned signer, not the stub's phrase: the log has to name the
		// identity that was live when the key left, which is what a bug report
		// is searched by.
		t.Errorf("the export line did not name the identity:\n%s", line)
	}
	for _, secret := range []string{res.NCryptsec, exportPassword, revealPhrase} {
		if strings.Contains(line, secret) {
			t.Errorf("the export line quoted a secret (%d chars)", len(secret))
		}
	}
	// Word count belongs to reveal, not here: this response carries a key, and a
	// count of words that were never in it would send a reader looking for a
	// phrase this operation never sent.
	if strings.Contains(line, "words=") {
		t.Errorf("the export line carries a word count, which describes nothing it sent:\n%s", line)
	}
}

// TestExportEncryptedLeavesNoSecretAnywhereInTheLog is ticket 02's addition, and
// the reason it exists as its own test rather than as three more lines in the one
// above: the test above reads the line this operation wrote, which is the line its
// author remembers. This one reads everything the process logged during a
// *successful* export — the successful path being the one nobody writes an
// assertion for, since it does not look like a failure from the outside.
//
// That is also why the Flutter side asks for the same property in a guard test
// rather than trusting this one: the secret arrives here in a request payload, and
// the next person to debug this operation will reach for exactly the line that
// prints a payload.
func TestExportEncryptedLeavesNoSecretAnywhereInTheLog(t *testing.T) {
	mod, _, logs := newModule(t, &custodyStub{phrase: revealPhrase, ok: true})

	res, err := exportEncrypted(t, mod, exportPassword)
	if err != nil {
		t.Fatalf("exportEncrypted: %v", err)
	}
	if res.NCryptsec == "" {
		t.Fatal("nothing was exported, so this test would pass without testing anything")
	}

	all := logs.all()
	for _, secret := range []string{exportPassword, revealPhrase, res.NCryptsec, exportedKeyHex} {
		if strings.Contains(all, secret) {
			t.Errorf("the log quoted a secret (%d chars) somewhere in %d lines", len(secret), strings.Count(all, "\n")+1)
		}
	}
	// Non-vacuity, in both directions: the log is not merely empty (which would
	// satisfy every assertion above and mean the act went unrecorded), and the
	// word "password" survives only as the name of the thing, never as its value.
	if !strings.Contains(all, "export") {
		t.Errorf("a successful export left no trace at all:\n%q", all)
	}
}

// TestExportEncryptedIsRegistered keeps the operation visible to the registry walk
// that generates frontend/BACKEND_API.json — an op reachable only from the Go
// struct is invisible to the Dart contract gate that reads that file.
func TestExportEncryptedIsRegistered(t *testing.T) {
	mod, _, _ := newModule(t, &custodyStub{phrase: revealPhrase, ok: true})

	found := false
	for _, op := range mod.(module.Handler).Operations() {
		if op.Name == "exportEncrypted" {
			found = true
		}
	}
	if !found {
		t.Error("exportEncrypted is not in Operations(); frontend/BACKEND_API.json cannot carry an op the registry never announces")
	}
}
