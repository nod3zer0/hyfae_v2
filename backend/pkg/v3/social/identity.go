package social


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