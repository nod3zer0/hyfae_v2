package main

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	v3sharing "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sharing"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// wireSharingStatus joins the module's persisted observations to this init
// cycle's live relay, data-saver, and WebRTC handles. It runs after engine
// provisioning, so early startup traffic is not mistaken for a measured lull.
func wireSharingStatus(mediaMod *media.Media, mediaPresent, ratingPresent bool) {
	if netSharing == nil {
		return
	}
	netSharing.SetRuntimeStatus(v3sharing.RuntimeStatus{
		ServingAllowed: func() bool {
			_, _, serve, _ := resourceGates()
			return serve == nil || serve()
		},
		Posture: func() string {
			reading, err := dataSaverGet(context.Background(), struct{}{})
			if err != nil {
				return "unknown"
			}
			return reading.Posture.String()
		},
		UsedBytes: func() int64 {
			reading, err := dataSaverGet(context.Background(), struct{}{})
			if err != nil {
				return -1
			}
			return reading.UsedBytes
		},
		DailyCapBytes: func() int64 {
			reading, err := dataSaverGet(context.Background(), struct{}{})
			if err != nil {
				return -1
			}
			return reading.Policy.DailyCapBytes
		},
		ConnectedRelays: func() int {
			if netConn == nil {
				return 0
			}
			return len(netConn.ConnectedRelayIDs())
		},
		KnownRelays: func() int {
			if netState == nil {
				return 0
			}
			return len(netState.Snapshot(context.Background()).Reading.Relays)
		},
		FulfillerAvailable: func() bool { return netFul != nil },
		WebRTCAvailable:    func() bool { return netWebrtcLeg != nil },
		ServeCapacity: func() int {
			if netServeQueue == nil {
				return 0
			}
			return netServeQueue.Capacity()
		},
		ActiveEventServes: func() int {
			if netServeQueue == nil {
				return 0
			}
			return netServeQueue.Active()
		},
		ActiveBlobResources: func() map[string]int {
			if netWebrtcLeg == nil {
				return map[string]int{}
			}
			return netWebrtcLeg.ActiveBlobResources()
		},
		VerifyMedia: func(ctx context.Context, sha string) (int64, bool) {
			if mediaMod == nil {
				return 0, false
			}
			rc, size, err := mediaMod.OpenServe(ctx, sha)
			if err != nil {
				return 0, false
			}
			_ = rc.Close()
			return size, true
		},
		Capabilities: func() []string {
			return network.SortedProtocolNames(network.NodeProtocolsFor(mediaPresent, ratingPresent))
		},
	})
	if netFul != nil {
		netFul.SetServeObservationRecorder(netSharing.RecordObservation)
	}
	if netWebrtcLeg != nil {
		netWebrtcLeg.SetServeObservationRecorder(netSharing.RecordObservation)
	}
}

// recordIncomingEvents preserves the requester-side evidence behind the
// existing contribution recorder. Called only after the delivered ids arrive.
func recordIncomingEvents(peer string, ids []string) {
	if netSharing == nil || store == nil {
		return
	}
	for _, id := range ids {
		note, err := store.Notes().Get(context.Background(), id)
		if err != nil {
			continue
		}
		netSharing.RecordObservation(network.ServeObservation{
			Requester: peer, Resource: network.ResourceFromNote(note), Class: network.AskContent,
			Direction: "in", Items: 1, Bytes: int64(len(note.Raw)), Reason: "verified-event-fetch",
		})
	}
}
