package sealedkey

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// The mnemonic is a fixture, not a secret: these tests are about the wrapping,
// and a fixed phrase makes every failure below readable. (It is a valid BIP-39
// vector so nothing here accidentally tests an invalid phrase.)
const fixtureMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

const fixturePassword = "correct horse battery staple"

func mustSeal(t testing.TB, mnemonic, password string) string {
	t.Helper()
	blob, err := Seal(mnemonic, password)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	return blob
}

func TestSealOpenRoundTrip(t *testing.T) {
	blob := mustSeal(t, fixtureMnemonic, fixturePassword)

	got, err := Open(blob, fixturePassword)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got != fixtureMnemonic {
		t.Fatalf("unsealed to %q, want the original mnemonic", got)
	}
}

// TestOpenWrongPasswordYieldsNoKey is ticket 05's first demanded test: a wrong
// passphrase cannot read the sealed bytes, and cannot produce anything a caller
// could turn into a signer. Both halves matter - an Open that returned partial
// plaintext plus an error would leave a caller with something to misuse.
func TestOpenWrongPasswordYieldsNoKey(t *testing.T) {
	blob := mustSeal(t, fixtureMnemonic, fixturePassword)

	for _, wrong := range []string{
		"",
		"short",                        // below MinPasswordLength
		"Correct horse battery stapl4", // one character off, same length
		fixturePassword + " ",          // a trailing space typed on a phone
		"correct horse battery stapl4",
	} {
		got, err := Open(blob, wrong)
		if !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("Open with %q: err = %v, want ErrWrongPassword", wrong, err)
		}
		if got != "" {
			t.Fatalf("Open with %q returned %q alongside the error", wrong, got)
		}
		if strings.Contains(got, fixtureMnemonic) {
			t.Fatalf("Open with %q leaked the mnemonic", wrong)
		}
	}
}

// TestSealIsSaltedAndNonced: two accounts sealed from the same passphrase and
// the same key must share nothing on disk, or one leaked blob says the other
// can be opened with the same passphrase.
func TestSealIsSaltedAndNonced(t *testing.T) {
	first := mustSeal(t, fixtureMnemonic, fixturePassword)
	second := mustSeal(t, fixtureMnemonic, fixturePassword)

	if first == second {
		t.Fatal("two seals of identical inputs produced identical blobs")
	}
	var b1, b2 Blob
	if err := json.Unmarshal([]byte(first), &b1); err != nil {
		t.Fatalf("decode first: %v", err)
	}
	if err := json.Unmarshal([]byte(second), &b2); err != nil {
		t.Fatalf("decode second: %v", err)
	}
	if b1.Salt == b2.Salt {
		t.Fatal("salt reused across seals")
	}
	if b1.Nonce == b2.Nonce {
		t.Fatal("nonce reused across seals")
	}
	if b1.CT == b2.CT {
		t.Fatal("ciphertext identical across seals of the same key")
	}
	// And both still open: sharing nothing is only a property worth having if
	// both are readable.
	for i, blob := range []string{first, second} {
		got, err := Open(blob, fixturePassword)
		if err != nil {
			t.Fatalf("Open(%d): %v", i, err)
		}
		if got != fixtureMnemonic {
			t.Fatalf("Open(%d) = %q", i, got)
		}
	}
}

// TestSealRejectsWeakPassphrases keeps the rule in one place: the Go side
// refuses what the UI should never have submitted, so a caller that skips the
// form check still cannot store a key behind "1234567".
func TestSealRejectsWeakPassphrases(t *testing.T) {
	if _, err := Seal(fixtureMnemonic, ""); !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("empty passphrase: err = %v, want ErrEmptyPassword", err)
	}
	tooShort := strings.Repeat("a", MinPasswordLength-1)
	if _, err := Seal(fixtureMnemonic, tooShort); !errors.Is(err, ErrTooShortPassword) {
		t.Fatalf("%d-char passphrase: err = %v, want ErrTooShortPassword", len(tooShort), err)
	}
	exact := strings.Repeat("a", MinPasswordLength)
	if _, err := Seal(fixtureMnemonic, exact); err != nil {
		t.Fatalf("exactly-minimum passphrase rejected: %v", err)
	}
}

