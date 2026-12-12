package engine_test

import (
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/pratts/tocli/internal/process"
	"github.com/pratts/tocli/internal/store"
)

// TestRun_SigtermDuringStartupRecordsPaused covers `pause` arriving before
// the child has finished starting up. Holding the port registry lock parks
// the child inside portpool.Claim, so the signal is guaranteed to land
// mid-startup rather than depending on timing.
func TestRun_SigtermDuringStartupRecordsPaused(t *testing.T) {
	binPath, err := buildTocliBinary()
	if err != nil {
		t.Fatalf("build tocli: %v", err)
	}

	t.Setenv("HOME", t.TempDir())
	id := "early0001a"
	setUpSyntheticTorrent(t, id)

	registryLock, err := store.PortRegistryLockPath()
	if err != nil {
		t.Fatalf("registry lock path: %v", err)
	}
	unblock, err := process.AcquireLock(registryLock)
	if err != nil {
		t.Fatalf("hold registry lock: %v", err)
	}
	defer unblock()

	cmd := exec.Command(binPath, "__run", id)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	defer cmd.Process.Kill()

	// A fixed wait, not a probe of the per-torrent lock: a probe that won
	// the race would make the child's own non-blocking acquire fail.
	time.Sleep(time.Second)

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal child: %v", err)
	}
	if err := unblock(); err != nil {
		t.Fatalf("release registry lock: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("child did not exit cleanly: %v", err)
	}

	tc, err := store.LoadTorrentConfig(id)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if tc.Status != store.StatusPaused {
		t.Fatalf("status = %q, want %q", tc.Status, store.StatusPaused)
	}
	reg, err := store.LoadPortRegistry()
	if err != nil {
		t.Fatalf("load port registry: %v", err)
	}
	if len(reg.Ports) != 0 {
		t.Fatalf("port claims left behind: %v", reg.Ports)
	}
}
