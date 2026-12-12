package engine

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

// rateTestTorrent writes a payload into a new directory and returns that
// directory with the payload's metainfo.
func rateTestTorrent(t *testing.T) (string, *metainfo.MetaInfo) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "payload.bin")
	if err := os.WriteFile(path, bytes.Repeat([]byte{0xCD}, 256*1024), 0o644); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	info := metainfo.Info{PieceLength: 16 * 1024}
	if err := info.BuildFromFilePath(path); err != nil {
		t.Fatalf("build info: %v", err)
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		t.Fatalf("marshal info: %v", err)
	}
	return dir, &metainfo.MetaInfo{InfoBytes: infoBytes}
}

// addToLocalClient adds mi to a client that talks to nothing but peers it's
// explicitly given.
func addToLocalClient(t *testing.T, dataDir string, mi *metainfo.MetaInfo) (*torrent.Client, *torrent.Torrent) {
	t.Helper()
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = dataDir
	cfg.ListenPort = 0
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.NoDefaultPortForwarding = true
	cfg.Seed = true
	client, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	tor, err := client.AddTorrent(mi)
	if err != nil {
		t.Fatalf("add torrent: %v", err)
	}
	return client, tor
}

// Data already on disk from an earlier run must not show up as download
// speed, however late it's verified.
func TestRateTracker_ExistingDataIsNotCountedAsDownload(t *testing.T) {
	dir, mi := rateTestTorrent(t)
	_, tor := addToLocalClient(t, dir, mi)

	tracker := newRateTracker(tor)
	if err := tor.VerifyDataContext(context.Background()); err != nil {
		t.Fatalf("verify: %v", err)
	}

	st := tracker.snapshot()
	if st.DownloadedBytes != st.TotalBytes {
		t.Fatalf("downloaded = %d of %d, want the existing data to be complete", st.DownloadedBytes, st.TotalBytes)
	}
	if st.DownloadRateBps != 0 {
		t.Fatalf("rate = %f B/s, want 0", st.DownloadRateBps)
	}
}

func TestRateTracker_ReportsDataReceivedFromPeers(t *testing.T) {
	seedDir, mi := rateTestTorrent(t)
	seeder, seed := addToLocalClient(t, seedDir, mi)
	if err := seed.VerifyDataContext(context.Background()); err != nil {
		t.Fatalf("verify seed: %v", err)
	}

	_, leech := addToLocalClient(t, t.TempDir(), mi)
	tracker := newRateTracker(leech)
	leech.AddClientPeer(seeder)
	leech.DownloadAll()

	select {
	case <-leech.Complete().On():
	case <-time.After(30 * time.Second):
		t.Fatal("download did not complete")
	}

	if st := tracker.snapshot(); st.DownloadRateBps <= 0 {
		t.Fatalf("rate = %f B/s after downloading, want it above 0", st.DownloadRateBps)
	}
}
