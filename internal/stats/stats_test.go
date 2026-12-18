package stats

import (
	"os"
	"path/filepath"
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

	got, err := Load(path)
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
	got, err := Load(filepath.Join(t.TempDir(), "history.jsonl"))
	if err != nil || len(got) != 0 {
		t.Fatalf("Load = %v, %v; want no entries and no error", got, err)
	}
}

func TestLoadNamesTheLineOfACorruptEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	if err := Append(path, Entry{ID: "aaaaaaaaaaa", Seconds: 1, At: now}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("{not json\n")
	f.Close()

	_, err = Load(path)
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("Load error = %v, want one naming line 2", err)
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
