// Package sealedkey wraps a mnemonic in a key derived from a passphrase the
// user chose, so that what sits on disk - a file in the data directory on the
// native tiers, one IndexedDB string on the browser tier - is not the account.
//
// The shape is Argon2id (memory-hard, the current OWASP recommendation for
// passphrases) feeding AES-256-GCM, in a self-describing JSON envelope: the
// KDF parameters travel with the blob so the cost can be raised later without
// invalidating anything already sealed, and so opening a blob never has to
// guess which parameters made its key.
//
// The name needs one disambiguation stated out loud, because this repo already
// uses "seal" for something else: messaging.Sealer and module.Context.Seal
// gift-wrap EVENTS (NIP-59, ADR 0005). Nothing here touches events. This
// package wraps a KEY with a passphrase, and the two can coexist: an account
// whose key is sealed here still gift-wraps its DMs through the Sealer.
//
// Why this lives in Go rather than Dart, per user-testing ticket 05: the
// browser tier is the primary target, and a Dart implementation would be a
// second one to keep in step on the tier that matters most. Argon2 is pure Go
// here (blamka_generic on GOOS=js), so one implementation serves every tier -
// at the generic Blake2b speed on wasm, which is why the cost parameters below
// are measured rather than picked by taste (see BenchmarkSeal).
package sealedkey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

// The envelope's format constants. Version is in the blob so a future format
// (a different KDF, a different AEAD) can be dispatched on instead of failing
// to decrypt and being reported as a wrong password.
const (
	blobVersion   = 1
	kdfArgon2id   = "argon2id"
	domainSeekKey = "hyfae-sealed-key-v1"

	saltSize  = 16
	nonceSize = 12
	keySize   = 32

	// MinPasswordLength is the shortest sealing passphrase this package will
	// accept. The rule lives here rather than in the form widget so the create
	// path, the change-password path and the UI cannot disagree about it: a
	// passphrase that gates a memory-hard KDF is worth little at four
	// characters, and the account it protects is the whole social identity,
	// unrecoverable by anyone else.
	MinPasswordLength = 8
)

// Cost parameters for a newly sealed key, in Argon2's own units.
//
// These are the parameters every fresh account gets; a blob's own parameters
// are what Open reads from the blob.
//
// Measured, not guessed, on an i5-8350U (a modest laptop, deliberately: the
// number that matters is the worst tier's worst realistic machine):
//
//	go test -tags purego -run '^$' -bench Benchmark ./pkg/sealedkey/
//	  Seal 169ms   Open 133ms   <- generic Blake2b, the path GOOS=js/wasm takes
//	go test -count=1 -run '^$' -bench Benchmark ./pkg/sealedkey/
//	  Seal 137ms   Open 108ms   <- blamka_amd64, what the native tiers run
//
// The generic path is what the primary tier pays, so it is the one these
// numbers were chosen against: a sub-second unlock on a laptop-class browser
// tab, on the tier with the least room to absorb a slow KDF. It stays honest
// rather than comfortable - the browser tier runs the engine in its own Worker
// (web/hyfae_worker.js), so the cost is a spinner on a screen the user chose to
// be on, not a frozen page. Raising m is a one-constant change for the next
// account generation, and every blob keeps opening under its own recorded cost.
const (
	// DefaultTime is Argon2's t: passes over the memory block.
	DefaultTime = 2
	// DefaultMemory is Argon2's m, in KiB: 64 MiB. Memory is the axis that
	// buys security against a custom-hardware guess, and the axis a browser
	// tab can still afford.
	DefaultMemory = 64 * 1024
	// DefaultThreads is Argon2's p. One, deliberately: p parallelises the
	// time-memory trade at the cost of requiring p * m memory, wasm workers
	// have little to parallelise over, and p=1 makes the cost the same
	// number on every tier instead of a per-tier surprise.
	DefaultThreads = 1
)

