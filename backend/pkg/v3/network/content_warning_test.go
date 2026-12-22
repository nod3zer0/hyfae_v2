package network_test

import (
	"reflect"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestContentWarningTagsRoundTrip(t *testing.T) {
	tags := network.ContentWarningTags([]string{" Flashing ", "cw-gore", "flashing"})
	evt := nostr.Event{Kind: 1, Content: "sensitive", Tags: tags}
	if got, want := network.ContentWarningsFromEvent(&evt), []string{"flashing", "gore"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("warnings = %v, want %v (tags %v)", got, want, tags)
	}
	if tags.Find("content-warning") == nil {
		t.Fatal("NIP-36 approval marker missing")
	}
}

func TestBareContentWarningIsGeneric(t *testing.T) {
	evt := nostr.Event{Tags: nostr.Tags{{"content-warning", "author reason"}}}
	if got := network.ContentWarningsFromEvent(&evt); !reflect.DeepEqual(got, []string{"unspecified"}) {
		t.Fatalf("bare warning = %v", got)
	}
}
