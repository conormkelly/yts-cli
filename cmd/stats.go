package cmd

import (
	"fmt"
	"io"
	"time"

	"github.com/conormkelly/yts-cli/internal/stats"
	"github.com/conormkelly/yts-cli/internal/transcript"
	"github.com/spf13/cobra"
)

var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Show how much watch time fetching transcripts has saved",
	Long: `Show how many videos you have fetched and their combined length: time
you would have spent watching them. A video fetched twice counts once.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := stats.DefaultPath()
		if err != nil {
			return err
		}
		entries, skipped, err := stats.Load(path)
		if err != nil {
			return fmt.Errorf("failed to read history: %w", err)
		}
		if skipped > 0 {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: skipped %d unreadable line(s) in %s\n", skipped, path)
		}
		return writeStats(cmd.OutOrStdout(), stats.Summarize(entries, time.Now()))
	},
}

func writeStats(w io.Writer, periods []stats.Period) error {
	const row = "%-14s%8s%13s\n"
	if _, err := fmt.Fprintf(w, row, "", "videos", "time saved"); err != nil {
		return err
	}
	for _, p := range periods {
		if _, err := fmt.Fprintf(w, row, p.Label, fmt.Sprint(p.Videos), formatSaved(p.Saved)); err != nil {
			return err
		}
	}
	return nil
}

func formatSaved(d time.Duration) string {
	d = d.Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh %02dm", h, m)
}

// recordFetch adds video to the history. The transcript has already been
// printed, so a failure here is a warning, not an error.
func recordFetch(warn io.Writer, video *transcript.Video) {
	path, err := stats.DefaultPath()
	if err == nil {
		err = stats.Append(path, stats.Entry{
			ID:      video.ID,
			Title:   video.Title,
			Seconds: int64(video.Length.Round(time.Second) / time.Second),
			At:      time.Now().UTC(),
		})
	}
	if err != nil {
		fmt.Fprintf(warn, "warning: not counted in yts stats: %v\n", err)
	}
}

func init() {
	rootCmd.AddCommand(statsCmd)
}
