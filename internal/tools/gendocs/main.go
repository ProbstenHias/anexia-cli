// Command gendocs generates the documentation shipped with anexia releases.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
)

func main() {
	const dir = "bin/release-docs"
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := generate(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(dir string) error {
	man := filepath.Join(dir, "man")
	completions := filepath.Join(dir, "completions")
	for _, path := range []string{man, completions} {
		if err := os.MkdirAll(path, 0o750); err != nil {
			return fmt.Errorf("creating output directory: %w", err)
		}
	}

	if err := generateMan(man); err != nil {
		return err
	}

	root := cli.NewRootCommand(cli.Deps{})
	for _, completion := range []struct {
		name  string
		write func(string) error
	}{
		{"anexia", func(path string) error { return root.GenBashCompletionFileV2(path, true) }},
		{"_anexia", root.GenZshCompletionFile},
		{"anexia.fish", func(path string) error { return root.GenFishCompletionFile(path, true) }},
	} {
		if err := completion.write(filepath.Join(completions, completion.name)); err != nil {
			return fmt.Errorf("generating completion %s: %w", completion.name, err)
		}
	}
	return nil
}

func generateMan(man string) error {
	root := cli.NewRootCommand(cli.Deps{})
	root.DisableAutoGenTag = true
	escapeManSynopsis(root)
	// Cobra requires a date. Use a fixed epoch instead of the build date.
	date := time.Unix(0, 0).UTC()
	if err := doc.GenManTree(root, &doc.GenManHeader{Date: &date, Source: "anexia"}, man); err != nil {
		return fmt.Errorf("generating man pages: %w", err)
	}

	return nil
}

// Cobra renders Use as Markdown, where angle brackets can start HTML tags.
// Leave descriptions and examples alone so code blocks retain their literals.
func escapeManSynopsis(cmd *cobra.Command) {
	cmd.Use = strings.ReplaceAll(cmd.Use, "<", `\<`)
	for _, child := range cmd.Commands() {
		escapeManSynopsis(child)
	}
}
