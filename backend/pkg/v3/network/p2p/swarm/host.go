//go:build !nop2p

package swarm

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	"github.com/libp2p/go-libp2p/p2p/muxer/yamux"

	"github.com/ipfs/boxo/bitswap"
	"github.com/ipfs/boxo/bitswap/network/bsnet"

	routinghelpers "github.com/libp2p/go-libp2p-routing-helpers"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/yggdrasil"
)

// SwarmHost wraps a libp2p host with Bitswap for the Hyfae P2P swarm.
type SwarmHost struct {
	Host     host.Host
	Bitswap  *bitswap.Bitswap
	BS       *SQLiteBlockstore
	PeerID   peer.ID
	YggNode  *yggdrasil.Node
	ctx      context.Context
	cancel   context.CancelFunc
}

func NewSwarmHost(ctx context.Context, store repository.Store, signer identity.Signer, dataDir string, listenPort int, yggNode *yggdrasil.Node) (*SwarmHost, error) {
	privKey, peerID, err := loadOrCreateIdentity(ctx, store.P2P())
	if err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}

	opts := []libp2p.Option{
		libp2p.Identity(privKey),
		libp2p.ListenAddrStrings(fmt.Sprintf("/ip4/0.0.0.0/tcp/%d", listenPort)),
		libp2p.Security(noise.ID, noise.New),
		libp2p.Muxer(yamux.ID, yamux.DefaultTransport),
		libp2p.NATPortMap(),
		libp2p.DisableRelay(),
	}
	if yggNode != nil {
		opts = append(opts,
			libp2p.Transport(yggdrasil.TransportConstructor(yggNode.Stack, yggNode.Port)),
			libp2p.ListenAddrStrings(yggNode.ListenMultiaddr()),
		)
	}

	h, err := libp2p.New(opts...)
	if err != nil {
		return nil, fmt.Errorf("create libp2p host: %w", err)
	}

	bs, err := NewSQLiteBlockstore(store.P2P(), dataDir)
	if err != nil {
		h.Close()
		return nil, fmt.Errorf("blockstore: %w", err)
	}

	swarmCtx, swarmCancel := context.WithCancel(ctx)

	network := bsnet.NewFromIpfsHost(h)
	exchange := bitswap.New(swarmCtx, network, routinghelpers.Null{}, bs)

	RegisterRouteProtocol(h, store, signer)

	log.Printf("[swarm] Host started: PeerID=%s", peerID)
	for _, addr := range h.Addrs() {
		log.Printf("[swarm]   %s/p2p/%s", addr, peerID)
	}

	return &SwarmHost{
		Host:    h,
		Bitswap: exchange,
		BS:      bs,
		PeerID:  peerID,
		YggNode: yggNode,
		ctx:     swarmCtx,
		cancel:  swarmCancel,
	}, nil
}

func (sh *SwarmHost) Close() error {
	sh.cancel()
	if sh.Bitswap != nil {
		sh.Bitswap.Close()
	}
	if sh.Host != nil {
		return sh.Host.Close()
	}
	return nil
}

func (sh *SwarmHost) ConnectPeer(ctx context.Context, info peer.AddrInfo) error {
	return sh.Host.Connect(ctx, info)
}

func loadOrCreateIdentity(ctx context.Context, p2p repository.P2PRepository) (crypto.PrivKey, peer.ID, error) {
	stored, err := p2p.GetIdentity(ctx)
	if err == nil {
		privKey, err := crypto.UnmarshalPrivateKey(stored.PrivateKey)
		if err == nil {
			peerID, err := peer.IDFromPrivateKey(privKey)
			if err == nil {
				return privKey, peerID, nil
			}
		}
		log.Printf("[swarm] Failed to load stored identity, generating new one")
	}

	privKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		return nil, "", fmt.Errorf("generate key: %w", err)
	}

	peerID, err := peer.IDFromPrivateKey(privKey)
	if err != nil {
		return nil, "", fmt.Errorf("peer ID from key: %w", err)
	}

	keyBytes, err := crypto.MarshalPrivateKey(privKey)
	if err != nil {
		return nil, "", fmt.Errorf("marshal key: %w", err)
	}

	if err := p2p.SaveIdentity(ctx, repository.P2PIdentity{
		PeerID:     peerID.String(),
		PrivateKey: keyBytes,
	}); err != nil {
		log.Printf("[swarm] WARNING: failed to persist identity: %v", err)
	}

	log.Printf("[swarm] Generated new peer identity: %s", peerID)
	return privKey, peerID, nil
}
