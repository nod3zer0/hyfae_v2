//go:build !nop2p

package swarm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	RouteProtocol    = protocol.ID("/hyfae/route/1.0.0")
	maxGossipRoutes  = 200
	maxMessageSize   = 64 * 1024
	streamTimeout    = 10 * time.Second
	gossipConnDelay  = 2 * time.Second
	routeGossipTTL   = 4 * time.Hour
)

// RouteMessage is a wire-format message for the content routing protocol.
type RouteMessage struct {
	Type        string        `json:"type"`
	SHA256      string        `json:"sha256,omitempty"`
	RedirectPub string        `json:"redirectPub,omitempty"`
	RedirectGW  string        `json:"redirectGw,omitempty"`
	Routes      []GossipRoute `json:"routes,omitempty"`
}

// GossipRoute is a single route entry exchanged between peers.
type GossipRoute struct {
	SHA256  string `json:"sha256"`
	PeerPub string `json:"peerPub"`
}

// RegisterRouteProtocol installs the /hyfae/route/1.0.0 stream handler and gossip-on-connect hook.
func RegisterRouteProtocol(h host.Host, store repository.Store, signer identity.Signer) {
	h.SetStreamHandler(RouteProtocol, func(s network.Stream) {
		defer s.Close()
		s.SetDeadline(time.Now().Add(streamTimeout))
		handleRouteStream(s, store)
	})

	h.Network().Notify(&network.NotifyBundle{
		ConnectedF: func(n network.Network, conn network.Conn) {
			go func() {
				time.Sleep(gossipConnDelay)
				exchangeRoutesOnConnect(context.Background(), store, signer, h, conn.RemotePeer())
			}()
		},
	})

	log.Printf("[swarm] Registered routing protocol %s", RouteProtocol)
}

func handleRouteStream(s network.Stream, store repository.Store) {
	ctx := context.Background()
	scanner := bufio.NewScanner(s)
	scanner.Buffer(make([]byte, maxMessageSize), maxMessageSize)

	if !scanner.Scan() {
		return
	}

	var msg RouteMessage
	if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
		return
	}

	switch msg.Type {
	case "want":
		handleWant(ctx, s, store, msg.SHA256)
	case "gossip":
		handleGossip(ctx, store, s.Conn().RemotePeer(), msg.Routes)
	}
}

func handleWant(ctx context.Context, s network.Stream, store repository.Store, sha256 string) {
	if sha256 == "" {
		writeRouteMsg(s, RouteMessage{Type: "nope"})
		return
	}

	if _, err := store.P2P().GetBlockBySHA256(ctx, sha256); err == nil {
		writeRouteMsg(s, RouteMessage{Type: "have", SHA256: sha256})
		return
	}

	routes, err := store.P2P().GetRoutesForBlock(ctx, sha256)
	if err == nil && len(routes) > 0 {
		best := routes[0]
		writeRouteMsg(s, RouteMessage{
			Type:        "redirect",
			SHA256:      sha256,
			RedirectPub: best.PeerPub,
			RedirectGW:  best.AddrHTTPGateway,
		})
		return
	}

	writeRouteMsg(s, RouteMessage{Type: "nope", SHA256: sha256})
}

func handleGossip(ctx context.Context, store repository.Store, remotePeer peer.ID, routes []GossipRoute) {
	stored := 0
	for _, r := range routes {
		if r.SHA256 == "" || r.PeerPub == "" {
			continue
		}
		// The trust edge for gossip: only record routes for pubs the social
		// plane already knows (a node row exists). Nothing else about the
		// node is consulted, so any Get error -- not just ErrNotFound --
		// skips the route.
		if _, err := store.Nodes().Get(ctx, r.PeerPub); err != nil {
			continue
		}

		store.P2P().SaveRoute(ctx, repository.P2PRoute{
			SHA256:     r.SHA256,
			PeerPub:    r.PeerPub,
			Source:     "gossip",
			Confidence: 0.5,
			ExpiresAt:  time.Now().Add(routeGossipTTL).Unix(),
		})
		stored++
	}
	if stored > 0 {
		log.Printf("[swarm] Stored %d gossip routes from peer %s", stored, remotePeer.String()[:min(8, len(remotePeer.String()))])
	}
}

func exchangeRoutesOnConnect(ctx context.Context, store repository.Store, signer identity.Signer, h host.Host, p peer.ID) {
	myPub := signer.Pubkey()

	localRoutes, err := store.P2P().ListLocalRoutes(ctx, myPub, int64(maxGossipRoutes))
	if err != nil || len(localRoutes) == 0 {
		return
	}

	gossip := make([]GossipRoute, 0, len(localRoutes))
	for _, sha := range localRoutes {
		gossip = append(gossip, GossipRoute{SHA256: sha, PeerPub: myPub})
	}

	s, err := h.NewStream(ctx, p, RouteProtocol)
	if err != nil {
		return
	}
	defer s.Close()
	s.SetDeadline(time.Now().Add(streamTimeout))

	writeRouteMsg(s, RouteMessage{Type: "gossip", Routes: gossip})
}

func writeRouteMsg(s network.Stream, msg RouteMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = s.Write(data)
	return err
}

// QueryPeerForBlock sends a WANT message to a specific peer and returns the response.
func QueryPeerForBlock(ctx context.Context, h host.Host, p peer.ID, sha256 string) (*RouteMessage, error) {
	s, err := h.NewStream(ctx, p, RouteProtocol)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	s.SetDeadline(time.Now().Add(streamTimeout))

	writeRouteMsg(s, RouteMessage{Type: "want", SHA256: sha256})

	scanner := bufio.NewScanner(s)
	scanner.Buffer(make([]byte, maxMessageSize), maxMessageSize)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("peer closed stream without response")
	}

	var resp RouteMessage
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}
