package post_test

// serve_role_wiring_test.go pins the third ticket-08 wall: serving
// policy takes no moderation role input. network.ServingInputs is the
// gate's entire input surface (network/serve_policy.go: the four
// relationship/service/WoT fields plus the clock), and its fields are
// the compile-shape contract — a role smuggled into serving has to
// appear here first, so a struct-shape pin IS the wiring pin. The
// composition root (cmd/hyfae_ffi/wire_coordination.go servingInputs)
// is checked against it by compilation: it can only ever populate the
// fields this test enumerates.

import (
	"reflect"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestServingInputsCarryNoRoleField(t *testing.T) {
	allowed := map[string]bool{
		// The four questions the gate answers, plus the clock
		// (network/serve_policy.go, ServingInputs' own doc): who reads
		// us, who we read, who served us, the WoT reading, and now.
		"FollowsMe": true,
		"IFollow":   true,
		"ServedUs":  true,
		"Trust":     true,
		// Topic-scoped opinion is evidence, not a vouch/exclusion role.
		"TrustTopic": true,
		"Now":        true,
	}
	tp := reflect.TypeOf(network.ServingInputs{})
	if tp.NumField() == 0 {
		t.Fatal("ServingInputs has no fields — the pin enumerates a vanished struct")
	}
	for i := range tp.NumField() {
		name := tp.Field(i).Name
		if !allowed[name] {
			t.Fatalf("ServingInputs grew field %q — if that field is a moderation role (vouch/exclusion policy), Wall 3 is broken: serving decisions take opinion only, never roles (ADR 0055 section 4)", name)
		}
	}
}
