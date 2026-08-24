package signer

import "crypto/ed25519"

type Signer struct {
	privateKey ed25519.PrivateKey
	publicKey string
}

func NewSigner(privateKey string) *Signer {
	return &Signer{
		privateKey: privateKey,
		PublicKey: publicKey,
	}
}

func (s *Signer) Sign(message []byte) ([]byte, error) {
	return s.privateKey.Sign(message, s.publicKey)
}

func (s *Signer) Verify(message []byte, signature []byte) (bool, error) {
	return s.publicKey.Verify(message, signature)
}

func (s *Signer) GetPublicKey() string {
	return s.publicKey
}