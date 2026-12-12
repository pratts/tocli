package store

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
)

const (
	// runMarkerPrefix starts the line that separates one background run's
	// output from the next in log.txt, which is appended to across resumes.
	runMarkerPrefix = "=== tocli run "
	// logTailBytes bounds how much of log.txt is read: `list` and the
	// dashboard call LastError on every refresh.
	logTailBytes   = 64 * 1024
	maxReasonRunes = 200
)

// MarkRunStart appends a run marker to id's log, so LastError never reports
// an earlier run's error for a later one.
func MarkRunStart(id string) error {
	path, err := LogPath(id)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open log file %s: %w", path, err)
	}
	defer f.Close()
	if _, err := fmt.Fprintf(f, "%s%s ===\n", runMarkerPrefix, time.Now().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("write log file %s: %w", path, err)
	}
	return nil
}

// LastError returns the line of id's log that best explains why its latest
// run died, or "" if that run logged nothing (e.g. it was killed -9).
func LastError(id string) string {
	path, err := LogPath(id)
	if err != nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	if info, err := f.Stat(); err == nil && info.Size() > logTailBytes {
		if _, err := f.Seek(-logTailBytes, io.SeekEnd); err != nil {
			return ""
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, logTailBytes))
	if err != nil {
		return ""
	}
	return errorLine(string(data))
}

// errorLine picks the line to report from the latest run in log. A Go panic
// or fatal error wins: it's followed by a stack trace, so it's never the
// last line. Otherwise the last line is what the process said on its way out.
func errorLine(log string) string {
	lines := strings.Split(log, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], runMarkerPrefix) {
			lines = lines[i+1:]
			break
		}
	}

	last := ""
	for _, line := range lines {
		if strings.HasPrefix(line, "panic:") || strings.HasPrefix(line, "fatal error:") {
			return printable(line)
		}
		if strings.TrimSpace(line) != "" {
			last = line
		}
	}
	return printable(last)
}

// printable strips control characters (log text can carry names supplied by
// peers and trackers, and this is echoed to a terminal) and caps the length.
func printable(line string) string {
	clean := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, line)))
	if len(clean) > maxReasonRunes {
		return string(clean[:maxReasonRunes]) + "..."
	}
	return string(clean)
}