// Ceilings a blob is allowed to declare. Open derives its key with the
// parameters written in the file it was handed, and a hostile file could write
// in a memory request large enough to end the process - which would turn "the
// user typed the wrong password" into "the node crashes". These caps admit
// anything the package has ever produced, with room to raise the defaults
// later, and refuse anything outside that envelope as not-a-key-blob.
const (
	maxTime    = 32
	maxMemory  = 512 * 1024 // KiB: 512 MiB
	maxThreads = 8
	maxKeySize = 64
)

var (
	// ErrWrongPassword is the only thing a caller learns about a failed
	// Open: AES-GCM authentication failed, so either the passphrase derived
	// the wrong key or the bytes were altered. The two cases are deliberately
	// not distinguished - distinguishing them would cost a plaintext check
	// that the AEAD exists to make unnecessary - and neither leaves a key
	// behind.
	ErrWrongPassword = errors.New("sealedkey: wrong passphrase or corrupt blob")

	// ErrEmptyPassword is refused at Seal rather than stored: a sealed key
	// with no passphrase is a plaintext key with extra steps, and the failure
	// would be invisible until somebody's backup leaked.
	ErrEmptyPassword = errors.New("sealedkey: empty passphrase")

	// ErrTooShortPassword reports a passphrase below MinPasswordLength.
	ErrTooShortPassword = errors.New("sealedkey: passphrase too short")
)

// Blob is the sealed form, in exactly the shape it is stored in. Every field
// except CT is public by necessity (the KDF parameters, the salt, the nonce):
// none of them is secret, and GCM needs the nonce in the clear.
type Blob struct {
	Version int    `json:"v"`
	KDF     string `json:"kdf"`
	Time    uint32 `json:"t"`
	Memory  uint32 `json:"m"`
	Threads uint8  `json:"p"`
	KeyLen  uint32 `json:"keyLen"`
	Salt    string `json:"salt"`
	Nonce   string `json:"nonce"`
	CT      string `json:"ct"`
}

// ValidatePassword is the passphrase rule, stated once. It takes the error
// rather than a bool so a caller can surface a sentence instead of a code, and
// it is deliberately not i18n: the message is what the Go side logs, and the
// UI is expected to check the length itself and show its own localised copy.
func ValidatePassword(password string) error {
	if password == "" {
		return ErrEmptyPassword
	}
	if len(password) < MinPasswordLength {
		return fmt.Errorf("%w: at least %d characters", ErrTooShortPassword, MinPasswordLength)
	}
	return nil
}

// Seal turns a mnemonic and a passphrase into the JSON envelope to store.
//
// A fresh salt and a fresh nonce are drawn from crypto/rand per call, so two
// accounts sealed from the same passphrase share nothing, and re-sealing on a
// password change produces a blob with no relation to the old one.
func Seal(mnemonic, password string) (string, error) {
	if mnemonic == "" {
		return "", errors.New("sealedkey: nothing to seal")
	}
	if err := ValidatePassword(password); err != nil {
		return "", err
	}

	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("sealedkey: salt: %w", err)
	}
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("sealedkey: nonce: %w", err)
	}

	key := argon2.IDKey([]byte(password), salt, DefaultTime, DefaultMemory, DefaultThreads, keySize)
	defer zero(key)

	ct, err := encrypt(key, nonce, []byte(mnemonic))
	if err != nil {
		return "", err
	}

	raw, err := json.Marshal(Blob{
		Version: blobVersion,
		KDF:     kdfArgon2id,
		Time:    DefaultTime,
		Memory:  DefaultMemory,
		Threads: DefaultThreads,
		KeyLen:  keySize,
		Salt:    base64.StdEncoding.EncodeToString(salt),
		Nonce:   base64.StdEncoding.EncodeToString(nonce),
		CT:      base64.StdEncoding.EncodeToString(ct),
	})
	if err != nil {
		return "", fmt.Errorf("sealedkey: encode blob: %w", err)
	}
	return string(raw), nil
}

