package main

// Opt-in live field-study QA. This is deliberately skipped in ordinary test
// runs: it publishes benign, uniquely tagged test content to a real Nostr
// relay and uploads the resulting named-cohort snapshots to a study collector.
// Required env:
//   HYFAE_LIVE_RELAY=wss://relay.nostr.net
//   HYFAE_STUDY_COLLECTOR=http://127.0.0.1:18787/v1/study/events
//   HYFAE_STUDY_TOKEN=local-ingest-token (when the collector requires one)

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

type liveCohortUser struct {
	name      string
	relay     string
	installID string
	pubkey    string
	ch        chan []byte
	nextID    int
}

func TestLiveNamedCohortRelayQA(t *testing.T) {
	relay := os.Getenv("HYFAE_LIVE_RELAY")
	collector := os.Getenv("HYFAE_STUDY_COLLECTOR")
	if relay == "" || collector == "" {
		t.Skip("set HYFAE_LIVE_RELAY and HYFAE_STUDY_COLLECTOR for real-relay cohort QA")
	}
	if relay == "1" || relay == "default" {
		relay = "wss://relay.nostr.net"
	}
	previousDialer := peerDialer
	peerDialer = func() network.Dialer { return &network.WSSDialer{DialTimeout: 10 * time.Second} }
	t.Cleanup(func() {
		ShutdownEngine()
		peerDialer = previousDialer
	})

	runID := time.Now().UTC().Format("20060102-150405")
	tags := []string{"hyfae-e2e", "hyfae-study", "hyfae-live-" + runID}
	start := time.Now().Add(48 * time.Hour).Unix()

	alice := liveCohortBoot(t, relay, runID, "QA Alice "+runID)
	alicePost := liveCohortPost(t, alice, "Alice live relay post "+runID, tags)
	aliceEvent := liveCohortCalendar(t, alice, "Alice relay meetup "+runID, "Alice calendar description "+runID, "Prague QA", tags, start)
	liveCohortObserveOwn(t, alice, alicePost, aliceEvent)
	liveCohortExport(t, alice, collector)
	ShutdownEngine()

	bob := liveCohortBoot(t, relay, runID, "QA Bob "+runID)
	liveCohortFollow(t, bob, alice.pubkey)
	liveCohortIngestTargets(t, bob, alicePost, aliceEvent)
	bobPost := liveCohortPost(t, bob, "Bob live relay post "+runID, tags)
	bobComment := liveCohortComment(t, bob, alicePost, "Bob comment on Alice "+runID)
	bobRepost := liveCohortRepost(t, bob, alicePost)
	bobEventRepost := liveCohortRepost(t, bob, aliceEvent)
	liveCohortObserveOwn(t, bob, bobPost, bobComment, bobRepost, bobEventRepost)
	liveCohortRequireSearchHit(t, bob, "Alice relay meetup "+runID, aliceEvent, network.KindCalendarEvent, bob.pubkey)
	liveCohortRequireBoostedPost(t, bob, bob.pubkey, alicePost)
	liveCohortRequireBoostedCalendar(t, bob, bob.pubkey, aliceEvent)
	liveCohortExport(t, bob, collector)
	ShutdownEngine()

	carol := liveCohortBoot(t, relay, runID, "QA Carol "+runID)
	liveCohortFollow(t, carol, alice.pubkey, bob.pubkey)
	liveCohortIngestTargets(t, carol, alicePost, bobPost)
	carolPost := liveCohortPost(t, carol, "Carol live relay post "+runID, tags)
	carolComment := liveCohortComment(t, carol, alicePost, "Carol comment on Alice "+runID)
	carolRepost := liveCohortRepost(t, carol, bobPost)
	carolEvent := liveCohortCalendar(t, carol, "Carol relay workshop "+runID, "Carol calendar description "+runID, "Brno QA", tags, start+3600)
	liveCohortObserveOwn(t, carol, carolPost, carolComment, carolRepost, carolEvent)
	liveCohortRequireSearchHit(t, carol, "Bob live relay post "+runID, bobPost, network.KindTextNote, carol.pubkey)
	liveCohortRequireBoostedPost(t, carol, carol.pubkey, bobPost)
	liveCohortExport(t, carol, collector)
	ShutdownEngine()

	t.Logf("live relay QA complete: run=%s users=%s,%s,%s posts=3 comments=2 reposts=3 calendarEvents=2", runID, alice.installID, bob.installID, carol.installID)
}

