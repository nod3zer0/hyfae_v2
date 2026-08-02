package identity

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	secp "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/nbd-wtf/go-nostr/nip19"
	"github.com/tyler-smith/go-bip32"
	"github.com/tyler-smith/go-bip39"
	
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

const (
	slip10Ed25519Key = "ed25519 seed"
	coinTypeEd25519  = uint32(607)
	coinTypeNostr    = uint32(1237)
	hardenedOffset   = uint32(0x80000000)
)

type Service struct {
	db        *store.DB
	OnRestore func()
}

func NewService(db *store.DB) *Service {
	return &Service{db: db}
}

func (s *Service) Handle(operation string, payload json.RawMessage) (json.RawMessage, error) {
	switch operation {
	case "generate":
		return s.generate(payload)
	case "restore":
		return s.restore(payload)
	case "restore_mnemonic":
		return s.restoreMnemonic(payload)
	case "ygg_seed":
		return s.yggSeed()
	}
	return nil, fmt.Errorf("unknown identity operation: %s", operation)
}

func (s *Service) generate(payload json.RawMessage) (json.RawMessage, error) {
	// Generate Mnemonic
	entropy, err := bip39.NewEntropy(256)
	if err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}
	mnemonic, err := bip39.NewMnemonic(entropy)
	if err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}

	seed := bip39.NewSeed(mnemonic, "")
	
	// Derive Ed25519 (Yggdrasil)
	edPriv, edPub, err := deriveEd25519(seed, 0)
	if err != nil {
		return nil, fmt.Errorf("identity: Ed25519: %w", err)
	}
	
	// Derive secp256k1 (Nostr)
	secpPriv, secpPub, err := deriveSecp256k1(seed, 0)
	if err != nil {
		return nil, fmt.Errorf("identity: secp256k1: %w", err)
	}

	npub, _ := nip19.EncodePublicKey(hex.EncodeToString(secpPub[:]))
	nsec, _ := nip19.EncodePrivateKey(hex.EncodeToString(secpPriv[:]))

	pubHex := hex.EncodeToString(secpPub[:])
	privHex := hex.EncodeToString(secpPriv[:])

	// Automatically track the new authorized user in internal mapping
	ctx := context.Background()
	_ = s.db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
		NostrPub:           pubHex,
		EncryptedNostrPriv: privHex,
		Nickname:           "You",
	})
	_ = s.db.Q.InsertNode(ctx, pubHex)
	_ = s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
		Key:   "ygg.ed25519_seed",
		Value: hex.EncodeToString(edPriv[:]),
	})

	return json.Marshal(map[string]interface{}{
		"mnemonic":  mnemonic,
		"nostrNpub": npub,
		"nostrPriv": nsec,
		"yggPubKey": hex.EncodeToString(edPub[:]),
	})
}

