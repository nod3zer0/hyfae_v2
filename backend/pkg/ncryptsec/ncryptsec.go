// Package ncryptsec implements NIP-49: a Nostr private key encrypted under a
// password, bech32-encoded behind the `ncryptsec` prefix.
//
// This is the *export* format, and the distinction from pkg/sealedkey is the
// reason this is a separate package rather than a second function in that one.
// sealedkey's envelope is the at-rest form: it is re-seated on every
// identity.changePassword (ADR 0037), so a copy of it in a password manager
// goes stale the moment the user changes their passphrase — silently, with the
// user believing they hold a backup. An ncryptsec is sealed under its own
// password, made once at export and never rotated underneath the owner, so the
// copy the user keeps cannot go stale behind their back. The two formats
// therefore coexist on purpose: one is what the device stores, the other is
// what the person keeps.
//
// The second reason is interop. `ncryptsec` is a format other Nostr clients
// import; sealedkey is a format only this app reads. An exported key that only
// hyfae can open is a backup with one point of failure and no way to leave.
//
// Wire format (NIP-49, 91 bytes before bech32):
//
//	concat(VERSION_NUMBER, LOG_N, SALT, NONCE, ASSOCIATED_DATA, CIPHERTEXT)
//
// with scrypt(password NFKC-normalised, salt, log_n=LOG_N, r=8, p=1) → 32 bytes
// as the key, XChaCha20-Poly1305 as the AEAD, ASSOCIATED_DATA the one-byte
// key-security byte passed as AAD, and bech32 over the whole thing with hrp
// "ncryptsec".
//
// Why Go and not Dart: ADR 0037's rule, that anything touching key bytes runs
// one implementation across the browser tier and the native tiers rather than
// two assertions about the same bytes. scrypt and XChaCha20-Poly1305 are both
// pure Go here, so the wasm tier gets this at generic speed, as it does Argon2.
package ncryptsec

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/btcsuite/btcd/btcutil/bech32"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/scrypt"
	"golang.org/x/text/unicode/norm"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
)

const (
	// HRP is the bech32 human-readable part NIP-49 reserves for this format.
	HRP = "ncryptsec"

	// version is VERSION_NUMBER in the current NIP-49 text. A blob carrying
	// anything else is refused by name rather than failing the AEAD and being
	// reported as a wrong password — the same reason sealedkey dispatches on
	// version instead of guessing (see its package comment).
	version byte = 0x02

	saltSize    = 16
	nonceSize   = 24
	keySize     = 32
	securityLen = 1
	blobSize    = 1 + 1 + saltSize + nonceSize + securityLen + keySize + 16 // 91, tag included

	// scryptR and scryptP are fixed by the NIP; only LOG_N is the caller's
	// (and the blob's) choice.
	scryptR = 8
	scryptP = 1

	// DefaultLogN is what a fresh export gets: N=65536, 64 MiB and roughly
	// 100 ms per the NIP's own table, which lands beside sealedkey's measured
	// Argon2id cost (137-169 ms, ADR 0037) — an export should not cost
	// noticeably more than the unlock the user just paid for. The browser
	// tier's cost is not measured here and is expected to be worse, as it is
	// for Argon2's generic Blake2b path.
	DefaultLogN byte = 16

	// maxLogN bounds what this package will derive, as a denial-of-service
	// guard rather than a format rule: the NIP's own table reaches 4 GiB at
	// LOG_N=22, and an imported blob's parameters are attacker-chosen data, not
	// a config file. A legitimately harder blob is therefore refused, which is
	// the intended trade — the number is named so raising it is a decision.
	maxLogN byte = 20

	// keySecurityByte is NIP-49's KEY_SECURITY_BYTE, recorded *about the key*
	// so a future reader of the blob knows what it survived. The three values
	// mean: 0x00 the key is known to have been handled insecurely, 0x01 it has
	// not been, 0x02 the client does not track this.
	//
	// hyfae writes 0x00, and the reason is the app's own behaviour rather than
	// caution for its own sake: the recovery screen offers an unencrypted
	// copy-to-clipboard of the mnemonic (frontend/lib/src/app/
	// recovery_phrase_screen.dart, the button beside which this export is
	// being added), and the mnemonic is the same secret as the key. ADR 0037
	// additionally records that an open account holds the phrase in RAM for
	// the engine's lifetime. 0x01 would be a claim this client cannot support,
	// and 0x02 ("does not track") is less true — the copy button is pressed or
	// it is not, and nothing remembers which. A field whose only job is
	// honesty is not the place to round up.
	keySecurityByte byte = 0x00
)