func liveCohortBoot(t *testing.T, relay, runID, name string) *liveCohortUser {
	t.Helper()
	ch := make(chan []byte, 256)
	eventSink = func(raw []byte) { ch <- raw }
	config, err := json.Marshal(map[string]any{
		"dataDir": t.TempDir(), "createAccount": true, "password": testPassphrase,
		"blossomServer": "off", "disableBootstrapRelays": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("live boot %s: %v", name, err)
	}
	user := &liveCohortUser{name: name, relay: relay, ch: ch, nextID: 1}
	who := liveCohortCall(t, user, "identity", "whoami", "query", map[string]any{})
	var identity struct {
		Pubkey string `json:"pubkey"`
	}
	liveCohortDecode(t, who.Payload, &identity)
	if identity.Pubkey == "" {
		t.Fatal("live identity.whoami returned no pubkey")
	}
	user.pubkey = identity.Pubkey
	digest := sha256.Sum256([]byte(runID + ":" + user.pubkey))
	user.installID = hex.EncodeToString(digest[:])[:32]

	add := liveCohortCall(t, user, "relay", "add", "command", map[string]any{"url": relay, "relayType": "outbox"})
	var added struct {
		OK bool `json:"ok"`
	}
	liveCohortDecode(t, add.Payload, &added)
	if !added.OK {
		t.Fatalf("relay.add did not connect %s", relay)
	}
	liveCohortCall(t, user, "profile", "set", "command", map[string]any{"name": name, "about": "Clearly labelled Hyfae live relay QA " + runID})
	t.Logf("live user ready: %s install=%s pubkey=%s", name, user.installID, user.pubkey)
	return user
}

func liveCohortCall(t *testing.T, user *liveCohortUser, module, operation, requestType string, payload any) EngineEvent {
	t.Helper()
	id := user.nextID
	user.nextID++
	req := EngineRequest{RequestID: id, Module: module, Operation: operation, Type: requestType, Payload: json.RawMessage(mustJSON(t, payload))}
	encoded, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	EnqueueRequest(string(encoded))
	evt := waitForRequest(t, user.ch, id, 35*time.Second)
	if evt.Type != "result" {
		t.Fatalf("%s.%s for %s returned %s: %s", module, operation, user.name, evt.Type, evt.Payload)
	}
	return evt
}

func liveCohortDecode(t *testing.T, raw json.RawMessage, target any) {
	t.Helper()
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatalf("decode live response: %v: %s", err, raw)
	}
}

func liveCohortPost(t *testing.T, user *liveCohortUser, content string, tags []string) string {
	t.Helper()
	evt := liveCohortCall(t, user, "post", "create", "command", map[string]any{"content": content, "tags": tags})
	var response struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
		Published bool `json:"published"`
	}
	liveCohortDecode(t, evt.Payload, &response)
	if response.Note.ID == "" || !response.Published {
		t.Fatalf("post.create for %s: id=%q published=%v", user.name, response.Note.ID, response.Published)
	}
	return response.Note.ID
}

func liveCohortCalendar(t *testing.T, user *liveCohortUser, title, description, location string, tags []string, start int64) string {
	t.Helper()
	evt := liveCohortCall(t, user, "calendar", "create", "command", map[string]any{
		"title": title, "description": description, "location": location,
		"placeTag": "prague", "tags": tags, "start": start, "end": start + 3600,
	})
	var response struct {
		Event struct {
			ID string `json:"id"`
		} `json:"event"`
		Published bool `json:"published"`
	}
	liveCohortDecode(t, evt.Payload, &response)
	if response.Event.ID == "" || !response.Published {
		t.Fatalf("calendar.create for %s: id=%q published=%v", user.name, response.Event.ID, response.Published)
	}
	return response.Event.ID
}

func liveCohortComment(t *testing.T, user *liveCohortUser, rootID, content string) string {
	t.Helper()
	evt := liveCohortCall(t, user, "comment", "create", "command", map[string]any{
		"rootId": rootID, "parentId": rootID, "content": content, "agreement": 0.6, "quality": 0.8,
	})
	var response struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
		Published bool `json:"published"`
	}
	liveCohortDecode(t, evt.Payload, &response)
	if response.Comment.ID == "" || !response.Published {
		t.Fatalf("comment.create for %s: id=%q published=%v", user.name, response.Comment.ID, response.Published)
	}
	return response.Comment.ID
}

