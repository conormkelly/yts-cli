package stats

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func daysAgo(d int) time.Time { return now.AddDate(0, 0, -d) }

func TestAppendThenLoadRoundTripsEntriesAndCreatesTheDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "history.jsonl")
	want := []Entry{
		{ID: "aaaaaaaaaaa", Title: "First", Seconds: 600, At: daysAgo(2)},
		{ID: "bbbbbbbbbbb", Title: "Second", Seconds: 90, At: daysAgo(1)},
	}
	for _, e := range want {
		if err := Append(path, e); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}

	got, _, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].ID || got[i].Title != want[i].Title ||
			got[i].Seconds != want[i].Seconds || !got[i].At.Equal(want[i].At) {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestLoadOfAMissingHistoryIsEmptyNotAnError(t *testing.T) {
	got, _, err := Load(filepath.Join(t.TempDir(), "history.jsonl"))
	if err != nil || len(got) != 0 {
		t.Fatalf("Load = %v, %v; want no entries and no error", got, err)
	}
}

func TestLoadSkipsCorruptLinesAndCountsThemSoOneBadWriteDoesNotLoseTheRest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	if err := Append(path, Entry{ID: "aaaaaaaaaaa", Seconds: 1, At: now}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	// A write cut short, then a line longer than bufio.Scanner's 64 KiB limit.
	f.WriteString(`{"id":"trunc` + "\n")
	f.WriteString(`{"id":"bbbbbbbbbbb","title":"` + strings.Repeat("x", 100000) + `","seconds":2}` + "\n")
	f.Close()
	if err := Append(path, Entry{ID: "ccccccccccc", Seconds: 3, At: now}); err != nil {
		t.Fatal(err)
	}

	got, skipped, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if skipped != 1 {
		t.Errorf("skipped = %d, want 1", skipped)
	}
	var ids []string
	for _, e := range got {
		ids = append(ids, e.ID)
	}
	if want := "aaaaaaaaaaa bbbbbbbbbbb ccccccccccc"; strings.Join(ids, " ") != want {
		t.Errorf("ids = %v, want %s", ids, want)
	}
}

func TestHistoryIsReadableOnlyByItsOwner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not use Unix permission bits")
	}
	path := filepath.Join(t.TempDir(), "yts", "history.jsonl")
	if err := Append(path, Entry{ID: "aaaaaaaaaaa", At: now}); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", p, got, want)
		}
	}
}

func TestSummarizeCountsEachVideoOnceInThePeriodOfItsFirstFetch(t *testing.T) {
	entries := []Entry{
		{ID: "old", Seconds: 3600, At: daysAgo(40)},
		{ID: "month", Seconds: 1200, At: daysAgo(10)},
		{ID: "week", Seconds: 600, At: daysAgo(3)},
		// Fetching "old" again this week must not count it as saved twice,
		// nor move it into this week.
		{ID: "old", Seconds: 3600, At: daysAgo(1)},
	}

	got := Summarize(entries, now)

	want := []Period{
		{Label: "last 7 days", Videos: 1, Saved: 10 * time.Minute},
		{Label: "last 30 days", Videos: 2, Saved: 30 * time.Minute},
		{Label: "all time", Videos: 3, Saved: 90 * time.Minute},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d periods, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("period %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