var (
	// ErrMalformed reports input that is not an ncryptsec string at all: wrong
	// prefix, bad checksum, or a payload that is not 91 bytes. Distinct from
	// ErrWrongPassword because a screen that tells someone they mistyped their
	// password when the file is corrupt sends them back to try again forever.
	ErrMalformed = errors.New("ncryptsec: not a valid ncryptsec string")

	// ErrWrongPassword reports a well-formed blob that will not open under this
	// password. The AEAD tag is what decides it; nothing here guesses.
	ErrWrongPassword = errors.New("ncryptsec: wrong password or corrupt ciphertext")

	// ErrUnsupportedVersion reports a blob whose version byte this package does
	// not implement. NIP-49 defines 0x02; implementations that emitted the
	// earlier 0x01 will land here, and get a sentence naming the version
	// instead of a wrong-password message.
	ErrUnsupportedVersion = errors.New("ncryptsec: unsupported ncryptsec version")

	// ErrImplausibleLogN reports a derivation cost beyond maxLogN.
	ErrImplausibleLogN = errors.New("ncryptsec: implausible scrypt cost parameter")

	// ErrKeyLength reports a private key that is not 32 raw bytes. The NIP is
	// explicit that the plaintext is raw bytes, "not hex or bech32 encoded".
	ErrKeyLength = errors.New("ncryptsec: private key must be 32 raw bytes")

	// ErrEmptyPassword is refused although NIP-49 permits an empty password:
	// the whole value of an encrypted export over a plaintext one is the
	// password, so accepting "" would let the UI produce an export that is
	// encrypted in name only. Deviating from the NIP here is deliberate, and
	// the floor is sealedkey's by reference so the sealing passphrase and the
	// export password cannot drift into two different answers about how short
	// is too short.
	ErrEmptyPassword = sealedkey.ErrEmptyPassword
)

// Encrypt seals a raw 32-byte secp256k1 private key under password at
// DefaultLogN cost and returns the bech32 `ncryptsec…` string.
func Encrypt(privKey []byte, password string) (string, error) {
	return EncryptAtLogN(privKey, password, DefaultLogN)
}

// EncryptAtLogN is Encrypt with the cost parameter chosen by the caller, so a
// caller that has measured its own tier can ask for a harder blob. The LOG_N
// byte travels in the output, which is what lets Decrypt open it without being
// told.
func EncryptAtLogN(privKey []byte, password string, logN byte) (string, error) {
	if err := sealedkey.ValidatePassword(password); err != nil {
		return "", fmt.Errorf("ncryptsec: %w", err)
	}
	if len(privKey) != keySize {
		return "", fmt.Errorf("%w: got %d bytes", ErrKeyLength, len(privKey))
	}
	if logN > maxLogN {
		return "", fmt.Errorf("%w: LOG_N %d exceeds %d", ErrImplausibleLogN, logN, maxLogN)
	}

	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("ncryptsec: salt: %w", err)
	}
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("ncryptsec: nonce: %w", err)
	}

	aad := []byte{keySecurityByte}
	symKey := derive(norm.NFKC.String(password), salt, logN)
	defer zero(symKey)

	aead, err := chacha20poly1305.NewX(symKey)
	if err != nil {
		return "", fmt.Errorf("ncryptsec: cipher: %w", err)
	}
	ct := aead.Seal(nil, nonce, privKey, aad)

	out := make([]byte, 0, blobSize)
	out = append(out, version, logN)
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, aad...)
	out = append(out, ct...)

	bits5, err := bech32.ConvertBits(out, 8, 5, true)
	if err != nil {
		return "", fmt.Errorf("ncryptsec: bech32: %w", err)
	}
	encoded, err := bech32.Encode(HRP, bits5)
	if err != nil {
		return "", fmt.Errorf("ncryptsec: bech32: %w", err)
	}
	return encoded, nil
}

