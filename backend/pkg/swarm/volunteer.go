//go:build !nop2p

package swarm

import (
	"context"
	"log"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

const (
	VolunteerOfferTTL  = 5 * time.Minute
	VolunteerOfferLoop = VolunteerOfferTTL - 30*time.Second
)

// StartVolunteer runs a background loop publishing Kind 20095 volunteer offers
// and subscribes to incoming upload requests (Kind 20096).
func StartVolunteer(ctx context.Context, db *store.DB, gw *Gateway, peerID string) {
	SetUploadRequestHandler(func(ctx context.Context, db *store.DB, req *UploadRequest) {
		HandleUploadRequest(ctx, db, gw, req)
	})

	publishVolunteerOffer(ctx, db, gw, peerID)

	ticker := time.NewTicker(VolunteerOfferLoop)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			ClearUploadRequestHandler()
			return
		case <-ticker.C:
			publishVolunteerOffer(ctx, db, gw, peerID)
		}
	}
}

func publishVolunteerOffer(ctx context.Context, db *store.DB, gw *Gateway, peerID string) {
	me, err := db.Q.GetUser(ctx)
	if err != nil {
		return
	}

	evt := BuildVolunteerOffer(VolunteerOffer{
		PeerID:       peerID,
		HTTPGateway:  gw.Addr(),
		MaxFileSize:  GatewayMaxUploadSize,
		AcceptedMIME: "*",
	})

	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		log.Printf("[volunteer] Failed to sign offer: %v", err)
		return
	}

	relay.PublishToRelays(ctx, db, &evt)
	log.Printf("[volunteer] Published volunteer offer (gateway=%s)", gw.Addr())
}

// HandleUploadRequest processes an incoming Kind 20096 upload request.
// The volunteer issues a token and responds with Kind 20097.
func HandleUploadRequest(ctx context.Context, db *store.DB, gw *Gateway, req *UploadRequest) {
	me, err := db.Q.GetUser(ctx)
	if err != nil {
		return
	}

	token := gw.IssueUploadToken(req.SHA256, req.MimeType, req.FileSize, req.UploadID)

	evt := BuildUploadAccept(UploadAccept{
		UploadID:    req.UploadID,
		UploadURL:   gw.Addr() + "/upload",
		UploadToken: token,
		TargetPub:   req.AuthorPub,
	})

	if err := evt.Sign(me.EncryptedNostrPriv); err != nil {
		log.Printf("[volunteer] Failed to sign upload accept: %v", err)
		return
	}

	relay.PublishToRelays(ctx, db, &evt)
	log.Printf("[volunteer] Accepted upload request %s from %s (sha256=%s)",
		req.UploadID, req.AuthorPub[:min(8, len(req.AuthorPub))], req.SHA256[:min(8, len(req.SHA256))])
}