func TestSealRejectsEmptyMnemonic(t *testing.T) {
	if _, err := Seal("", fixturePassword); err == nil {
		t.Fatal("Seal accepted an empty mnemonic")
	}
}

// TestBlobCarriesNoSecrets is the property the whole ticket exists for: the
// bytes written to disk are not the account. It also pins that everything the
// envelope needs in order to be openable is public and decodable - a "secret"
// stored in the blob would be a field Open could not survive without, and a
// format that accidentally leaked the phrase into a field name would pass a
// ciphertext-only check.
func TestBlobCarriesNoSecrets(t *testing.T) {
	blob := mustSeal(t, fixtureMnemonic, fixturePassword)

	if strings.Contains(blob, "abandon") {
		t.Fatal("the sealed blob contains the mnemonic in the clear")
	}
	if strings.Contains(blob, fixturePassword) {
		t.Fatal("the sealed blob contains the passphrase")
	}
	var b Blob
	if err := json.Unmarshal([]byte(blob), &b); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for name, val := range map[string]string{"salt": b.Salt, "nonce": b.Nonce, "ct": b.CT} {
		raw, err := base64.StdEncoding.DecodeString(val)
		if err != nil {
			t.Fatalf("%s is not base64: %v", name, err)
		}
		if len(raw) == 0 {
			t.Fatalf("%s is empty", name)
		}
	}
	if b.KDF != kdfArgon2id || b.Version != blobVersion {
		t.Fatalf("blob declares kdf %q version %d", b.KDF, b.Version)
	}
	if b.Time != DefaultTime || b.Memory != DefaultMemory || b.Threads != DefaultThreads {
		t.Fatalf("blob declares cost t=%d m=%d p=%d, want the package defaults t=%d m=%d p=%d",
			b.Time, b.Memory, b.Threads, DefaultTime, DefaultMemory, DefaultThreads)
	}
}

// TestOpenRejectsTampering covers the other half of "wrong password": an
// edited file must not decrypt to something that merely looks like a mnemonic.
func TestOpenRejectsTampering(t *testing.T) {
	blob := mustSeal(t, fixtureMnemonic, fixturePassword)

	var b Blob
	if err := json.Unmarshal([]byte(blob), &b); err != nil {
		t.Fatalf("decode: %v", err)
	}

	tamper := func(mutate func(*Blob)) string {
		var edited Blob
		if err := json.Unmarshal([]byte(blob), &edited); err != nil {
			t.Fatalf("decode: %v", err)
		}
		mutate(&edited)
		raw, err := json.Marshal(edited)
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		return string(raw)
	}

	flip := func(s string) string {
		raw, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		raw[0] ^= 0x01
		return base64.StdEncoding.EncodeToString(raw)
	}

	cases := map[string]func(*Blob){
		"ciphertext bit flipped": func(x *Blob) { x.CT = flip(x.CT) },
		"nonce bit flipped":      func(x *Blob) { x.Nonce = flip(x.Nonce) },
		"salt bit flipped":       func(x *Blob) { x.Salt = flip(x.Salt) }, // wrong key, so the tag fails
		"ciphertext truncated":   func(x *Blob) { x.CT = x.CT[:len(x.CT)-4] },
		"ciphertext dropped":     func(x *Blob) { x.CT = "" },
	}
	for name, mutate := range cases {
		got, err := Open(tamper(mutate), fixturePassword)
		if err == nil {
			t.Fatalf("%s: Open succeeded and returned %q", name, got)
		}
		if got != "" {
			t.Fatalf("%s: Open returned %q alongside the error", name, got)
		}
	}
}

