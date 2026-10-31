package hyfsim

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// identityFixture is a persona's device identity, which Persona.Pubkey()
// reads; the export test needs real pubkeys so the line's identity is the
// thing a report would join on.
func identityFixture(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	return id
}

// The run-side half of relays-as-trackers ticket 08: what a node counted must
// land in the run directory as the same struct the app reads, so a budget
// assertion is a field read.

func TestAppendNetStateExportsOneLinePerPersona(t *testing.T) {
	vid := identityFixture(t)

	counted := network.NewNetState(nil, nil)
	counted.RecordEmitted("fetch")
	counted.RecordEmitted("fetch")
	counted.RecordReceived("discovery")
	counted.RecordDeclined("trust-gate")
	counted.SetOwnRelayList([]string{"wss://hub.example"}, time.Now())

	quiet := network.NewNetState(nil, nil)

	dir := t.TempDir()
	d := &Driver{world: &World{runDir: dir, personas: []*Persona{
		{Name: "vera", identity: vid, netState: counted},
		{Name: "jana", identity: vid, netState: quiet},
		// A fake-wire persona stands no catchup legs at all: it must be
		// absent from the export rather than present with zeros, because
		// "stood and counted nothing" and "never stood" are different
		// findings for whoever reads the file.
		{Name: "offline", identity: vid},
	}}}
	require.NoError(t, d.appendNetState(42))

	lines := readNetstate(t, dir)
	require.Len(t, lines, 2, "one line per persona with a recorder, in persona order")
	assert.Equal(t, "vera", lines[0].Persona)
	assert.Equal(t, int64(42), lines[0].Turn)
	assert.Equal(t, vid.Signer.Pubkey(), lines[0].Pubkey)

	assert.Equal(t, 2, lines[0].State.Counters.Emitted.Fetch,
		"the run's figure is the node's figure, not a recount of the wire")
	assert.Equal(t, map[string]int{"trust-gate": 1}, lines[0].State.Providing.Declined)
	assert.Equal(t, []string{"wss://hub.example"}, lines[0].State.Indexing.OwnList.Relays)

	assert.Zero(t, lines[1].State.Counters.Emitted.Fetch, "a stood-but-idle node exports its zeros")
	assert.Zero(t, lines[1].State.Providing.ServedPeers)

	// Appended, not rewritten: a second snapshot extends the series, which is
	// what makes a window's spend a subtraction.
	require.NoError(t, d.appendNetState(92))
	counted.RecordEmitted("fetch")
	require.NoError(t, d.appendNetState(142))
	lines = readNetstate(t, dir)
	require.Len(t, lines, 6)
	// lines is (vera, jana) per snapshot: turn 142's vera row is index 4.
	require.Equal(t, "vera", lines[4].Persona)
	assert.Equal(t, int64(142), lines[4].Turn)
	assert.Equal(t, 3, lines[4].State.Counters.Emitted.Fetch,
		"cumulative counters, so the delta between two turns is the spend")
	assert.Equal(t, 2, lines[2].State.Counters.Emitted.Fetch, "the turn-92 row still says two")
}

func TestAppendNetStateWritesNothingWhenNoLegsStood(t *testing.T) {
	vid := identityFixture(t)
	dir := t.TempDir()
	d := &Driver{world: &World{runDir: dir, personas: []*Persona{{Name: "offline", identity: vid}}}}

	require.NoError(t, d.appendNetState(1))
	_, err := os.Stat(filepath.Join(dir, "netstate.jsonl"))
	assert.True(t, os.IsNotExist(err), "no file, rather than an empty one a report would read as zero activity")
}

func readNetstate(t *testing.T, dir string) []netstateLine {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, "netstate.jsonl"))
	require.NoError(t, err)
	t.Cleanup(func() { f.Close() })
	var out []netstateLine
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var line netstateLine
		require.NoError(t, json.Unmarshal(sc.Bytes(), &line))
		out = append(out, line)
	}
	require.NoError(t, sc.Err())
	return out
}
