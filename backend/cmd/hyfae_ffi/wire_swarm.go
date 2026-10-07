//go:build !nop2p

package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/ipfs/go-cid"

	oldswarm "nod3zer0/hyfae-v2/backend/pkg/swarm"
	v3swarm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
)

// wireSwarm registers the real swarm module in modules (the pre-made-
// instance pattern: override the standard manifest's entry so this
// exact instance is what the engine runs) and installs the host-hook
// wiring that ties the media module's Bitswap source to the live P2P
// host. A nop2p build gets the announcing stub twin in wire_swarm_stub.go
// instead — same signature, no P2P anywhere.
func wireSwarm(modules map[string]module.ModuleInfo, bitswapSource *media.BitswapSource, mediaMod *media.Media) {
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
	swarmMod.OnHostChanged(func(host *oldswarm.SwarmHost) {
		if host == nil {
			bitswapSource.SetFetch(nil)
			mediaMod.SetOnPut(nil)
			return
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
		// node's own Bitswap session answers peer wants for it. Peer fetches
		// come in CID-addressed, and PutFileChunked roots the dag-pb tree at
		// the same raw-sha256 CID the module derives on small files, so the
		// imeta cid on the post resolves against this seeding path. A bind-
		// error or a duplicate seed is not the media module's problem — the
		// hook's error degrades availability, never the local put.
		mediaMod.SetOnPut(func(ctx context.Context, rootCID, _ /* sha256Hex */, dataPath string) error {
			if _, _, err := host.BS.PutFileChunked(ctx, dataPath); err != nil {
				return fmt.Errorf("seed %s to swarm blockstore: %w", rootCID, err)
			}
			return nil
		})
	})
}