func (s *Service) restore(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Nsec string `json:"nsec"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("identity.restore: %w", err)
	}
	if req.Nsec == "" {
		return nil, fmt.Errorf("identity.restore: nsec is required")
	}

	_, privHex, err := nip19.Decode(req.Nsec)
	if err != nil {
		return nil, fmt.Errorf("identity.restore: invalid nsec: %w", err)
	}

	privBytes, err := hex.DecodeString(privHex.(string))
	if err != nil {
		return nil, fmt.Errorf("identity.restore: %w", err)
	}

	var priv [32]byte
	copy(priv[:], privBytes)
	pubKey := secp.PrivKeyFromBytes(priv[:]).PubKey().SerializeCompressed()[1:]
	pubHex := hex.EncodeToString(pubKey)

	ctx := context.Background()
	if err := s.db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
		NostrPub:           pubHex,
		EncryptedNostrPriv: privHex.(string),
		Nickname:           "You",
	}); err != nil {
		log.Printf("[identity] restore: UpsertUser failed: %v", err)
	}
	_ = s.db.Q.InsertNode(ctx, pubHex)

	if _, err := s.db.Q.GetConfig(ctx, "ygg.ed25519_seed"); err != nil {
		var yggSeed [32]byte
		if _, err := rand.Read(yggSeed[:]); err == nil {
			_ = s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
				Key:   "ygg.ed25519_seed",
				Value: hex.EncodeToString(yggSeed[:]),
			})
			log.Printf("[identity] restore: generated standalone Yggdrasil key")
		}
	}

	log.Printf("[identity] restore: user restored pub=%s", pubHex[:8])

	if s.OnRestore != nil {
		log.Printf("[identity] restore: calling OnRestore callback")
		s.OnRestore()
	} else {
		log.Printf("[identity] restore: WARNING OnRestore callback is nil")
	}

	return json.Marshal(map[string]string{"status": "ok"})
}

func deriveEd25519(seed []byte, account uint32) (priv, pub [32]byte, err error) {
	h := hmac.New(sha512.New, []byte(slip10Ed25519Key))
	h.Write(seed)
	I := h.Sum(nil)
	privBytes := append([]byte{}, I[:32]...)
	chain := append([]byte{}, I[32:]...)

	for _, idx := range []uint32{
		44 | hardenedOffset,
		coinTypeEd25519 | hardenedOffset,
		account | hardenedOffset,
		0 | hardenedOffset,
	} {
		privBytes, chain, err = slip10Child(privBytes, chain, idx)
		if err != nil {
			return
		}
	}
	copy(priv[:], privBytes)
	copy(pub[:], ed25519.NewKeyFromSeed(priv[:]).Public().(ed25519.PublicKey))
	return
}

func slip10Child(priv, chain []byte, index uint32) ([]byte, []byte, error) {
	if index < hardenedOffset {
		return nil, nil, errors.New("identity: SLIP-0010 Ed25519 requires hardened children")
	}
	// data = 0x00 || priv(32 bytes) || index(4 bytes big-endian)
	data := make([]byte, 37)
	copy(data[1:], priv)
	binary.BigEndian.PutUint32(data[33:], index)

	h := hmac.New(sha512.New, chain)
	h.Write(data)
	I := h.Sum(nil)
	return I[:32], I[32:], nil
}

func (s *Service) restoreMnemonic(payload json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Mnemonic string `json:"mnemonic"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("identity.restore_mnemonic: %w", err)
	}
	if req.Mnemonic == "" {
		return nil, fmt.Errorf("identity.restore_mnemonic: mnemonic is required")
	}

	if !bip39.IsMnemonicValid(req.Mnemonic) {
		return nil, fmt.Errorf("identity.restore_mnemonic: invalid mnemonic")
	}

	seed := bip39.NewSeed(req.Mnemonic, "")

	edPriv, _, err := deriveEd25519(seed, 0)
	if err != nil {
		return nil, fmt.Errorf("identity.restore_mnemonic: Ed25519: %w", err)
	}

	secpPriv, secpPub, err := deriveSecp256k1(seed, 0)
	if err != nil {
		return nil, fmt.Errorf("identity.restore_mnemonic: secp256k1: %w", err)
	}

	pubHex := hex.EncodeToString(secpPub[:])
	privHex := hex.EncodeToString(secpPriv[:])

	ctx := context.Background()
	if err := s.db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
		NostrPub:           pubHex,
		EncryptedNostrPriv: privHex,
		Nickname:           "You",
	}); err != nil {
		log.Printf("[identity] restore_mnemonic: UpsertUser failed: %v", err)
	}
	_ = s.db.Q.InsertNode(ctx, pubHex)
	_ = s.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
		Key:   "ygg.ed25519_seed",
		Value: hex.EncodeToString(edPriv[:]),
	})

	log.Printf("[identity] restore_mnemonic: user restored pub=%s with ygg key", pubHex[:8])

	if s.OnRestore != nil {
		s.OnRestore()
	}

	return json.Marshal(map[string]string{"status": "ok"})
}

func (s *Service) yggSeed() (json.RawMessage, error) {
	ctx := context.Background()
	seedHex, err := s.db.Q.GetConfig(ctx, "ygg.ed25519_seed")
	if err != nil || seedHex == "" {
		return json.Marshal(map[string]any{"available": false})
	}

	seedBytes, err := hex.DecodeString(seedHex)
	if err != nil {
		return json.Marshal(map[string]any{"available": false})
	}

	pub := ed25519.NewKeyFromSeed(seedBytes).Public().(ed25519.PublicKey)

	return json.Marshal(map[string]any{
		"available": true,
		"publicKey": hex.EncodeToString(pub),
	})
}

func deriveSecp256k1(seed []byte, account uint32) (priv, pub [32]byte, err error) {
	child, err := bip32.NewMasterKey(seed)
	if err != nil {
		return
	}
	for _, idx := range []uint32{
		44 + hardenedOffset,
		coinTypeNostr + hardenedOffset,
		account + hardenedOffset,
		0, 0,
	} {
		child, err = child.NewChildKey(idx)
		if err != nil {
			return
		}
	}
	copy(priv[:], child.Key)
	copy(pub[:], secp.PrivKeyFromBytes(priv[:]).PubKey().SerializeCompressed()[1:])
	return
}
