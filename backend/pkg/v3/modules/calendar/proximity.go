package calendar

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	proximityAlertNamespace = "calendar"
	proximityAlertDocument  = "proximity-alerts"
	maxProximityRadius      = int64(1000000)
)

type geoPoint struct {
	Latitude  float64
	Longitude float64
}

func decodeGeohash(value string) (geoPoint, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" || len(value) > 12 {
		return geoPoint{}, fmt.Errorf("geohash length must be 1..12")
	}
	latMin, latMax := -90.0, 90.0
	lonMin, lonMax := -180.0, 180.0
	even := true
	for _, symbol := range value {
		index := strings.IndexRune("0123456789bcdefghjkmnpqrstuvwxyz", symbol)
		if index < 0 {
			return geoPoint{}, fmt.Errorf("invalid geohash character %q", symbol)
		}
		for bit := 4; bit >= 0; bit-- {
			set := index&(1<<bit) != 0
			if even {
				mid := (lonMin + lonMax) / 2
				if set {
					lonMin = mid
				} else {
					lonMax = mid
				}
			} else {
				mid := (latMin + latMax) / 2
				if set {
					latMin = mid
				} else {
					latMax = mid
				}
			}
			even = !even
		}
	}
	return geoPoint{Latitude: (latMin + latMax) / 2, Longitude: (lonMin + lonMax) / 2}, nil
}

func distanceMeters(from geoPoint, geohash string) (float64, error) {
	to, err := decodeGeohash(geohash)
	if err != nil {
		return 0, err
	}
	const earthRadius = 6371000.0
	lat1 := from.Latitude * math.Pi / 180
	lat2 := to.Latitude * math.Pi / 180
	dLat := (to.Latitude - from.Latitude) * math.Pi / 180
	dLon := (to.Longitude - from.Longitude) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return earthRadius * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a)), nil
}

func pubkeyIn(pubkeys []string, target string) bool {
	for _, pubkey := range pubkeys {
		if pubkey == target {
			return true
		}
	}
	return false
}

type ProximityAlert struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Geohash      string `json:"geohash"`
	RadiusMeters int64  `json:"radiusMeters"`
	CreatedAt    int64  `json:"createdAt"`
}

type storedProximityAlert struct {
	ProximityAlert
	Notified []string `json:"notified,omitempty"`
}

type proximityAlertDoc struct {
	Alerts []storedProximityAlert `json:"alerts"`
}

type ProximityAlertsRequest struct{}

type ProximityAlertsResponse struct {
	Alerts []ProximityAlert `json:"alerts"`
}

type SetProximityAlertRequest struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Geohash      string `json:"geohash"`
	RadiusMeters int64  `json:"radiusMeters"`
}

type SetProximityAlertResponse struct {
	Alert ProximityAlert `json:"alert"`
}

type DeleteProximityAlertRequest struct {
	ID string `json:"id"`
}

type DeleteProximityAlertResponse struct {
	Deleted bool `json:"deleted"`
}

func (c *Calendar) loadProximityAlerts(ctx context.Context) (proximityAlertDoc, int64, error) {
	if c.docs == nil {
		return proximityAlertDoc{}, 0, fmt.Errorf("calendar: no document store configured")
	}
	row, err := c.docs.Get(ctx, proximityAlertNamespace, proximityAlertDocument)
	if errors.Is(err, repository.ErrNotFound) {
		return proximityAlertDoc{}, 1, nil
	}
	if err != nil {
		return proximityAlertDoc{}, 0, err
	}
	var doc proximityAlertDoc
	if err := json.Unmarshal([]byte(row.Body), &doc); err != nil {
		return proximityAlertDoc{}, 0, fmt.Errorf("calendar: proximity alerts corrupt: %w", err)
	}
	return doc, row.Revision + 1, nil
}

func (c *Calendar) saveProximityAlerts(ctx context.Context, doc proximityAlertDoc, revision int64) error {
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: proximityAlertNamespace,
		ID:        proximityAlertDocument,
		Body:      string(raw),
		Revision:  revision,
	})
}

func (c *Calendar) handleProximityAlerts(ctx context.Context, _ ProximityAlertsRequest) (ProximityAlertsResponse, error) {
	doc, _, err := c.loadProximityAlerts(ctx)
	if err != nil {
		return ProximityAlertsResponse{}, err
	}
	out := ProximityAlertsResponse{Alerts: make([]ProximityAlert, 0, len(doc.Alerts))}
	for _, alert := range doc.Alerts {
		out.Alerts = append(out.Alerts, alert.ProximityAlert)
	}
	return out, nil
}

