//go:build !nop2p

package yggdrasil

import (
	"context"
	"fmt"
	"log"
	"net"
	"strconv"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	ma "github.com/multiformats/go-multiaddr"
	manet "github.com/multiformats/go-multiaddr/net"
	"github.com/yggdrasil-network/yggstack/src/netstack"
)

// P_YGG is the multiaddr protocol code for /ygg addresses.
const P_YGG = 834

var protoYgg = ma.Protocol{
	Name:       "ygg",
	Code:       P_YGG,
	VCode:      ma.CodeToVarint(P_YGG),
	Size:       128,
	Transcoder: ma.TranscoderIP6,
}

func init() {
	if err := ma.AddProtocol(protoYgg); err != nil {
		log.Printf("[yggdrasil] warning: could not register /ygg protocol: %v", err)
	}
}

// YggTransport is a libp2p transport that routes 0200::/7 addresses through the Yggdrasil netstack.
type YggTransport struct {
	upgrader   transport.Upgrader
	rcmgr      network.ResourceManager
	stack      *netstack.YggdrasilNetstack
	listenPort int
}

// TransportConstructor returns a libp2p transport constructor that wraps the Yggdrasil netstack.
func TransportConstructor(stack *netstack.YggdrasilNetstack, port int) func(transport.Upgrader, network.ResourceManager) (*YggTransport, error) {
	return func(u transport.Upgrader, rcmgr network.ResourceManager) (*YggTransport, error) {
		return &YggTransport{upgrader: u, rcmgr: rcmgr, stack: stack, listenPort: port}, nil
	}
}

func (t *YggTransport) Dial(ctx context.Context, raddr ma.Multiaddr, p peer.ID) (transport.CapableConn, error) {
	connScope, err := t.rcmgr.OpenConnection(network.DirOutbound, true, raddr)
	if err != nil {
		return nil, err
	}
	if err := connScope.SetPeer(p); err != nil {
		connScope.Done()
		return nil, err
	}

	ip, port, err := parseYggDialAddr(raddr)
	if err != nil {
		connScope.Done()
		return nil, err
	}

	hostport := fmt.Sprintf("[%s]:%d", ip, port)
	conn, err := t.stack.DialContext(ctx, "tcp6", hostport)
	if err != nil {
		connScope.Done()
		return nil, fmt.Errorf("ygg dial %s: %w", hostport, err)
	}

	maconn, err := manet.WrapNetConn(conn)
	if err != nil {
		conn.Close()
		connScope.Done()
		return nil, err
	}

	c, err := t.upgrader.Upgrade(ctx, t, maconn, network.DirOutbound, p, connScope)
	if err != nil {
		maconn.Close()
		return nil, err
	}
	return c, nil
}

func (t *YggTransport) CanDial(addr ma.Multiaddr) bool {
	_, err := addr.ValueForProtocol(P_YGG)
	return err == nil
}

func (t *YggTransport) Listen(laddr ma.Multiaddr) (transport.Listener, error) {
	ipStr, err := laddr.ValueForProtocol(P_YGG)
	if err != nil {
		return nil, fmt.Errorf("no /ygg component: %w", err)
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return nil, fmt.Errorf("invalid ygg address: %s", ipStr)
	}

	nl, err := t.stack.ListenTCP(&net.TCPAddr{IP: ip, Port: t.listenPort})
	if err != nil {
		return nil, fmt.Errorf("ygg listen: %w", err)
	}
	log.Printf("[yggdrasil] TCP listener started on [%s]:%d", ip, t.listenPort)

	yggAddr, _ := ma.NewMultiaddr(fmt.Sprintf("/ygg/%s/tcp/%d", ip, t.listenPort))
	wrappedListener := &yggNetListener{Listener: nl, multiaddr: yggAddr}

	gated := t.upgrader.GateMaListener(wrappedListener)
	return t.upgrader.UpgradeGatedMaListener(t, gated), nil
}

func (t *YggTransport) Protocols() []int {
	return []int{P_YGG}
}

func (t *YggTransport) Proxy() bool {
	return false
}

type yggNetListener struct {
	net.Listener
	multiaddr ma.Multiaddr
}

func (l *yggNetListener) Accept() (manet.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return manet.WrapNetConn(conn)
}

func (l *yggNetListener) Multiaddr() ma.Multiaddr {
	return l.multiaddr
}

func (l *yggNetListener) Addr() net.Addr {
	return l.Listener.Addr()
}

func parseYggDialAddr(addr ma.Multiaddr) (net.IP, int, error) {
	ipStr, err := addr.ValueForProtocol(P_YGG)
	if err != nil {
		return nil, 0, fmt.Errorf("no /ygg component: %w", err)
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return nil, 0, fmt.Errorf("invalid ygg address: %s", ipStr)
	}

	portStr, err := addr.ValueForProtocol(ma.P_TCP)
	if err != nil {
		return nil, 0, fmt.Errorf("no /tcp component: %w", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, 0, fmt.Errorf("invalid port: %s", portStr)
	}
	return ip, port, nil
}
