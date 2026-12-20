package network

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type servePolicyFunc func(ServeRequest) Decision

func (fn servePolicyFunc) Decide(request ServeRequest) Decision { return fn(request) }

func TestChargeEvaluatesEveryResourceIndependently(t *testing.T) {
	allowedAuthor := "allowed"
	var seen []Resource
	f := &Fulfiller{serve: servePolicyFunc(func(request ServeRequest) Decision {
		seen = append(seen, request.Resource)
		if request.Resource.Author != allowedAuthor {
			return Decision{Verdict: VerdictDistrusted, Reason: "resource-denied"}
		}
		return Decision{Verdict: VerdictTrusted, Content: NoLimit}
	})}
	notes := []Note{
		{ID: "allowed-event", Author: social.Contact{Node: social.NewNode(allowedAuthor, "")}, Kind: 1, Raw: []byte("one")},
		{ID: "denied-event", Author: social.Contact{Node: social.NewNode("denied", "")}, Kind: 1, Raw: []byte("two")},
	}
	send, bookings := f.charge("requester", notes)
	if len(send) != 1 || send[0].ID != "allowed-event" || len(bookings) != 1 || bookings[0].reserved || bookings[0].used.Bytes != 3 {
		t.Fatalf("mixed-resource charge = send %+v bookings %+v", send, bookings)
	}
	if len(seen) != 2 || seen[0].EventID != "allowed-event" || seen[1].EventID != "denied-event" {
		t.Fatalf("policy resources = %+v", seen)
	}
}

func TestMediaRequestSeparatesObjectAndChunkSize(t *testing.T) {
	request := MediaServeRequest("peer", "sha", "cid", 4096)
	if request.RequestedBytes != 4096 || request.Resource.Bytes != 0 || request.Resource.MediaSHA256 != "sha" || request.Resource.MediaCID != "cid" {
		t.Fatalf("media request = %+v", request)
	}
}
