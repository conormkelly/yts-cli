// Package stats keeps a history of fetched videos, one JSON object per line,
// and totals the watch time they saved.
package stats

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Entry is one fetch of a video.
type Entry struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Seconds int64     `json:"seconds"`
	At      time.Time `json:"at"`
}

// Period is the number of distinct videos first fetched in a time window
// and their combined length.
type Period struct {
	Label  string
	Videos int
	Saved  time.Duration
}

// DefaultPath is history.jsonl in the user's config directory, under yts.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to find config directory: %w", err)
	}
	return filepath.Join(dir, "yts", "history.jsonl"), nil
}

// Append adds e to the history at path, creating the file and its directory
// if needed. Both are private to the user: the history is a viewing record.
func Append(path string, e Entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("failed to encode history entry: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("failed to create history directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("failed to open history: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return fmt.Errorf("failed to write history: %w", err)
	}
	return f.Close()
}

// Load reads the history at path. A missing file is an empty history. Lines
// that are not valid entries, such as a write cut short by a full disk, are
// skipped and counted, so one bad line never hides the rest.
func Load(path string) (entries []Entry, skipped int, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("failed to open history: %w", err)
	}
	defer f.Close()

	// bufio.Reader rather than Scanner, which fails on lines over 64 KiB.
	r := bufio.NewReader(f)
	for {
		line, readErr := r.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var e Entry
			if json.Unmarshal(line, &e) == nil {
				entries = append(entries, e)
			} else {
				skipped++
			}
		}
		if readErr == io.EOF {
			return entries, skipped, nil
		}
		if readErr != nil {
			return nil, 0, fmt.Errorf("failed to read history: %w", readErr)
		}
	}
}

// Summarize totals the last 7 days, the last 30 days and all time as of now.
// A video fetched more than once counts once, at its first fetch: reading a
// second summary of it saved no more watch time.
func Summarize(entries []Entry, now time.Time) []Period {
	periods := []Period{{Label: "last 7 days"}, {Label: "last 30 days"}, {Label: "all time"}}
	since := []time.Time{now.AddDate(0, 0, -7), now.AddDate(0, 0, -30), {}}

	first := map[string]Entry{}
	for _, e := range entries {
		if prev, seen := first[e.ID]; !seen || e.At.Before(prev.At) {
			first[e.ID] = e
		}
	}
	for _, e := range first {
		for i := range periods {
			if !e.At.Before(since[i]) {
				periods[i].Videos++
				periods[i].Saved += time.Duration(e.Seconds) * time.Second
			}
		}
	}
	return periods
}
