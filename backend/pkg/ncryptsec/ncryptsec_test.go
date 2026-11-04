package ncryptsec

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil/bech32"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
)

// The vector NIP-49 publishes under "Test Data" -> "Decryption": a fixed
// ncryptsec string, the password that opens it, and the key it yields. Pinned
// verbatim from the spec text on 2026-10-28.
//
// This is the only test here that proves interoperability. Everything else
// proves this package agrees with itself, which a format shared with other
// clients needs and which a round-trip alone cannot show.
const (
	vectorEncrypted = "ncryptsec1qgg9947rlpvqu76pj5ecreduf9jxhselq2nae2kghhvd5g7dgjtcxfqtd67p9m0w57lspw8gsq6yphnm8623nsl8xn9j4jdzz84zm3frztj3z7s35vpzmqf6ksu8r89qk5z2zxfmu5gv8th8wclt0h4p"
	vectorPassword  = "nostr"
	vectorKeyHex    = "3501454135014541350145413501453fefb02227e449e57cf4d3a3ce05378683"
)

func TestDecryptNIP49Vector(t *testing.T) {
	got, err := DecryptToHex(vectorEncrypted, vectorPassword)
	if err != nil {
		t.Fatalf("DecryptToHex of the spec vector failed: %v", err)
	}
	if got != vectorKeyHex {
		t.Errorf("spec vector decrypted to the wrong key:\n got %s\nwant %s", got, vectorKeyHex)
	}
}

func TestVectorPlaintextLength(t *testing.T) {
	// Pins the NIP's prose — "32 raw bytes (not hex or bech32 encoded!)" — to
	// the NIP's own bytes. Decrypt does not enforce a length (its comment says
	// why), so this is where the format's actual width gets asserted.
	raw, err := Decrypt(vectorEncrypted, vectorPassword)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if len(raw) != keySize {
		t.Errorf("vector plaintext is %d bytes, want the %d the NIP mandates", len(raw), keySize)
	}
}

func TestVectorLogNIsReported(t *testing.T) {
	got, err := LogN(vectorEncrypted)
	if err != nil {
		t.Fatalf("LogN: %v", err)
	}
	if got != 16 {
		t.Errorf("LogN() = %d, want 16 as the vector's published parameter", got)
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	privKey, err := hex.DecodeString("67dea0ed99ab5841719e556ad119d63eba8b191c1ba667b1f2a271a242e70a5a")
	if err != nil {
		t.Fatal(err)
	}
	enc, err := Encrypt(privKey, "a fine sealing password")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !strings.HasPrefix(enc, HRP+"1") {
		t.Errorf("Encrypt() = %q, want the %q hrp prefix", enc, HRP)
	}

	// The payload before bech32 must be the 91 bytes the NIP states for a
	// 32-byte key; a field added or dropped by accident shows up here first.
	hrp, bits5, err := bech32.DecodeNoLimit(enc)
	if err != nil {
		t.Fatalf("output is not bech32: %v", err)
	}
	if hrp != HRP {
		t.Errorf("hrp = %q, want %q", hrp, HRP)
	}
	raw, err := bech32.ConvertBits(bits5, 5, 8, false)
	if err != nil {
		t.Fatalf("ConvertBits: %v", err)
	}
	if len(raw) != blobSize {
		t.Errorf("payload is %d bytes, want the NIP's %d", len(raw), blobSize)
	}
	if raw[0] != version {
		t.Errorf("version byte = 0x%02x, want 0x%02x", raw[0], version)
	}
	if raw[1] != DefaultLogN {
		t.Errorf("LOG_N byte = %d, want DefaultLogN %d", raw[1], DefaultLogN)
	}

	got, err := Decrypt(enc, "a fine sealing password")
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if hex.EncodeToString(got) != hex.EncodeToString(privKey) {
		t.Errorf("round trip changed the key: got %x", got)
	}
}

func TestEncryptIsNotDeterministic(t *testing.T) {
	// Two exports of the same key under the same password must differ, because
	// both the salt and the nonce are random. If they matched, a user's vault
	// would leak "same key as that other entry" to anyone who can read it.
	privKey, err := hex.DecodeString("67dea0ed99ab5841719e556ad119d63eba8b191c1ba667b1f2a271a242e70a5a")
	if err != nil {
		t.Fatal(err)
	}
	first, err := Encrypt(privKey, "same password")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Encrypt(privKey, "same password")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Error("two exports under the same password are byte-identical; salt or nonce is fixed")
	}
}

