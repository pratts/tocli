package store

import (
	"os"
	"strings"
	"testing"
)

func TestErrorLine(t *testing.T) {
	marker := runMarkerPrefix + "2026-01-01T00:00:00Z ===\n"
	cases := map[string]struct{ log, want string }{
		"panic beats trailing stack": {marker + "noise\npanic: false\n\ngoroutine 1 [running]:\n\tfile.go:1\n", "panic: false"},
		"fatal error":                {marker + "fatal error: concurrent map writes\nstack\n", "fatal error: concurrent map writes"},
		"last line otherwise":        {marker + "warning\ntocli: create torrent client: boom\n\n", "tocli: create torrent client: boom"},
		"earlier run ignored":        {marker + "panic: old\n" + marker + "tocli: new\n", "tocli: new"},
		"silent run after a panic":   {marker + "panic: old\n" + marker, ""},
		"log without a marker":       {"panic: old format\nstack\n", "panic: old format"},
		"control characters":         {"tocli: bad \x1b[31mname\n", "tocli: bad  [31mname"},
		"empty":                      {"", ""},
	}
	for name, c := range cases {
		if got := errorLine(c.log); got != c.want {
			t.Errorf("%s: errorLine = %q, want %q", name, got, c.want)
		}
	}
}

func TestLastError_ReadsOnlyTheTailOfALargeLog(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	id := "biglog0001"
	if err := InitTorrentDir(id); err != nil {
		t.Fatal(err)
	}
	path, err := LogPath(id)
	if err != nil {
		t.Fatal(err)
	}
	log := "panic: too far back\n" + strings.Repeat("x\n", logTailBytes) + "tocli: recent\n"
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LastError(id); got != "tocli: recent" {
		t.Fatalf("LastError = %q, want %q", got, "tocli: recent")
	}
}
