package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pratts/tocli/internal/config"
	"github.com/pratts/tocli/internal/engine"
	"github.com/pratts/tocli/internal/portpool"
	"github.com/pratts/tocli/internal/store"
)

// TestRemoveTorrentReleasesPortClaim covers the second half of #40: a
// claim used to survive `tocli remove` because only the __run process's
// deferred Release touched the registry, so a removed torrent kept its
// port out of the range forever.
func TestRemoveTorrentReleasesPortClaim(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cfg := config.Default()
	cfg.PortRangeStart = 41000
	cfg.PortRangeEnd = 41005
	if err := config.Save(&cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	const id = "removeme"
	port, ephemeral, err := portpool.Claim(id, cfg)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if ephemeral || port == 0 {
		t.Fatalf("claim = (%d, %v), want a real port", port, ephemeral)
	}

	tc := &store.TorrentConfig{
		ID:       id,
		Name:     "remove-me",
		SavePath: filepath.Join(t.TempDir(), "data"),
		Status:   store.StatusPaused,
	}
	dir, err := store.TorrentDir(id)
	if err != nil {
		t.Fatalf("torrent dir: %v", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create torrent dir: %v", err)
	}
	if err := store.SaveTorrentConfig(tc); err != nil {
		t.Fatalf("save torrent config: %v", err)
	}

	if _, err := engine.RemoveTorrent(id, false); err != nil {
		t.Fatalf("remove torrent: %v", err)
	}

	reg, err := store.LoadPortRegistry()
	if err != nil {
		t.Fatalf("load port registry: %v", err)
	}
	if holder, taken := reg.Ports[port]; taken {
		t.Fatalf("port %d is still claimed by %q after remove", port, holder)
	}

	// The freed port must be claimable again, i.e. it really went back to
	// the bottom of the range rather than just being dropped from the map.
	again, ephemeral, err := portpool.Claim("next", cfg)
	if err != nil {
		t.Fatalf("claim after remove: %v", err)
	}
	if ephemeral || again != port {
		t.Fatalf("claim after remove = (%d, %v), want (%d, false)", again, ephemeral, port)
	}
}
