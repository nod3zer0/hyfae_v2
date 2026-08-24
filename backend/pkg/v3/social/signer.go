package social

import (
	"crypto/ed25519"
	"errors"
)

type Signer struct {
	privateKey ed25519.PrivateKey
	publicKey  ed25519.PublicKey
}

func NewSigner(privateKey ed25519.PrivateKey) *Signer {
	return &Signer{
		privateKey: privateKey,
		publicKey:  privateKey.Public().(ed25519.PublicKey),
	}
}

func (s *Signer) Sign(message []byte) ([]byte, error) {
	if s.privateKey == nil {
		return nil, errors.New("private key is nil")
	}
	return ed25519.Sign(s.privateKey, message), nil
}

func (s *Signer) Verify(message []byte, signature []byte) bool {
	return ed25519.Verify(s.publicKey, message, signature)
}

func (s *Signer) GetPublicKey() ed25519.PublicKey {
	return s.publicKey
}