func TestWrongPasswordIsDistinctFromMalformed(t *testing.T) {
	enc, err := Encrypt(make([]byte, keySize), "the right password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decrypt(enc, "the wrong password"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: got %v, want ErrWrongPassword", err)
	}
}

func TestMalformedInput(t *testing.T) {
	enc, err := Encrypt(make([]byte, keySize), "the right password")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"empty":           "",
		"not bech32":      "this is not an encrypted key",
		"other hrp":       strings.Replace(enc, HRP+"1", "nsec1", 1),
		"broken checksum": enc[:len(enc)-2] + "qq",
		"truncated":       enc[:len(enc)/2],
		"password as key": vectorPassword,
		"hex key pretend": "350145413501454135014541350145413501453fefb02227e449e57cf4d3a3ce05378683",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Decrypt(in, "the right password")
			if err == nil {
				t.Fatalf("Decrypt(%q) succeeded, want a refusal", in)
			}
			// A truncated or mis-prefixed payload must not arrive as
			// "wrong password": that message sends the user back to retype.
			if errors.Is(err, ErrWrongPassword) {
				t.Errorf("malformed input reported as a wrong password: %v", err)
			}
		})
	}
}

func TestUnsupportedVersionNamesItself(t *testing.T) {
	// Re-emit a legal payload with the older 0x01 version byte. The refusal has
	// to name the version: reported as a wrong password, the user retypes
	// forever against a blob this build simply cannot read.
	raw := make([]byte, blobSize)
	raw[0] = 0x01
	raw[1] = DefaultLogN
	bits5, err := bech32.ConvertBits(raw, 8, 5, true)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := bech32.Encode(HRP, bits5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decrypt(blob, "anything"); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("version 0x01: got %v, want ErrUnsupportedVersion", err)
	}
}

func TestPasswordsMustBeUsable(t *testing.T) {
	privKey := make([]byte, keySize)
	if _, err := Encrypt(privKey, ""); !errors.Is(err, ErrEmptyPassword) {
		t.Errorf("empty password: got %v, want ErrEmptyPassword", err)
	}
	// NIP-49 permits an empty password; this package does not, and the floor it
	// does enforce is sealedkey's, by reference — so this test failing means the
	// two password rules drifted apart, not that a constant was mistyped.
	short := strings.Repeat("a", sealedkey.MinPasswordLength-1)
	if _, err := Encrypt(privKey, short); err == nil {
		t.Errorf("password of %d characters accepted, want refusal below the sealing floor", len(short))
	}
}

func TestKeyMustBeRawBytes(t *testing.T) {
	if _, err := Encrypt(make([]byte, 31), "the right password"); !errors.Is(err, ErrKeyLength) {
		t.Errorf("31-byte key: got %v, want ErrKeyLength", err)
	}
	if _, err := Encrypt(make([]byte, 64), "the right password"); !errors.Is(err, ErrKeyLength) {
		t.Errorf("64-byte key: got %v, want ErrKeyLength", err)
	}
	// Hex-encoded input is the mistake this guard exists for: the NIP says the
	// plaintext is raw bytes, "not hex or bech32 encoded".
	if _, err := Encrypt([]byte(strings.Repeat("a", 64)), "the right password"); !errors.Is(err, ErrKeyLength) {
		t.Error("hex-encoded 64-character key accepted; the NIP mandates raw bytes")
	}
}

