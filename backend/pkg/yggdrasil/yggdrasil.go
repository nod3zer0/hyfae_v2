//go:build !nop2p

package yggdrasil

import (
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"log"
	"math/big"
	"net"

	"github.com/yggdrasil-network/yggdrasil-go/src/core"
	"github.com/yggdrasil-network/yggstack/src/netstack"
)

var defaultPeers = []string{
	"tls://ygg.mkg20001.io:443",
	"tls://s2.i2pd.xyz:39565",
	"tls://51.15.204.214:12345",
}

// Node wraps an embedded Yggdrasil core and gVisor netstack for userspace IPv6 networking.
type Node struct {
	Core    *core.Core
	Stack   *netstack.YggdrasilNetstack
	Address net.IP
	Port    int
}

// NewNode starts an embedded Yggdrasil node with the given Ed25519 seed, libp2p listen port, and bootstrap peers.
func NewNode(ed25519Seed []byte, port int, peers []string) (*Node, error) {
	if len(ed25519Seed) != 32 {
		return nil, fmt.Errorf("yggdrasil: ed25519 seed must be 32 bytes, got %d", len(ed25519Seed))
	}

	privKey := ed25519.NewKeyFromSeed(ed25519Seed)
	pubKey := privKey.Public().(ed25519.PublicKey)

	cert, err := generateSelfSignedCert(privKey, pubKey)
	if err != nil {
		return nil, fmt.Errorf("yggdrasil: generate cert: %w", err)
	}

	if len(peers) == 0 {
		peers = defaultPeers
	}

	options := make([]core.SetupOption, 0, len(peers)+1)
	options = append(options, core.ListenAddress("tcp://[::]:0"))
	for _, p := range peers {
		options = append(options, core.Peer{URI: p})
	}

	yggCore, err := core.New(cert, yggLogger{}, options...)
	if err != nil {
		return nil, fmt.Errorf("yggdrasil: create core: %w", err)
	}

	addr := yggCore.Address()
	log.Printf("[yggdrasil] Node started: address=%s pubkey=%s",
		addr, hex.EncodeToString(pubKey[:8]))

	s, err := netstack.CreateYggdrasilNetstack(yggCore)
	if err != nil {
		yggCore.Stop()
		return nil, fmt.Errorf("yggdrasil: create netstack: %w", err)
	}

	return &Node{
		Core:    yggCore,
		Stack:   s,
		Address: addr,
		Port:    port,
	}, nil
}

// Close stops the Yggdrasil core.
func (n *Node) Close() error {
	if n.Core != nil {
		n.Core.Stop()
	}
	log.Printf("[yggdrasil] Node stopped")
	return nil
}

// ListenMultiaddr returns the /ygg/<ip6> multiaddr used for libp2p listen routing.
func (n *Node) ListenMultiaddr() string {
	return fmt.Sprintf("/ygg/%s", n.Address)
}

// DialMultiaddr returns the /ygg/<ip6>/tcp/<port> multiaddr advertised to peers.
func (n *Node) DialMultiaddr() string {
	return fmt.Sprintf("/ygg/%s/tcp/%d", n.Address, n.Port)
}

func generateSelfSignedCert(privKey ed25519.PrivateKey, pubKey ed25519.PublicKey) (*tls.Certificate, error) {
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		DNSNames:     []string{"yggdrasil"},
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}

	certDER, err := x509.CreateCertificate(nil, template, template, pubKey, privKey)
	if err != nil {
		return nil, err
	}

	return &tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  privKey,
	}, nil
}

type yggLogger struct{}

func (yggLogger) Printf(format string, args ...interface{})  { log.Printf("[yggdrasil] "+format, args...) }
func (yggLogger) Println(args ...interface{})                 { log.Println(append([]interface{}{"[yggdrasil]"}, args...)...) }
func (yggLogger) Infof(format string, args ...interface{})    { log.Printf("[yggdrasil] "+format, args...) }
func (yggLogger) Infoln(args ...interface{})                  { log.Println(append([]interface{}{"[yggdrasil]"}, args...)...) }
func (yggLogger) Warnf(format string, args ...interface{})    { log.Printf("[yggdrasil] WARN: "+format, args...) }
func (yggLogger) Warnln(args ...interface{})                  { log.Println(append([]interface{}{"[yggdrasil] WARN:"}, args...)...) }
func (yggLogger) Errorf(format string, args ...interface{})   { log.Printf("[yggdrasil] ERROR: "+format, args...) }
func (yggLogger) Errorln(args ...interface{})                 { log.Println(append([]interface{}{"[yggdrasil] ERROR:"}, args...)...) }
func (yggLogger) Debugf(format string, args ...interface{})   {}
func (yggLogger) Debugln(args ...interface{})                 {}
func (yggLogger) Traceln(args ...interface{})                 {}
