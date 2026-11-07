//go:build !nop2p

package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/ipfs/go-cid"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	v3swarm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
	p2pswarm "nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/swarm"
)

// candidateQueryLimit bounds the friend-address read the candidate
// closure performs. The webrtc leg caps its p-tag set again (16); this
// is the ceiling on the query, generous so the leg's own ranking
// (browser-first once the capability column lands) has a pool to rank.
const candidateQueryLimit = 64

// wireSwarm registers the real swarm module in modules (the pre-made-
// instance pattern: override the standard manifest's entry so this
// exact instance is what the engine runs) and installs the host-hook
// wiring that ties the media module's Bitswap source to the live P2P
// host. A nop2p build gets the announcing stub twin in wire_swarm_stub.go
// instead — same signature, no P2P anywhere.
//
// Its return value is the WebRTC candidate closure (ADR 0038): the
// who-has candidate set is this module's live friend addresses, read
// through the module so it answers empty until the module's own
// database exists — and the nop2p stub returns nil outright, which the
// ladder reads as the webrtc rung declining before it is asked.
func wireSwarm(modules map[string]module.ModuleInfo, bitswapSource *media.BitswapSource, mediaMod *media.Media) func(context.Context, string) []string {
	swarmMod := &v3swarm.Swarm{}
	swarmInfo := swarmMod.HyfaeModule()
	swarmInfo.New = func() module.Module { return swarmMod }
	modules["swarm"] = swarmInfo

	// The wiring itself: whenever the P2P host comes up, install a fetch
	// closure over its blockstore+Bitswap into the media source chain;
	// when it goes away, clear it. The closure reconstructs the whole
	// file to a temp path and hands that back — media.handleGet then
	// sha256-verifies the bytes before they enter the v3 store, so a
	// peer serving wrong blocks can only fail the fetch, never poison
	// the store.
	swarmMod.OnHostChanged(func(host *p2pswarm.SwarmHost) {
		if host == nil {
			bitswapSource.SetFetch(nil)
			mediaMod.SetOnPut(nil)
			if chunks := mediaMod.Chunks(); chunks != nil {
				chunks.SetNative(nil)
			}
			return
		}
		if chunks := mediaMod.Chunks(); chunks != nil {
			chunks.SetNative(mediaChunkBridge{host: host})
		}
		bitswapSource.SetFetch(func(ctx context.Context, rootCID string) (string, error) {
			root, err := cid.Decode(rootCID)
			if err != nil {
				return "", fmt.Errorf("bitswap source: decode cid %q: %w", rootCID, err)
			}
			tmp, err := media.NewTempFilePath()
			if err != nil {
				return "", err
			}
			r, err := host.BS.OpenFile(ctx, root, host.Bitswap)
			if err != nil {
				os.Remove(tmp)
				return "", fmt.Errorf("bitswap source: open %s: %w", rootCID, err)
			}
			defer r.Close()
			f, err := os.Create(tmp)
			if err != nil {
				os.Remove(tmp)
				return "", err
			}
			if _, err := io.Copy(f, r); err != nil {
				f.Close()
				os.Remove(tmp)
				return "", fmt.Errorf("bitswap source: copy %s: %w", rootCID, err)
			}
			if err := f.Close(); err != nil {
				os.Remove(tmp)
				return "", err
			}
			return tmp, nil
		})

		// Put-side fan-out (lvp-impl ticket 21): whenever a user attaches
		// media, seed the file's blocks into the swarm blockstore so the
		// node's own Bitswap session answers peer wants for it.
		//
		// Peer wants arrive by CID, so the seed has to land under the CID the
		// post announced. For a file over one chunk that is the dag-pb root, not
		// the raw leaf — which is why the module derives its announcement through
		// pkg/chunking rather than hashing alone (media ticket 04), and why this
		// hook compares the two instead of discarding what it seeded. A module
		// that announced one name while its bytes were seeded under another was
		// indistinguishable from a working one: the uploader's own view reads the
		// disk, not the name, and every other node just got a miss. Both sides
		// share the recipe now, so a mismatch here means the recipe has come
		// apart — and the log line this error becomes is the only place that
		// would ever show it.
		//
		// A bind error or a duplicate seed is still not the media module's
		// problem: the hook's error degrades availability, never the local put.
		mediaMod.SetOnPut(func(ctx context.Context, rootCID, sha256Hex, dataPath string) error {
			root, seededSHA, err := host.BS.PutFileChunked(ctx, dataPath)
			if err != nil {
				return fmt.Errorf("seed %s to swarm blockstore: %w", rootCID, err)
			}
			if root.String() != rootCID {
				return fmt.Errorf("seed %s to swarm blockstore: bytes rooted at %s", rootCID, root)
			}
			if seededSHA != sha256Hex {
				return fmt.Errorf("seed %s to swarm blockstore: bytes hashed to %s", rootCID, seededSHA)
			}
			return nil
		})
	})

	return func(ctx context.Context, _ string) []string {
		return swarmMod.LivePeerPubs(ctx, candidateQueryLimit)
	}
}
