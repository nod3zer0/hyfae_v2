//go:build !nowebrtc

package main

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/rtc/relayleg"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// This file is ADR 0038's ship-decision half of the composition seam:
// resolve the config's three states, give the ladder its rung, and
// stand (then stop) the leg. The leg itself — subscription, pumps,
// signing, conversions — is pkg/rtc/relayleg, shared verbatim with the
// hyfsim fabric so the proof runs the app's wiring and not a copy of
// it.
//
// The default is ON: the owner's cohort ships with direct media, and
// the off-switch (config.mediaWebrtc.enabled=false, or a -tags
// nowebrtc build) makes the tier absent rather than disabled — no
// ladder slot, no subscription — so a switched-off node is
// byte-for-byte the pre-feature node on the wire.

// rtcManagerFactory exists so a harness can stand a Manager with test
// timings (the peerDialer pattern); production reads rtc.New directly.
var rtcManagerFactory = rtc.New

// netWebrtcLeg is this Init cycle's leg, nil'd by stopWebrtcTier on
// shutdown or re-init. Writes happen only from code paths holding
// lifecycleMu — the composition root's boot stand, the restart
// closure's stop/stand pair (it snapshots the cycle's liveness under
// the same lock before touching the pointer), and shutdownLocked's
// teardown — so the fire-and-forget stands serialized against each
// other and against a shutdown cannot interleave into a torn-down
// cycle. relayleg.Leg.Stop is idempotent and race-safe against its
// own stand, so no cycle-identity dance is needed here.
var netWebrtcLeg *relayleg.Leg

// webrtcTierEnabled resolves the config's three-state answer: absent
// section or absent enabled flag both mean the default — on. The stub
// twin in wire_webrtc_stub.go answers false unconditionally, which is
// how a nowebrtc build keeps the ladder, the leg, and the wire
// identical to a pre-feature node.
func webrtcTierEnabled(config engineConfigSpec) bool {
	if config.MediaWebrtc == nil || config.MediaWebrtc.Enabled == nil {
		return true
	}
	return *config.MediaWebrtc.Enabled
}

// startWebrtcTier stands the leg. candidates is the swarm module's
// live friend view (nil under nop2p, where the rung declines unseen
// and the media walk never notices it exists); the STUN list defaults
// to relayleg's public three unless config overrides it.
//
// Events use the relay want-list protocol; this tier carries media blob bytes only.
// toIceServers lifts a STUN URL list override into the structured
// ICE shape — STUN entries carry no credentials.
func toIceServers(stun []string) []rtc.ICEServer {
	out := make([]rtc.ICEServer, 0, len(stun))
	for _, u := range stun {
		out = append(out, rtc.ICEServer{URL: u})
	}
	return out
}

func startWebrtcTier(signer network.SignerOfEvents, selfPub string, mediaMod *media.Media, src *media.WebRTCSource, candidates func(context.Context, string) []string, config engineConfigSpec, store repository.Store) {
	iceServers := relayleg.DefaultIceServers
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.StunUrls) > 0 {
		iceServers = toIceServers(config.MediaWebrtc.StunUrls)
	}
	// Ticket 07's TURN fallback: appended after the STUN list, so ICE
	// prefers direct paths and only pairs direct ICE cannot serve fall
	// through to the relay. Resolution order: the reader's persisted
	// override (settings table, via the transport.set op), then the
	// module's default TURN servers (cross-network pairs out of the
	// box); the fabric harness overrides the manager factory wholesale,
	// so its loopback posture is unaffected. Entries are STRUCTURED —
	// turn URLs never carry credentials as userinfo, which is the
	// shape the browser's RTCPeerConnection constructor rejects
	// outright.
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.TurnServers) > 0 {
		iceServers = append(append([]rtc.ICEServer(nil), iceServers...), config.MediaWebrtc.TurnServers...)
	} else if store != nil {
		if v, err := store.Settings().Get(context.Background(), "media.turnServers"); err == nil && strings.TrimSpace(v) != "" {
			var turn []media.TurnServer
			if json.Unmarshal([]byte(v), &turn) == nil && len(turn) > 0 {
				iceServers = append(append([]rtc.ICEServer(nil), iceServers...), turn...)
			} else {
				iceServers = append(append([]rtc.ICEServer(nil), iceServers...), media.DefaultTurnServers...)
			}
		}
	}
	netWebrtcLeg = relayleg.Stand(relayleg.Deps{
		Conn:           netConn,
		Signer:         signer,
		SelfPubkey:     selfPub,
		Media:          mediaMod,
		Source:         src,
		Candidates:     candidates,
		Config:         rtc.Config{IceServers: iceServers, ChunkStore: mediaMod.Chunks()},
		ManagerFactory: rtcManagerFactory,
	})
	// The serve policy's wiring ran earlier in the boot (startBackfill →
	// wireServePolicy), while the leg did not exist yet — the old
	// `netWebrtcLeg != nil` guards at wiring time were dead on every boot,
	// which left the rtc manager without a gate (allowChunk ungated for
	// every peer, the trust-gating default-ON posture silently absent for
	// the blob plane) and the blob plane invisible to the contribution and
	// participation ledgers. Attach now, after the leg stands. Do not
	// construct a second welcome meter here: the relay-content and chunk
	// byte ledgers have to be literally the same one wireServePolicy built.
	if netSharing != nil {
		policy := netSharing.ServingPolicy()
		netWebrtcLeg.ServeChunks(policy, policy)
	} else if netServeGate != nil {
		netWebrtcLeg.ServeChunks(netServeGate, netServeGate.Welcome())
	}
	wireBlobPlaneRecorders(selfPub, store)
}

