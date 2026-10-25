package rtc

import "testing"

// TestWithDefaultsKeepsStunOnly: the no-TURN owner decision is posture,
// and posture cannot rest on nobody typing turn: — on native pion a
// turn: URL in the list IS a TURN client (only the js shim ever
// refused one). withDefaults keeps stun:/stuns: and drops the rest,
// into a fresh slice: the caller's array is never written through.
func TestWithDefaultsKeepsStunOnly(t *testing.T) {
	in := []string{
		"stun:a.example:19302",
		"turn:b.example:3478?transport=udp",
		"stuns:c.example:5349",
		"turns:d.example:443",
	}
	got := Config{IceServers: in}.withDefaults().IceServers

	want := []string{"stun:a.example:19302", "stuns:c.example:5349"}
	if len(got) != len(want) {
		t.Fatalf("ICE list after filter = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ICE list after filter = %v, want %v", got, want)
		}
	}
	if in[1] != "turn:b.example:3478?transport=udp" {
		t.Fatal("filter wrote through the caller's slice")
	}
}
