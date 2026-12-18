package cmd

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/conormkelly/yts-cli/internal/stats"
	"github.com/conormkelly/yts-cli/internal/transcript"
)

func TestStatsCountsARecordedFetchOnceAcrossRepeatFetches(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	video := &transcript.Video{ID: "Dpx-Us_J-EI", Title: "Test", Length: 83*time.Minute + 20*time.Second}

	var warnings strings.Builder
	recordFetch(&warnings, video)
	recordFetch(&warnings, video)
	if warnings.Len() != 0 {
		t.Fatalf("recordFetch warned: %s", warnings.String())
	}

	out, err := executeIsolatedIn(t, dir, "stats")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	for _, row := range []string{"last 7 days", "last 30 days", "all time"} {
		if got, want := countsIn(out, row), "1 1h 23m"; got != want {
			t.Errorf("%s row = %q, want %q\nfull output:\n%s", row, got, want, out)
		}
	}
}

func TestStatsWithNoHistoryShowsZeroes(t *testing.T) {
	out, err := executeIsolated(t, "stats")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if got, want := countsIn(out, "all time"), "0 0m"; got != want {
		t.Errorf("all time row = %q, want %q", got, want)
	}
}

func TestRecordFetchWarnsInsteadOfFailingWhenHistoryCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	path, err := stats.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	// A directory where the history file should be makes the append fail.
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}

	var warnings strings.Builder
	recordFetch(&warnings, &transcript.Video{ID: "Dpx-Us_J-EI"})
	if !strings.Contains(warnings.String(), "not counted in yts stats") {
		t.Errorf("warning = %q, want a not-counted warning", warnings.String())
	}
}

func TestFormatSavedRoundsToTheMinuteAndDropsZeroHours(t *testing.T) {
	for in, want := range map[time.Duration]string{
		0:                               "0m",
		29 * time.Second:                "0m",
		12*time.Minute + 31*time.Second: "13m",
		26*time.Hour + 5*time.Minute:    "26h 05m",
	} {
		if got := formatSaved(in); got != want {
			t.Errorf("formatSaved(%v) = %q, want %q", in, got, want)
		}
	}
}

// countsIn returns the fields after label on its row of the stats table,
// joined by single spaces, so column widths don't matter.
func countsIn(out, label string) string {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, label); ok {
			return strings.Join(strings.Fields(rest), " ")
		}
	}
	return ""
}
