package main

import "encoding/json"

// redactedConfigJSON renders an init config for logging with every
// account-bearing field blanked: mnemonic (the legacy plaintext key), password
// (the sealing passphrase), restore (a recovery phrase being typed in),
// sealedKey (the envelope), and ncryptsec with ncryptsecPassword (an encrypted
// backup being imported and the password that opens it).
//
// The identity is never logged — that is pkg/v3/identity's own contract, and
// identity_js.go has honoured it since it was written. What user-testing ticket
// 05 added is a second secret in the same config, and one call site that had
// never needed this function: main.go's hy_init printed the raw config on the
// native tier, harmless while the only field a native host sent was a data
// directory, and a passphrase printed on every boot once the account screens
// existed. So the redaction lives here, build-tag-free, and both tiers call it —
// the wasm tier already did, main.go does now.
//
// Parsing through engineConfigSpec rather than doing string surgery is what
// makes this hold for the next field too, and config_log_test.go is the
// enforcement: it walks every string field of the struct and fails on any that
// is neither blanked here nor on the named allowlist below. A field added
// without a decision about which list it belongs on is a failing test, not a log
// line.
//
// An unparseable config logs as "<unparseable>" rather than as its own text: the
// point of the function is that nothing unvetted reaches the log, and a config
// that will not parse into the struct is by definition not vetted by it.
// (InitEngine's own unmarshal ignores the error and boots on a zero config, so
// that case is reported by the engine itself, separately from this line.)
func redactedConfigJSON(configStr string) string {
	var config engineConfigSpec
	if err := json.Unmarshal([]byte(configStr), &config); err != nil {
		return "<unparseable>"
	}
	config.Mnemonic = ""
	config.Password = ""
	config.Restore = ""
	config.SealedKey = ""
	// An encrypted key and the words that open it. The encryption is not a reason
	// to log either one: the scrypt cost that makes the blob slow to brute-force
	// is chosen by whoever exported it, and the log line would be handing out the
	// other half of the pair.
	config.Ncryptsec = ""
	config.NcryptsecPassword = ""
	redacted, err := json.Marshal(config)
	if err != nil {
		return "<unrenderable>"
	}
	return string(redacted)
}

// logSafeConfigStrings are the engineConfigSpec string fields that may survive
// into a log line, because they locate a thing rather than unlock it: a path, a
// DSN, the identity mode, and public keys (public by definition — the account
// selector is the pubkey the locked picker already shows, multi-account ticket
// 02's decision 1 — and a relay's own log would name it anyway). Anything else
// that is a string is treated as a secret until somebody argues otherwise here,
// in a diff a reviewer sees.
var logSafeConfigStrings = map[string]bool{
	"DataDir":       true,
	"DbDsn":         true,
	"IdentityMode":  true,
	"Pubkey":        true,
	"AccountPubkey": true,
	// BlossomServer is a public mirror URL the operator configured and
	// every peer reading the post's imeta learns anyway (tickets 06/07)
	// — a locator, not a secret.
	"BlossomServer": true,
}