func TestCostParameterIsBounded(t *testing.T) {
	// LOG_N above maxLogN is refused at export, and reported as a cost refusal
	// rather than a generic failure, on both paths.
	if _, err := EncryptAtLogN(make([]byte, keySize), "the right password", maxLogN+1); !errors.Is(err, ErrImplausibleLogN) {
		t.Errorf("LOG_N %d: got %v, want ErrImplausibleLogN", maxLogN+1, err)
	}
	// The bound itself must still work, so the guard is not "reject everything".
	enc, err := EncryptAtLogN(make([]byte, keySize), "the right password", maxLogN)
	if err != nil {
		t.Fatalf("LOG_N %d (the bound) refused: %v", maxLogN, err)
	}
	if got, err := LogN(enc); err != nil || got != maxLogN {
		t.Errorf("LogN() = %d, %v; want %d, nil", got, err, maxLogN)
	}
}

// TestDecryptRefusesAHostileLogN is the Decrypt-side twin of
// TestCostParameterIsBounded, which only proves Encrypt refuses to produce a
// high-cost export. Decrypt is the realistic attack surface: a user imports
// an ncryptsec string from a file or clipboard, and that string's LOG_N byte
// is attacker-chosen data, not something this package generated — the same
// reasoning pkg/sealedkey's TestOpenRefusesToPayForHostileParams applies to
// the analogous at-rest format. The test hand-crafts a payload declaring
// LOG_N above maxLogN and asserts Decrypt refuses it immediately, before
// ever calling scrypt, rather than paying the cost (or hanging) first.
func TestDecryptRefusesAHostileLogN(t *testing.T) {
	enc, err := EncryptAtLogN(make([]byte, keySize), "the right password", maxLogN)
	if err != nil {
		t.Fatalf("EncryptAtLogN(maxLogN): %v", err)
	}

	raw, err := decode(enc)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	raw[1] = maxLogN + 1 // the LOG_N byte, per the wire format doc comment

	bits5, err := bech32.ConvertBits(raw, 8, 5, true)
	if err != nil {
		t.Fatalf("bech32 ConvertBits: %v", err)
	}
	hostile, err := bech32.Encode(HRP, bits5)
	if err != nil {
		t.Fatalf("bech32 Encode: %v", err)
	}

	done := make(chan struct{})
	var plain []byte
	var decErr error
	go func() {
		plain, decErr = Decrypt(hostile, "the right password")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Decrypt did not return promptly — it paid the hostile LOG_N's cost instead of refusing first")
	}

	if !errors.Is(decErr, ErrImplausibleLogN) {
		t.Fatalf("Decrypt(hostile LOG_N) = %v, %v; want nil, ErrImplausibleLogN", plain, decErr)
	}
	if errors.Is(decErr, ErrWrongPassword) {
		t.Fatal("a hostile cost parameter was reported as a wrong passphrase")
	}
}

func TestPasswordIsNFKCNormalised(t *testing.T) {
	// NIP-49's normalization case: the decomposed input (U+212B U+2126 U+1E9B
	// U+0323) and its NFKC form (U+00C5 U+03A9 U+1E69) are the same password, so
	// a key exported on a keyboard that composes must open on one that does not.
	//
	// Spelled as escapes on purpose. Written as literals these two constants
	// came out of the editor byte-identical — the source file had already
	// normalized them — and the test passed by agreeing with itself, which is
	// the failure mode the guard below exists to catch.
	const decomposed = "\u212B\u2126\u1E9B\u0323-padding" // 8+ chars: the floor applies here too
	const composed = "\u00C5\u03A9\u1E69-padding"
	if decomposed == composed {
		t.Fatal("the two spellings are byte-identical; the fixture stopped testing anything")
	}
	enc, err := Encrypt(make([]byte, keySize), composed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decrypt(enc, decomposed); err != nil {
		t.Errorf("the decomposed spelling of the same password was refused: %v", err)
	}
}