// Open recovers the mnemonic, or reports ErrWrongPassword. Nothing is returned
// on the failure path, and the derived key is zeroed on every path: the point
// of the package is that the passphrase is the only thing standing between the
// bytes on disk and an account, so a failed Open must not leave a partial
// result for a caller to misuse.
func Open(blobJSON, password string) (string, error) {
	blob, key, err := derive(blobJSON, password)
	if err != nil {
		return "", err
	}
	if key == nil {
		// No passphrase at all. Reported as a wrong one rather than as a
		// separate condition: from the caller's side "you gave me nothing" and
		// "you gave me the wrong thing" must not be distinguishable, and the
		// UI that shows one sentence for both is showing the truth.
		return "", ErrWrongPassword
	}
	defer zero(key)

	nonce, err := base64.StdEncoding.DecodeString(blob.Nonce)
	if err != nil {
		return "", fmt.Errorf("sealedkey: decode nonce: %w", err)
	}
	ct, err := base64.StdEncoding.DecodeString(blob.CT)
	if err != nil {
		return "", fmt.Errorf("sealedkey: decode ciphertext: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("sealedkey: aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("sealedkey: gcm: %w", err)
	}
	plain, err := gcm.Open(nil, nonce, ct, []byte(domainSeekKey))
	if err != nil {
		// The one place a wrong passphrase is detected: GCM's tag check. It
		// is constant time in the tag, so this neither confirms nor leaks how
		// close a wrong passphrase was.
		return "", ErrWrongPassword
	}
	return string(plain), nil
}

// Params reports the cost parameters a stored blob declares. It performs no
// key derivation, so it can answer "is this blob cheap enough to be hostile?"
// or "was this sealed under the old cost?" without paying Argon2 first.
func Params(blobJSON string) (time, memory uint32, threads uint8, err error) {
	blob, _, err := derive(blobJSON, "")
	if err != nil {
		return 0, 0, 0, err
	}
	return blob.Time, blob.Memory, blob.Threads, nil
}

// derive parses, validates and pays for the KDF. It is shared by Open and
// Params so the shape checks cannot be done by one caller and forgotten by the
// other. With an empty password it stops after the derivation instead of
// decrypting, which is all Params wants.
func derive(blobJSON, password string) (*Blob, []byte, error) {
	var blob Blob
	if err := json.Unmarshal([]byte(blobJSON), &blob); err != nil {
		return nil, nil, fmt.Errorf("sealedkey: not a sealed-key blob: %w", err)
	}
	if blob.Version != blobVersion {
		return nil, nil, fmt.Errorf("sealedkey: unsupported blob version %d", blob.Version)
	}
	if blob.KDF != kdfArgon2id {
		return nil, nil, fmt.Errorf("sealedkey: unsupported kdf %q", blob.KDF)
	}
	if blob.Salt == "" || blob.Nonce == "" || blob.CT == "" {
		return nil, nil, errors.New("sealedkey: blob is missing a field")
	}
	if blob.Time == 0 || blob.Time > maxTime ||
		blob.Memory == 0 || blob.Memory > maxMemory ||
		blob.Threads == 0 || blob.Threads > maxThreads ||
		blob.KeyLen == 0 || blob.KeyLen > maxKeySize {
		return nil, nil, errors.New("sealedkey: blob declares implausible kdf parameters")
	}
	salt, err := base64.StdEncoding.DecodeString(blob.Salt)
	if err != nil {
		return nil, nil, fmt.Errorf("sealedkey: decode salt: %w", err)
	}

	if password == "" {
		return &blob, nil, nil
	}
	key := argon2.IDKey([]byte(password), salt, blob.Time, blob.Memory, blob.Threads, blob.KeyLen)
	return &blob, key, nil
}

func encrypt(key, nonce, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("sealedkey: aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("sealedkey: gcm: %w", err)
	}
	return gcm.Seal(nil, nonce, plaintext, []byte(domainSeekKey)), nil
}

// zero clears a derived key. It is not a promise about memory a garbage
// collector may have already copied - Go gives no such promise - but it
// shortens the window in which the key of a key that was never used is
// reachable, which is the case a failed unlock creates.
func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
