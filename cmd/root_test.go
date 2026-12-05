package cmd

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/conormkelly/yts-cli/internal/transcript"
)

// executeIsolated runs the root command with args, pointing the user config
// directory at a temp dir so config initialisation never touches the real one.
func executeIsolated(t *testing.T, args ...string) (output string, err error) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)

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
	out, err := executeIsolated(t, "transcript", "--lang", " ", "https://youtu.be/Dpx-Us_J-EI")

	if err == nil || !strings.Contains(err.Error(), "invalid --lang") {
		t.Fatalf("expected an invalid --lang error, got %v", err)
	}
	// Execute prints the returned error once; cobra must not print it (or usage) as well.
	if out != "" {
		t.Errorf("expected cobra to print nothing for a runtime error, got:\n%s", out)
	}
}

func TestArgumentErrorStillPrintsUsage(t *testing.T) {
	out, err := executeIsolated(t, "transcript")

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
	for _, args := range [][]string{
		{"transcript", "--lang", " ", "https://youtu.be/Dpx-Us_J-EI"},
		{"--lang", " ", "https://youtu.be/Dpx-Us_J-EI"},
	} {
		_, err := executeIsolated(t, args...)
		if !errors.Is(err, transcript.ErrNoLanguages) {
			t.Errorf("args %q: expected error wrapping transcript.ErrNoLanguages, got %v", args, err)
		}
	}
}
