package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	for i, dir := range []string{first, second} {
		t.Setenv("HOME", dir)
		t.Setenv("XDG_CONFIG_HOME", dir)
		t.Setenv("ANEXIA_TOKEN", dir)
		t.Setenv("SOURCE_DATE_EPOCH", []string{"946684800", "1577836800"}[i])
		if err := generate(dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"man/anexia.1", "man/anexia-location-list.1", "completions/anexia", "completions/_anexia", "completions/anexia.fish"} {
		t.Run(name, func(t *testing.T) {
			a, err := os.ReadFile(filepath.Join(first, name))
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(second, name))
			if err != nil {
				t.Fatal(err)
			}
			if len(a) == 0 || !bytes.Equal(a, b) || bytes.Contains(a, []byte(first)) || bytes.Contains(b, []byte(second)) {
				t.Fatal("expected nonempty output independent of the generation environment")
			}
		})
	}
}

func TestManSynopsisPreservesPlaceholders(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := generate(dir); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		want string
	}{
		{"anexia-config-set", "anexia config set <key> <value> [flags]"},
		{"anexia-dns-record-create", "anexia dns record create <zone> <name> <type> <data> [flags]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			page, err := os.ReadFile(filepath.Join(dir, "man", tt.name+".1"))
			if err != nil {
				t.Fatal(err)
			}
			_, after, _ := strings.Cut(string(page), ".SH SYNOPSIS\n")
			synopsis, _, _ := strings.Cut(after, "\n.SH ")
			if !strings.Contains(synopsis, tt.want) {
				t.Errorf("synopsis = %q, want it to contain %q", synopsis, tt.want)
			}
		})
	}
}
