// cmd/root.go
package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/conormkelly/yts-cli/internal/config"
	"github.com/conormkelly/yts-cli/internal/llm"
	"github.com/conormkelly/yts-cli/internal/transcript"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

var (
	longSummary bool
	provider    string // ollama, LM Studio etc
	outputFile  string
	query       string
	languages   []string
)

// defaultLanguages matches the youtube-transcript-api default of English only.
var defaultLanguages = []string{"en"}

const languagesFlagUsage = "caption language codes in priority order, e.g. en,de (exact codes: en does not match en-GB)"

var rootCmd = &cobra.Command{
	Use:   "yts [youtube-url]",
	Short: "Summarize YouTube video transcripts or answer specific questions",
	Args:  cobra.ExactArgs(1),
	// Execute prints the returned error, so cobra must not print it too.
	SilenceErrors: true,
	// Runs after argument and flag validation, so usage is still shown for
	// those mistakes but not for failures while the command runs.
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		cmd.SilenceUsage = true
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		videoURL := args[0]

		langs, err := transcript.ParseLanguages(languages)
		if err != nil {
			return fmt.Errorf("invalid --lang: %w", err)
		}

		// Get configuration
		cfg, err := config.GetConfig()
		if err != nil {
			return fmt.Errorf("failed to get config: %w", err)
		}

		// Initialize transcript fetcher
		fetcher, err := transcript.NewTranscriptFetcher()
		if err != nil {
			return fmt.Errorf("failed to initialize transcript fetcher: %w", err)
		}

		// Initialize LLM client using config
		llmClient, err := llm.NewProvider(cfg)
		if err != nil {
			return fmt.Errorf("failed to initialize llm client: %w", err)
		}

		// Fetch transcript
		title, transcript, err := fetcher.Fetch(videoURL, langs)
		if err != nil {
			return fmt.Errorf("failed to fetch transcript: %w", err)
		}

		fmt.Printf("\nTitle: %s\n\n", title)

		// Determine mode and get appropriate system prompt
		var mode string
		var systemPrompt string

		if query != "" {
			// Query mode
			mode = "query"
			systemPrompt = cfg.Queries.SystemPrompt
			// Replace placeholders with actual values
			systemPrompt = strings.ReplaceAll(systemPrompt, "{{title}}", title)
			systemPrompt = strings.ReplaceAll(systemPrompt, "{{query}}", query)

			// Display query
			fmt.Printf("Question: %s\n\n", query)
		} else {
			// Summary mode
			mode = "summary"
			resolvedSummaryType := getSummaryType()
			systemPrompt = config.GetSystemPrompt(resolvedSummaryType)
			if systemPrompt == "" {
				return fmt.Errorf("failed to get system prompt for summary type: %s", resolvedSummaryType)
			}
		}

		// Process transcript text
		var transcriptText strings.Builder
		for i := range transcript {
			transcriptText.WriteString(transcript[i].Text + "\n")
		}

		// Generate response using streaming
		var response strings.Builder
		err = llmClient.Stream(systemPrompt, transcriptText.String(), func(chunk string) {
			fmt.Print(chunk)
			response.WriteString(chunk)
		})
		if err != nil {
			return fmt.Errorf("failed to generate %s: %w", mode, err)
		}
		// Add newline
		response.WriteString("\n")
		fmt.Println()

		// Handle output file if specified
		if outputFile != "" {
			outputPath, err := resolveOutputPath(outputFile)
			if err != nil {
				return err
			}

			// Ensure directory exists
			outputDir := filepath.Dir(outputPath)
			if err := os.MkdirAll(outputDir, 0755); err != nil {
				return fmt.Errorf("failed to create output directory: %w", err)
			}

			// Create output content based on mode
			var outputContent string
			if mode == "query" {
				outputContent = fmt.Sprintf("Title: %s\n\nQuestion: %s\n\n%s",
					title, query, response.String())
			} else {
				outputContent = fmt.Sprintf("Title: %s\n\n%s",
					title, response.String())
			}

			if err := os.WriteFile(outputPath, []byte(outputContent), 0644); err != nil {
				return fmt.Errorf("failed to write output file: %w", err)
			}

			// Use cases.Title instead of strings.Title
			caser := cases.Title(language.English)
			fmt.Printf("\n%s saved to %s\n", caser.String(mode), outputPath)
		}

		return nil
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.Flags().StringVarP(&provider, "provider", "p", "", "LLM provider (lmstudio, ollama)")
	rootCmd.Flags().BoolVarP(&longSummary, "long", "l", false, "Generate a detailed summary")
	rootCmd.Flags().StringVarP(&outputFile, "output", "o", "", "output file path")
	rootCmd.Flags().StringVarP(&query, "query", "q", "", "Ask a specific question about the video content")
	rootCmd.Flags().StringSliceVar(&languages, "lang", defaultLanguages, languagesFlagUsage)

	// Bind provider flag to viper
	viper.BindPFlag("provider", rootCmd.Flags().Lookup("provider"))
}

func initConfig() {
	if err := config.Initialize(); err != nil {
		fmt.Fprintln(os.Stderr, "Error initializing config:", err)
		os.Exit(1)
	}
}

// getSummaryType returns the appropriate summary type based on flags
func getSummaryType() string {
	if longSummary {
		return "long"
	}
	return "short" // default
}