func liveCohortRepost(t *testing.T, user *liveCohortUser, postID string) string {
	t.Helper()
	evt := liveCohortCall(t, user, "post", "repost", "command", map[string]any{"postId": postID})
	var response struct {
		Repost struct {
			EventID string `json:"repostEventId"`
		} `json:"repost"`
		Published bool `json:"published"`
	}
	liveCohortDecode(t, evt.Payload, &response)
	if response.Repost.EventID == "" || !response.Published {
		t.Fatalf("post.repost for %s: id=%q published=%v", user.name, response.Repost.EventID, response.Published)
	}
	return response.Repost.EventID
}

func liveCohortFollow(t *testing.T, user *liveCohortUser, pubkeys ...string) {
	t.Helper()
	for _, pubkey := range pubkeys {
		liveCohortCall(t, user, "follow", "add", "command", map[string]any{"pubkey": pubkey})
	}
}

func liveCohortWaitFilter(t *testing.T, relay string, filter network.Filter, complete func([]network.Note) bool) []network.Note {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	var lastErr error
	for attempt := 1; time.Now().Before(deadline); attempt++ {
		dialer := &network.WSSDialer{DialTimeout: 10 * time.Second}
		conn, err := dialer.Dial(network.Address{Transport: network.TransportWSS, Addr: relay})
		if err == nil {
			var notes []network.Note
			notes, err = conn.Query(filter)
			conn.Close()
			if err == nil {
				verified := make([]network.Note, 0, len(notes))
				for _, note := range notes {
					var event nostr.Event
					if json.Unmarshal(note.Raw, &event) != nil {
						continue
					}
					ok, signatureErr := event.CheckSignature()
					if signatureErr == nil && ok {
						verified = append(verified, note)
					}
				}
				if complete(verified) {
					return verified
				}
			}
		}
		lastErr = err
		time.Sleep(400 * time.Millisecond)
	}
	t.Fatalf("real relay query did not satisfy filter %+v before timeout; last error: %v", filter, lastErr)
	return nil
}

func liveCohortFetchIDs(t *testing.T, relay string, ids ...string) map[string]network.Note {
	t.Helper()
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	notes := liveCohortWaitFilter(t, relay, network.Filter{IDs: ids, Limit: len(ids)}, func(notes []network.Note) bool {
		found := 0
		for _, note := range notes {
			if wanted[note.ID] {
				found++
			}
		}
		return found == len(ids)
	})
	byID := make(map[string]network.Note, len(ids))
	for _, note := range notes {
		byID[note.ID] = note
	}
	return byID
}

func liveCohortIngestTargets(t *testing.T, user *liveCohortUser, ids ...string) {
	t.Helper()
	notes := liveCohortFetchIDs(t, user.relay, ids...)
	for _, id := range ids {
		if err := store.Notes().Save(context.Background(), notes[id]); err != nil {
			t.Fatalf("ingest relay target %s for %s: %v", id, user.name, err)
		}
		if err := store.Notes().SaveOrigins(context.Background(), id, []string{user.relay}); err != nil {
			t.Fatalf("record target origin %s for %s: %v", id, user.name, err)
		}
	}
}

func liveCohortObserveOwn(t *testing.T, user *liveCohortUser, ids ...string) {
	t.Helper()
	// A relay subscription/publish race must not turn into a false product
	// failure. Retry the persisted signed note directly once; any actual
	// rejection is fatal and names the relay instead of disappearing into the
	// asynchronous publisher. Repost wrappers have no stored Raw row and are
	// still verified through their original publish below.
	dialer := &network.WSSDialer{DialTimeout: 10 * time.Second}
	conn, err := dialer.Dial(network.Address{Transport: network.TransportWSS, Addr: user.relay})
	if err != nil {
		t.Fatalf("direct observation connection for %s: %v", user.name, err)
	}
	for _, id := range ids {
		note, getErr := store.Notes().Get(context.Background(), id)
		if getErr != nil || len(note.Raw) == 0 {
			continue
		}
		if err := conn.Publish(note); err != nil {
			conn.Close()
			t.Fatalf("direct signed publish %s for %s: %v", id, user.name, err)
		}
	}
	conn.Close()
	liveCohortFetchIDs(t, user.relay, ids...)
	for _, id := range ids {
		if err := store.Notes().SaveOrigins(context.Background(), id, []string{user.relay}); err != nil {
			t.Fatalf("record own origin %s for %s: %v", id, user.name, err)
		}
	}
	t.Logf("real relay returned %d signed authored items for %s", len(ids), user.name)
}

