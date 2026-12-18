// Package stats keeps a history of fetched videos, one JSON object per line,
// and totals the watch time they saved.
package stats

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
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
// if needed.
func Append(path string, e Entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("failed to encode history entry: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create history directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("failed to open history: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return fmt.Errorf("failed to write history: %w", err)
	}
	return f.Close()
}

// Load reads the history at path. A missing file is an empty history.
func Load(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to open history: %w", err)
	}
	defer f.Close()

	var entries []Entry
	scanner := bufio.NewScanner(f)
	for n := 1; scanner.Scan(); n++ {
		var e Entry
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, n, err)
		}
		entries = append(entries, e)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read history: %w", err)
	}
	return entries, nil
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