// TestOpenRefusesToPayForHostileParams is why the ceilings exist. Open derives
// with the parameters written in the file it was handed, so without a cap a
// planted blob could ask for enough memory to end the process - turning a wrong
// passphrase into a crash, which is the one failure mode a locked key must not
// have. The test asserts the refusal is fast and specific, not a memory
// exhaustion: a hung test would be the bug.
func TestOpenRefusesToPayForHostileParams(t *testing.T) {
	blob := mustSeal(t, fixtureMnemonic, fixturePassword)

	hostile := func(mutate func(*Blob)) string {
		var b Blob
		if err := json.Unmarshal([]byte(blob), &b); err != nil {
			t.Fatalf("decode: %v", err)
		}
		mutate(&b)
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		return string(raw)
	}

	cases := map[string]struct {
		blob   string
		wants  string
		reason string
	}{
		"memory beyond the cap": {
			blob:   hostile(func(b *Blob) { b.Memory = maxMemory + 1 }),
			wants:  "implausible",
			reason: "a planted blob must not be able to ask for more memory than the process can survive",
		},
		"time beyond the cap": {
			blob:   hostile(func(b *Blob) { b.Time = maxTime + 1 }),
			wants:  "implausible",
			reason: "the same, on the axis a slow hash pays for",
		},
		"threads beyond the cap": {
			blob:   hostile(func(b *Blob) { b.Threads = maxThreads + 1 }),
			wants:  "implausible",
			reason: "threads multiply memory by threads",
		},
		"zero memory": {
			blob:   hostile(func(b *Blob) { b.Memory = 0 }),
			wants:  "implausible",
			reason: "a zero-cost KDF is no KDF",
		},
		"unknown kdf": {
			blob:   hostile(func(b *Blob) { b.KDF = "scrypt" }),
			wants:  "unsupported kdf",
			reason: "opening a KDF this package cannot describe must not be attempted",
		},
		"future version": {
			blob:   hostile(func(b *Blob) { b.Version = blobVersion + 1 }),
			wants:  "unsupported blob version",
			reason: "a format we do not understand is not a locked key",
		},
	}

	for name, tc := range cases {
		_, err := Open(tc.blob, fixturePassword)
		if err == nil {
			t.Fatalf("%s (%s): Open accepted the blob", name, tc.reason)
		}
		if !strings.Contains(err.Error(), tc.wants) {
			t.Fatalf("%s: err = %v, want it to say %q", name, err, tc.wants)
		}
		if errors.Is(err, ErrWrongPassword) {
			t.Fatalf("%s: a format problem was reported as a wrong passphrase (%s)", name, tc.reason)
		}
	}

	if _, err := Open("this is not json", fixturePassword); err == nil {
		t.Fatal("Open accepted a non-JSON blob")
	} else if errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a plaintext file was reported as a wrong passphrase: %v", err)
	}
}

func TestParamsReportsDeclaredCost(t *testing.T) {
	blob := mustSeal(t, fixtureMnemonic, fixturePassword)

	time, memory, threads, err := Params(blob)
	if err != nil {
		t.Fatalf("Params: %v", err)
	}
	if time != DefaultTime || memory != DefaultMemory || threads != DefaultThreads {
		t.Fatalf("Params = t=%d m=%d p=%d, want the defaults", time, memory, threads)
	}
	// Params must not need the passphrase: it reports the shape, never the key.
	if _, _, _, err := Params(blob); err != nil {
		t.Fatalf("Params is expected to work without any passphrase: %v", err)
	}
}

// BenchmarkSeal is the measurement the cost parameters above are chosen by, and
// the reason it lives in the tree rather than in a scratch file: the browser
// tier compiles Argon2 to the generic Blake2b path, so the figure that decides
// whether an unlock feels instant there is reproducible on any dev machine with
//
//	go test -tags purego -run '^$' -bench BenchmarkSeal ./pkg/sealedkey/
//
// (-tags purego forces blamka_generic, the same code GOOS=js/wasm gets, while
// the default run reports the amd64 assembly path the native tiers use).
func BenchmarkSeal(b *testing.B) {
	password := fixturePassword
	for b.Loop() {
		if _, err := Seal(fixtureMnemonic, password); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkOpen measures the unlock the user waits for; Seal also pays the KDF,
// so the two together are the create-account delay and the launch delay.
func BenchmarkOpen(b *testing.B) {
	blob := mustSeal(b, fixtureMnemonic, fixturePassword)
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Open(blob, fixturePassword); err != nil {
			b.Fatal(err)
		}
	}
}
