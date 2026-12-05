package cmd

import (
	"path/filepath"
	"testing"
)

func TestResolveOutputPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "single character path is returned unchanged without panicking", in: "a", want: "a"},
		{name: "bare tilde is not expanded because only ~/ prefixes are supported", in: "~", want: "~"},
		{name: "tilde slash prefix expands to the home directory", in: "~/notes/out.txt", want: filepath.Join(home, "notes/out.txt")},
		{name: "tilde in the middle of a path is left alone", in: "dir/~/out.txt", want: "dir/~/out.txt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveOutputPath(tt.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("resolveOutputPath(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