// wireBlobPlaneRecorders installs the WebRTC leg's ledger recorders
// (media-webrtc ticket 09): one WebRTC fetch session served — first
// verified chunk out or a completed whole-file stream — files the same
// own-pubkey ledger row with kind=blob, the served sha256 as its one
// item, and the requesting peer. The panel count rides the same callback
// so the diagnostics ledger and the durable ledger cannot disagree about
// what this node served. The participation rows ride the split: the
// whole-file dialect books the claim's size once, the chunk dialect
// books each delivered chunk's actual moved size — a session that dies
// after one 16 KiB chunk books 16 KiB, not the whole advertised blob.
func wireBlobPlaneRecorders(selfPub string, store repository.Store) {
	if netWebrtcLeg == nil {
		return
	}
	recordContribution := func(requester string, sha256 string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		raw, err := json.Marshal([]string{sha256})
		if err != nil {
			return
		}
		entry := repository.ContributionEntry{Peer: selfPub, NoteIDs: string(raw), Weight: 1, Kind: repository.ContributionKindBlob, Requester: requester}
		if err := store.Contributions().RecordContribution(ctx, entry); err != nil {
			log.Printf("Contribution ledger write: %v\n", err)
		}
	}
	recordParticipation := func(rec network.ParticipationRecord) {
		if rec.At.IsZero() {
			rec.At = time.Now()
		}
		participation, ok := store.(repository.ParticipationStore)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := participation.Participation().Record(ctx, repository.ParticipationEntry{
			Peer:      rec.Peer,
			Direction: string(rec.Direction),
			Plane:     string(rec.Plane),
			Day:       repository.ParticipationDay(rec.At),
			Items:     int64(rec.Items),
			Bytes:     rec.Bytes,
			Requests:  int64(rec.Requests),
			Answered:  int64(rec.Answered),
			Declined:  int64(rec.Declined),
		}); err != nil {
			log.Printf("Participation ledger write: %v\n", err)
		}
	}
	// The whole-file dialect: one completed stream books the whole
	// payload once — correct there.
	netWebrtcLeg.SetServeRecorder(func(requester string, sha256 string, bytes int64) {
		recordContribution(requester, sha256)
		if netState != nil {
			netState.RecordServed(requester, 1)
		}
		recordParticipation(network.ParticipationRecord{
			Peer:      requester,
			Direction: network.ParticipationOut,
			Plane:     network.ParticipationPlaneBlob,
			Items:     1,
			Bytes:     bytes,
		})
	})
	// The chunk dialect's split (the participation ledger's own
	// invariant — "amounts are what actually moved"): the contribution is
	// once per session (ticket 09), the participation bytes are per
	// delivered chunk with the actual moved size.
	netWebrtcLeg.SetChunkRecorders(
		func(requester string, sha256 string) {
			recordContribution(requester, sha256)
			if netState != nil {
				netState.RecordServed(requester, 1)
			}
		},
		func(requester string, bytes int64) {
			recordParticipation(network.ParticipationRecord{
				Peer:      requester,
				Direction: network.ParticipationOut,
				Plane:     network.ParticipationPlaneBlob,
				Items:     0,
				Bytes:     bytes,
			})
		},
	)
}

// stopWebrtcTier tears the leg down with the other network halves.
// Called from shutdownLocked before netConn.DisconnectAll: the leg
// publishes through netConn, and its in-flight transfer sessions each
// bound themselves (FetchCap/ServeTTL) — drain, not kill.
func stopWebrtcTier() {
	if netWebrtcLeg != nil {
		netWebrtcLeg.Stop()
		netWebrtcLeg = nil
	}
}
