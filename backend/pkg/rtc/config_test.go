package rtc

import "testing"

// TestWithDefaultsFiltersIceSchemes: ticket 07 turned TURN from a
// forbidden scheme into a configured one — withDefaults now keeps all
// four ICE schemes (stun:/stuns:/turn:/turns:) so a host's
// mediaWebrtc.turnUrls actually reaches ICE, while anything that is not
// an ICE scheme still goes (a stray http: URL is a config typo, not a
// relay client anyone asked for). The default list ships STUN-only —
// TURN arrives only by configuration. The filter writes a fresh slice,
// never through the caller's array.
func TestWithDefaultsFiltersIceSchemes(t *testing.T) {
	in := []string{
		"stun:a.example:19302",
		"turn:b.example:3478?transport=udp",
		"stuns:c.example:5349",
		"turns:d.example:443",
		"http:e.example/upload",
	}
	got := Config{IceServers: in}.withDefaults().IceServers

	want := []string{
		"stun:a.example:19302",
		"turn:b.example:3478?transport=udp",
		"stuns:c.example:5349",
		"turns:d.example:443",
	}
	if len(got) != len(want) {
		t.Fatalf("ICE list after filter = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ICE list after filter = %v, want %v", got, want)
		}
	}
	if in[4] != "http:e.example/upload" {
		t.Fatal("filter wrote through the caller's slice")
	}
}
