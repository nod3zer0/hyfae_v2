//go:build nop2p

package yggdrasil

import (
	"fmt"
	"net"
)

type Node struct {
	Address net.IP
	Port    int
}

func NewNode(ed25519Seed []byte, port int, peers []string) (*Node, error) {
	return nil, fmt.Errorf("yggdrasil: not available on this platform")
}

func (n *Node) Close() error {
	return nil
}

func (n *Node) ListenMultiaddr() string {
	return ""
}

func (n *Node) DialMultiaddr() string {
	return ""
}