// Decrypt opens an ncryptsec string and returns the plaintext private key bytes.
//
// It is strict about what it writes (Encrypt refuses anything but 32 raw bytes,
// per the NIP) and liberal about what it reads, which is the asymmetry you want
// on an import path: a blob another client produced with a wider payload should
// be reported rather than refused here, and the caller that needs a key checks —
// identity.RestoreKey already refuses an nsec that does not decode to one. The
// 32-byte width the NIP mandates is pinned to its own published vector in the
// tests rather than asserted in this function.
func Decrypt(encrypted, password string) ([]byte, error) {
	raw, err := decode(encrypted)
	if err != nil {
		return nil, err
	}
	if raw[0] != version {
		return nil, fmt.Errorf("%w: %d", ErrUnsupportedVersion, raw[0])
	}
	logN := raw[1]
	if logN > maxLogN {
		return nil, fmt.Errorf("%w: LOG_N %d exceeds %d", ErrImplausibleLogN, logN, maxLogN)
	}
	salt := raw[2 : 2+saltSize]
	nonce := raw[2+saltSize : 2+saltSize+nonceSize]
	aad := raw[2+saltSize+nonceSize : 3+saltSize+nonceSize]
	ct := raw[3+saltSize+nonceSize:]

	symKey := derive(norm.NFKC.String(password), salt, logN)
	defer zero(symKey)

	aead, err := chacha20poly1305.NewX(symKey)
	if err != nil {
		return nil, fmt.Errorf("ncryptsec: cipher: %w", err)
	}
	plain, err := aead.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, ErrWrongPassword
	}
	return plain, nil
}

// DecryptToHex opens an ncryptsec string and returns the key as hex, which is
// the shape identity.RestoreKey consumes.
func DecryptToHex(encrypted, password string) (string, error) {
	plain, err := Decrypt(encrypted, password)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(plain), nil
}

// LogN reports the cost parameter an ncryptsec string declares, without doing
// any derivation. The UI uses it to warn about an import that will be slow
// before it asks the user for a password to spend on it.
func LogN(encrypted string) (byte, error) {
	raw, err := decode(encrypted)
	if err != nil {
		return 0, err
	}
	return raw[1], nil
}

// decode strips the bech32 envelope and checks the payload length, leaving the
// field offsets in Decrypt as arithmetic on a fixed-size buffer.
func decode(encrypted string) ([]byte, error) {
	hrp, bits5, err := bech32.DecodeNoLimit(encrypted)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	if hrp != HRP {
		return nil, fmt.Errorf("%w: hrp %q", ErrMalformed, hrp)
	}
	raw, err := bech32.ConvertBits(bits5, 5, 8, false)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	// The shortest legal payload is the fixed fields plus a 16-byte tag and a
	// one-byte plaintext. The NIP's 91-byte figure assumes the 32-byte key its
	// prose mandates; a longer plaintext is possible (see Decrypt), so length
	// is bounded below rather than pinned.
	const minPayload = 1 + 1 + saltSize + nonceSize + securityLen + 16 + 1
	if len(raw) < minPayload {
		return nil, fmt.Errorf("%w: payload is %d bytes, expected at least %d", ErrMalformed, len(raw), minPayload)
	}
	return raw, nil
}

// derive runs scrypt with the NIP's fixed r and p. The returned slice is the
// caller's to zero; see zero's comment about what that does and does not buy.
func derive(passwordNFKC string, salt []byte, logN byte) []byte {
	// scrypt takes log2(N) as its own parameter count, so the blob's LOG_N byte
	// is expanded here and never re-logged from a round-tripped N.
	key, err := scrypt.Key([]byte(passwordNFKC), salt, 1<<logN, scryptR, scryptP, keySize)
	if err != nil {
		// scrypt.Key only fails on parameters this package controls and has
		// already bounded above, so reaching here is a bug, not user input.
		panic(fmt.Sprintf("ncryptsec: scrypt rejected its own parameters: %v", err))
	}
	return key
}

// zero clears a derived key. Copied reasoning from sealedkey.zero: Go makes no
// promise about memory a garbage collector already copied, and clearing anyway
// shortens the window in which a key derived for a decryption that failed is
// reachable.
func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
