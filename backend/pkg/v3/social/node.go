package social

type Node struct {
	Pubkey      string
	Description string
}

func NewNode(pubkey, description string) Node {
	return Node{Pubkey: pubkey, Description: description}
}
