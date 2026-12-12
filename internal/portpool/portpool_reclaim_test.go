package portpool_test

import (
	"testing"

	"github.com/pratts/tocli/internal/config"
	"github.com/pratts/tocli/internal/portpool"
	"github.com/pratts/tocli/internal/store"
)

// TestReclaimDropsClaimsOfTorrentsThatAreNotRunning covers the first half
// of #40: a claim is only released by the __run process's deferred call,
// so kill -9, OOM or a reboot leaks it. Reclaim is what hands those ports
// back before the next claim is made.
func TestReclaimDropsClaimsOfTorrentsThatAreNotRunning(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cfg := config.Default()
	cfg.PortRangeStart = 41000
	cfg.PortRangeEnd = 41010
	if err := config.Save(&cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	deadPort, _, err := portpool.Claim("dead", cfg)
	if err != nil {
		t.Fatalf("claim dead: %v", err)
	}
	livePort, _, err := portpool.Claim("live", cfg)
	if err != nil {
		t.Fatalf("claim live: %v", err)
	}

	released, err := portpool.Reclaim(func(id string) bool { return id == "live" })
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if released != 1 {
		t.Fatalf("released = %d, want 1", released)
	}

	reg, err := store.LoadPortRegistry()
	if err != nil {
		t.Fatalf("load registry: %v", err)
	}
	if holder, taken := reg.Ports[deadPort]; taken {
		t.Fatalf("dead claim on %d is still held by %q", deadPort, holder)
	}
	if holder, taken := reg.Ports[livePort]; !taken || holder != "live" {
		t.Fatalf("live claim on %d = (%q, %v), want (\"live\", true)", livePort, holder, taken)
	}

	// The reclaimed port goes back to the bottom of the range, and the
	// live torrent's port stays reserved.
	next, ephemeral, err := portpool.Claim("next", cfg)
	if err != nil {
		t.Fatalf("claim next: %v", err)
	}
	if ephemeral || next != deadPort {
		t.Fatalf("claim next = (%d, %v), want (%d, false)", next, ephemeral, deadPort)
	}
}
