// cmd/root.go
package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/conormkelly/yts-cli/internal/transcript"
	"github.com/spf13/cobra"
)

var (
	languages         []string
	includeTimestamps bool
)

// defaultLanguages matches the youtube-transcript-api default of English only.
var defaultLanguages = []string{"en"}

const languagesFlagUsage = "caption language codes in priority order, e.g. en,de (exact codes: en does not match en-GB)"

var rootCmd = &cobra.Command{
	Use:   "yts [youtube-url]",
	Short: "Print a YouTube video's transcript, ready to pipe into any LLM",
	Example: `  yts https://youtu.be/VIDEO_ID | claude -p "summarize this"
  yts https://youtu.be/VIDEO_ID | ollama run llama3.2 "what are the key points?"
  yts -t https://youtu.be/VIDEO_ID > transcript.txt`,
	Args: cobra.ExactArgs(1),
	// Execute prints the returned error, so cobra must not print it too.
	SilenceErrors: true,
	// Runs after argument and flag validation, so usage is still shown for
	// those mistakes but not for failures while the command runs.
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		cmd.SilenceUsage = true
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		langs, err := transcript.ParseLanguages(languages)
		if err != nil {
			return fmt.Errorf("invalid --lang: %w", err)
		}

		fetcher, err := transcript.NewTranscriptFetcher()
		if err != nil {
			return fmt.Errorf("failed to initialize transcript fetcher: %w", err)
		}

		video, err := fetcher.Fetch(args[0], langs)
		if err != nil {
			return fmt.Errorf("failed to fetch transcript: %w", err)
		}

		writeTranscript(cmd.OutOrStdout(), video, includeTimestamps)
		recordFetch(cmd.ErrOrStderr(), video)
		return nil
	},
}

func writeTranscript(w io.Writer, video *transcript.Video, timestamps bool) {
	fmt.Fprintf(w, "Title: %s\n\n", video.Title)
	for _, line := range video.Lines {
		if timestamps {
			fmt.Fprintf(w, "[%.1fs]: %s\n", line.Start, line.Text)
		} else {
			fmt.Fprintln(w, line.Text)
		}
	}
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().StringSliceVar(&languages, "lang", defaultLanguages, languagesFlagUsage)
	rootCmd.Flags().BoolVarP(&includeTimestamps, "timestamps", "t", false, "put each line's start time in front of it")
}