func (c *Calendar) handleSetProximityAlert(ctx context.Context, req SetProximityAlertRequest) (SetProximityAlertResponse, error) {
	geohash := strings.ToLower(strings.TrimSpace(req.Geohash))
	if _, err := decodeGeohash(geohash); err != nil {
		return SetProximityAlertResponse{}, err
	}
	if req.RadiusMeters <= 0 || req.RadiusMeters > maxProximityRadius {
		return SetProximityAlertResponse{}, fmt.Errorf("calendar: radius must be 1..%d meters", maxProximityRadius)
	}
	doc, revision, err := c.loadProximityAlerts(ctx)
	if err != nil {
		return SetProximityAlertResponse{}, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Near " + geohash
	}
	if len(name) > 120 {
		return SetProximityAlertResponse{}, fmt.Errorf("calendar: alert name exceeds the cap")
	}
	alert := ProximityAlert{
		ID: req.ID, Name: name, Geohash: geohash,
		RadiusMeters: req.RadiusMeters, CreatedAt: c.now().Unix(),
	}
	if alert.ID == "" {
		var random [8]byte
		if _, err := rand.Read(random[:]); err != nil {
			return SetProximityAlertResponse{}, err
		}
		alert.ID = hex.EncodeToString(random[:])
	}
	updated := false
	for i := range doc.Alerts {
		if doc.Alerts[i].ID == alert.ID {
			alert.CreatedAt = doc.Alerts[i].CreatedAt
			doc.Alerts[i].ProximityAlert = alert
			updated = true
			break
		}
	}
	if !updated {
		doc.Alerts = append(doc.Alerts, storedProximityAlert{ProximityAlert: alert})
	}
	if err := c.saveProximityAlerts(ctx, doc, revision); err != nil {
		return SetProximityAlertResponse{}, err
	}
	return SetProximityAlertResponse{Alert: alert}, nil
}

func (c *Calendar) handleDeleteProximityAlert(ctx context.Context, req DeleteProximityAlertRequest) (DeleteProximityAlertResponse, error) {
	doc, revision, err := c.loadProximityAlerts(ctx)
	if err != nil {
		return DeleteProximityAlertResponse{}, err
	}
	filtered := doc.Alerts[:0]
	deleted := false
	for _, alert := range doc.Alerts {
		if alert.ID == req.ID {
			deleted = true
			continue
		}
		filtered = append(filtered, alert)
	}
	doc.Alerts = filtered
	if deleted {
		if err := c.saveProximityAlerts(ctx, doc, revision); err != nil {
			return DeleteProximityAlertResponse{}, err
		}
	}
	return DeleteProximityAlertResponse{Deleted: deleted}, nil
}

func (c *Calendar) ingestEvent(ctx module.Context, evt *nostr.Event) error {
	_, priorErr := ctx.Store.Notes().Get(ctx, evt.ID)
	firstIngest := errors.Is(priorErr, repository.ErrNotFound)
	if err := ctx.Store.Notes().Save(ctx, network.NoteFromEvent(*evt)); err != nil {
		return err
	}
	if !firstIngest {
		return nil
	}
	event, ok := eventFromNote(network.NoteFromEvent(*evt))
	if ctx.Notify == nil {
		return nil
	}
	if ok {
		// A row refresh for open calendars and feeds, never a bell row.
		_ = ctx.Notify.Notify(ctx, module.Notification{
			Type: "event.ingested",
			For:  c.self,
			Payload: struct {
				EventID    string `json:"eventId"`
				Coordinate string `json:"coordinate"`
			}{EventID: event.ID, Coordinate: event.Coordinate},
		})
	}
	if !ok || event.Geohash == "" {
		return nil
	}
	now := c.now().Unix()
	if (event.End != 0 && event.End < now) || (event.End == 0 && event.Start < now) {
		return nil
	}
	doc, revision, err := c.loadProximityAlerts(ctx)
	if err != nil {
		return err
	}
	changed := false
	var notifyErr error
	for i := range doc.Alerts {
		alert := &doc.Alerts[i]
		if pubkeyIn(alert.Notified, event.Coordinate) {
			continue
		}
		center, err := decodeGeohash(alert.Geohash)
		if err != nil {
			continue
		}
		meters, err := distanceMeters(center, event.Geohash)
		if err != nil || meters > float64(alert.RadiusMeters) {
			continue
		}
		alert.Notified = append(alert.Notified, event.Coordinate)
		changed = true
		if err := ctx.Notify.Notify(ctx, module.Notification{
			Type: "calendar.proximity",
			For:  c.self,
			Payload: struct {
				AlertID        string `json:"alertId"`
				AlertName      string `json:"alertName"`
				EventID        string `json:"eventId"`
				Title          string `json:"title"`
				Start          int64  `json:"start"`
				Geohash        string `json:"geohash"`
				DistanceMeters int64  `json:"distanceMeters"`
			}{
				AlertID: alert.ID, AlertName: alert.Name, EventID: event.ID,
				Title: event.Title, Start: event.Start, Geohash: event.Geohash,
				DistanceMeters: int64(meters + 0.5),
			},
		}); err != nil && notifyErr == nil {
			notifyErr = err
		}
	}
	if changed {
		if err := c.saveProximityAlerts(ctx, doc, revision); err != nil {
			return err
		}
	}
	return notifyErr
}
