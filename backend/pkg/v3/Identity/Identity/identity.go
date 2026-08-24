package identity

import "nod3zer0/hyfae-v2/backend/pkg/v3/Identity/Node"
import "nod3zer0/hyfae-v2/backend/pkg/v3/Identity/Signer"

type Identity struct {
	PublicProfile Node
	Signer Signer
}

func NewIdentity(publicProfile Node, signer Signer) *Identity {
	return &Identity{
		PublicProfile: publicProfile,
		Signer: signer,
	}
}