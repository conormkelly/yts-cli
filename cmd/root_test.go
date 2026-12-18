package cmd

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/conormkelly/yts-cli/internal/transcript"
)

// executeIsolated runs the root command with args, pointing the user config
// directory at a temp dir so the stats history never touches the real one.
func executeIsolated(t *testing.T, args ...string) (output string, err error) {
	t.Helper()
	return executeIsolatedIn(t, t.TempDir(), args...)
}

// executeIsolatedIn is executeIsolated with dir as the home directory, for
// tests that put a history there first.
func executeIsolatedIn(t *testing.T, dir string, args ...string) (output string, err error) {
	t.Helper()
	isolateConfigDir(t, dir)

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs(args)
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
		// PersistentPreRun sets SilenceUsage on whichever command ran, and the
		// command tree is shared package state, so reset it for the next test.
		rootCmd.SilenceUsage = false
		for _, c := range rootCmd.Commands() {
			c.SilenceUsage = false
		}
	})

	err = rootCmd.Execute()
	return buf.String(), err
}

func TestRuntimeErrorIsLeftToExecuteAndPrintsNoUsage(t *testing.T) {
	out, err := executeIsolated(t, "--lang", " ", "https://youtu.be/Dpx-Us_J-EI")

	if err == nil || !strings.Contains(err.Error(), "invalid --lang") {
		t.Fatalf("expected an invalid --lang error, got %v", err)
	}
	// Execute prints the returned error once; cobra must not print it (or usage) as well.
	if out != "" {
		t.Errorf("expected cobra to print nothing for a runtime error, got:\n%s", out)
	}
}

func TestArgumentErrorStillPrintsUsage(t *testing.T) {
	out, err := executeIsolated(t)

	if err == nil {
		t.Fatal("expected an error for a missing URL argument")
	}
	if !strings.Contains(out, "Usage:") {
		t.Errorf("expected usage text for a missing argument, got:\n%s", out)
	}
	if strings.Contains(out, "Error:") {
		t.Errorf("expected cobra not to print the error itself, got:\n%s", out)
	}
}

func TestCommandErrorsKeepTheUnderlyingErrorForErrorsIs(t *testing.T) {
	_, err := executeIsolated(t, "--lang", " ", "https://youtu.be/Dpx-Us_J-EI")
	if !errors.Is(err, transcript.ErrNoLanguages) {
		t.Errorf("expected error wrapping transcript.ErrNoLanguages, got %v", err)
	}
}

// isolateConfigDir points os.UserConfigDir at dir on every platform, so tests
// never read or write the real stats history.
func isolateConfigDir(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)            // macOS
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux
	t.Setenv("AppData", dir)         // Windows
}
