package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// resolveOutputPath expands a leading "~/" in an --output path to the user's
// home directory. Any other path, including a bare "~", is returned as given.
func resolveOutputPath(path string) (string, error) {
	rest, ok := strings.CutPrefix(path, "~/")
	if !ok {
		return path, nil
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}
	return filepath.Join(homeDir, rest), nil
}
