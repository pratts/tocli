package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/pratts/tocli/internal/store"
)

// A paused torrent's state.json still holds the rate and peers from just
// before the pause; only its progress is still true.
func TestList_HidesRateAndPeersWhenNotRunning(t *testing.T) {
	cases := map[string]struct {
		status  store.Status
		running bool
	}{
		"running":   {store.StatusRunning, true},
		"paused":    {store.StatusPaused, false},
		"completed": {store.StatusCompleted, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			id := "stale0001a"
			if err := store.InitTorrentDir(id); err != nil {
				t.Fatal(err)
			}
			// The test's own pid, so a "running" entry counts as alive.
			tc := &store.TorrentConfig{ID: id, Name: "stale", Status: c.status, PID: os.Getpid()}
			if err := store.SaveTorrentConfig(tc); err != nil {
				t.Fatal(err)
			}
			st := &store.State{Percent: 10.5, DownloadRateBps: 2048, ActivePeers: 2, TotalPeers: 514}
			if err := store.SaveState(id, st); err != nil {
				t.Fatal(err)
			}

			list := func(flag string) string {
				out := new(bytes.Buffer)
				root := NewRootCmd("test")
				root.SetArgs([]string{"list", flag})
				root.SetOut(out)
				if err := root.Execute(); err != nil {
					t.Fatalf("list %s: %v", flag, err)
				}
				return out.String()
			}

			table := list("--plain")
			if got := strings.Contains(table, "2/514"); got != c.running {
				t.Errorf("peers shown = %v, want %v:\n%s", got, c.running, table)
			}
			if !strings.Contains(table, "10.5%") {
				t.Errorf("table lost the progress:\n%s", table)
			}

			var entries []listEntry
			if err := json.Unmarshal([]byte(list("--json")), &entries); err != nil {
				t.Fatal(err)
			}
			want := listEntry{ID: id, Name: "stale", Status: string(c.status), Percent: 10.5}
			if c.running {
				want.DownloadRateBps, want.ActivePeers, want.TotalPeers = 2048, 2, 514
			}
			if len(entries) != 1 || entries[0] != want {
				t.Errorf("json = %+v, want %+v", entries, want)
			}
		})
	}
}