func liveCohortRequireSearchHit(t *testing.T, user *liveCohortUser, query, wantID string, wantKind int, wantReposter string) {
	t.Helper()
	evt := liveCohortCall(t, user, "search", "query", "query", map[string]any{"query": query, "scopes": []string{"posts"}, "limit": 10})
	var response struct {
		Posts []struct {
			ID        string   `json:"id"`
			Kind      int      `json:"kind"`
			BoostedBy []string `json:"boostedBy"`
		} `json:"posts"`
	}
	liveCohortDecode(t, evt.Payload, &response)
	if len(response.Posts) != 1 {
		t.Fatalf("main search %q for %s returned %d rows, want one target: %+v", query, user.name, len(response.Posts), response.Posts)
	}
	hit := response.Posts[0]
	if hit.ID != wantID || hit.Kind != wantKind || len(hit.BoostedBy) != 1 || hit.BoostedBy[0] != wantReposter {
		t.Fatalf("main search %q hit = %+v, want target=%s kind=%d reposter=%s", query, hit, wantID, wantKind, wantReposter)
	}
	t.Logf("main search returned one target-shaped hit for %s", user.name)
}

func liveCohortRequireBoostedPost(t *testing.T, user *liveCohortUser, reposter, wantID string) {
	t.Helper()
	evt := liveCohortCall(t, user, "post", "feed", "query", map[string]any{"boostedBy": []string{reposter}, "limit": 10})
	var response struct {
		Posts []struct {
			Note struct {
				ID   string `json:"id"`
				Kind int    `json:"kind"`
			} `json:"note"`
			BoostedBy []string `json:"boostedBy"`
		} `json:"posts"`
	}
	liveCohortDecode(t, evt.Payload, &response)
	if len(response.Posts) != 1 {
		t.Fatalf("boost feed for %s returned %d rows, want one target: %+v", user.name, len(response.Posts), response.Posts)
	}
	row := response.Posts[0]
	if row.Note.ID != wantID || row.Note.Kind != network.KindTextNote || len(row.BoostedBy) != 1 || row.BoostedBy[0] != reposter {
		t.Fatalf("boost feed row for %s = %+v, want target=%s reposter=%s", user.name, row, wantID, reposter)
	}
	t.Logf("boost feed returned inline target post for %s", user.name)
}

func liveCohortRequireBoostedCalendar(t *testing.T, user *liveCohortUser, reposter, wantID string) {
	t.Helper()
	evt := liveCohortCall(t, user, "calendar", "feed", "query", map[string]any{"boostedBy": []string{reposter}, "limit": 10})
	var response struct {
		Events []struct {
			ID            string `json:"id"`
			FriendBoosted bool   `json:"friendBoosted"`
		} `json:"events"`
	}
	liveCohortDecode(t, evt.Payload, &response)
	if len(response.Events) != 1 || response.Events[0].ID != wantID || !response.Events[0].FriendBoosted {
		t.Fatalf("calendar boost feed for %s = %+v, want target=%s friendBoosted=true", user.name, response.Events, wantID)
	}
	t.Logf("calendar feed returned inline boosted event for %s", user.name)
}

func liveCohortExport(t *testing.T, user *liveCohortUser, collector string) {
	t.Helper()
	evt := liveCohortCall(t, user, "rendezvous", "studyCohort", "query", map[string]any{})
	line, err := json.Marshal(map[string]any{
		"v": 1, "ts": time.Now().UTC().Format(time.RFC3339), "installId": user.installID,
		"kind": "cohort", "build": "live-relay-qa", "tier": "go-ffi", "cohort": evt.Payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, collector, bytes.NewReader(append(line, '\n')))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	if token := os.Getenv("HYFAE_STUDY_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("upload cohort for %s: %v", user.name, err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), `"stored":1`) {
		t.Fatalf("cohort upload for %s: HTTP %d %s", user.name, response.StatusCode, body)
	}
	t.Logf("named cohort snapshot uploaded for %s", user.name)
}
