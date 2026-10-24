package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// logSecretMarker stands in for a passphrase, a phrase, or an envelope: any
// string that must not appear in a log line. It is distinctive rather than
// realistic so a failure prints something obvious.
const logSecretMarker = "MARKER-MUST-NOT-REACH-A-LOG"

// TestRedactedConfigBlanksEverySecretStringField is the ratchet the redaction
// depends on. It does not enumerate the secret fields — it walks
// engineConfigSpec and asserts that every string field either is blanked or is
// on the named allowlist, so a future field that carries a secret fails here
// until somebody either blanks it or argues, in a reviewable diff, that
// printing it is fine.
//
// This matters more than it did before user-testing ticket 05: hy_init logs the
// config on both tiers, and the config now carries the passphrase that gates a
// memory-hard key. A leak there is not a theoretical one — the native export
// printed the raw string until this ticket.
func TestRedactedConfigBlanksEverySecretStringField(t *testing.T) {
	spec := reflect.TypeOf(engineConfigSpec{})
	if spec.NumField() == 0 {
		t.Fatal("engineConfigSpec has no fields to check")
	}
	checked := 0

	for i := 0; i < spec.NumField(); i++ {
		field := spec.Field(i)
		if field.Type.Kind() != reflect.String || logSafeConfigStrings[field.Name] {
			continue
		}
		checked++

		t.Run(field.Name, func(t *testing.T) {
			var config engineConfigSpec
			reflect.ValueOf(&config).Elem().Field(i).SetString(logSecretMarker)
			raw, err := json.Marshal(config)
			if err != nil {
				t.Fatalf("encode fixture: %v", err)
			}
			if !strings.Contains(string(raw), logSecretMarker) {
				t.Fatalf("fixture for %s does not carry the marker, so this test would pass vacuously", field.Name)
			}

			redacted := redactedConfigJSON(string(raw))
			if strings.Contains(redacted, logSecretMarker) {
				t.Fatalf("redactedConfigJSON logged %s verbatim: %s", field.Name, redacted)
			}
		})
	}

	// The four account fields must actually be exercised, or a rename that
	// dropped one from the blanking list while also dropping it from the struct
	// would shrink this test in silence.
	if checked < 4 {
		t.Fatalf("only %d string fields were checked; the account fields (mnemonic, password, restore, sealedKey) should all be here", checked)
	}
}

// TestLogSafeAllowlistNamesRealFields stops the allowlist from going stale: a
// field renamed in the struct but left here would both stop protecting anything
// and keep the renamed field out of the check above.
func TestLogSafeAllowlistNamesRealFields(t *testing.T) {
	spec := reflect.TypeOf(engineConfigSpec{})
	for name := range logSafeConfigStrings {
		if _, found := spec.FieldByName(name); !found {
			t.Fatalf("logSafeConfigStrings names %s, which engineConfigSpec no longer has", name)
		}
	}
}

// TestRedactedConfigKeepsWhatADiagnosisNeeds: a redaction that blanked the data
// directory and the DSN would make the log line it exists to protect useless,
// so the useful half has to be asserted too, not merely assumed.
func TestRedactedConfigKeepsWhatADiagnosisNeeds(t *testing.T) {
	raw, err := json.Marshal(engineConfigSpec{
		DataDir:      "/var/lib/hyfae",
		DbDsn:        "file:hyfae_v3.db?vfs=opfs",
		IdentityMode: "extension",
		Pubkey:       "32-char-hex-here",
		Password:     logSecretMarker,
	})
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	var redacted engineConfigSpec
	if err := json.Unmarshal([]byte(redactedConfigJSON(string(raw))), &redacted); err != nil {
		t.Fatalf("decode redacted: %v", err)
	}
	if redacted.DataDir != "/var/lib/hyfae" || redacted.DbDsn == "" || redacted.IdentityMode != "extension" || redacted.Pubkey == "" {
		t.Fatalf("redaction blanked the diagnostic fields: %+v", redacted)
	}
	if redacted.Password != "" {
		t.Fatalf("password survived redaction: %q", redacted.Password)
	}
}

// TestRedactedConfigDoesNotEchoAnUnparseableConfig covers the branch the
// doc comment promises: an input that will not parse is not a config, and its
// text is exactly what must not reach the log.
func TestRedactedConfigDoesNotEchoAnUnparseableConfig(t *testing.T) {
	hostile := `{"password": "` + logSecretMarker + `" this is not json`
	if got := redactedConfigJSON(hostile); got != "<unparseable>" {
		t.Fatalf("got %q, want the placeholder", got)
	}
	if strings.Contains(redactedConfigJSON(hostile), logSecretMarker) {
		t.Fatal("the unparseable branch echoed its input")
	}
}
