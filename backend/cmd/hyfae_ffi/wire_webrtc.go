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
// shutdown or re-init (the lifecycleMu holder, shutdownLocked, owns the
// pointer; relayleg.Leg.Stop is idempotent and race-safe against its
// own stand, so no cycle-identity dance is needed here).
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

// defaultTurnServers is the out-of-the-box TURN fallback (media-webrtc
// ticket 09's posture amendment in practice): cross-network pairs —
// phone on mobile data against a NAT'd desktop — need a relayed path
// when direct ICE fails, and the public metered.ca open relay is the
// standard free default (published credentials, multi-port). The
// owner's own coturn overrides this via mediaWebrtc.turnUrls the
// moment one is deployed; third-party relayed media is the trade the
// default makes, and the config field is the way out.
var defaultTurnServers = []string{
	"turn:openrelayproject:openrelayproject@openrelay.metered.ca:80?transport=udp",
	"turn:openrelayproject:openrelayproject@openrelay.metered.ca:80?transport=tcp",
	"turn:openrelayproject:openrelayproject@openrelay.metered.ca:443?transport=udp",
	"turn:openrelayproject:openrelayproject@openrelay.metered.ca:443?transport=tcp",
}

// defaultBlossomServer (the const and its composition use) lives in
// engine.go: the media module's Blossom fallback applies in every build
// shape, including -tags nowebrtc where this file does not compile.

// startWebrtcTier stands the leg. candidates is the swarm module's
// live friend view (nil under nop2p, where the rung declines unseen
// and the media walk never notices it exists); the STUN list defaults
// to relayleg's public three unless config overrides it.
//
// Events use the relay want-list protocol; this tier carries media blob bytes only.
func startWebrtcTier(signer network.SignerOfEvents, selfPub string, mediaMod *media.Media, src *media.WebRTCSource, candidates func(context.Context, string) []string, config engineConfigSpec, store repository.Store) {
	iceServers := relayleg.DefaultIceServers
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.StunUrls) > 0 {
		iceServers = config.MediaWebrtc.StunUrls
	}
	// Ticket 07's TURN fallback: appended after the STUN list, so ICE
	// prefers direct paths and only pairs direct ICE cannot serve fall
	// through to the relay. Resolution order: the reader's persisted
	// override (settings table, via the transport.set op), then the
	// built-in default TURN servers (cross-network pairs out of the
	// box); the fabric harness overrides the manager factory wholesale,
	// so its loopback posture is unaffected.
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.TurnUrls) > 0 {
		iceServers = append(append([]string(nil), iceServers...), config.MediaWebrtc.TurnUrls...)
	} else if store != nil {
		if v, err := store.Settings().Get(context.Background(), "media.turnUrls"); err == nil && strings.TrimSpace(v) != "" {
			var turn []string
			if json.Unmarshal([]byte(v), &turn) == nil && len(turn) > 0 {
				iceServers = append(append([]string(nil), iceServers...), turn...)
			} else {
				iceServers = append(append([]string(nil), iceServers...), defaultTurnServers...)
			}
		} else {
			iceServers = append(append([]string(nil), iceServers...), defaultTurnServers...)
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
	if netServeGate != nil {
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
