package cli

import (
	"strings"

	"github.com/ProbstenHias/anexia-cli/internal/command"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func registerCompletionDefaults(root *cobra.Command) {
	walkCompletionTree(root, registerFlagCompletions)
}

func firstCompletion(complete cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return complete(cmd, args, prefix)
		}
		return cobra.NoFileCompletions(cmd, args, prefix)
	}
}

func walkCompletionTree(cmd *cobra.Command, visit func(*cobra.Command)) {
	visit(cmd)
	for _, child := range cmd.Commands() {
		walkCompletionTree(child, visit)
	}
}

func registerFlagCompletions(cmd *cobra.Command) {
	cmd.InitDefaultHelpFlag()
	cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if _, exists := cmd.GetFlagCompletionFunc(f.Name); exists {
			return
		}
		complete := cobra.NoFileCompletions
		switch {
		case f.Name == "archive", f.Name == "file", f.Name == "config", f.Name == "ssh-key", f.Name == "script", strings.HasSuffix(f.Name, "-file"):
			complete = func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
				return nil, cobra.ShellCompDirectiveDefault
			}
		}
		registerCompletion(cmd, f.Name, complete)
	})
}

func registerCompletion(cmd *cobra.Command, flag string, complete cobra.CompletionFunc) {
	if err := cmd.RegisterFlagCompletionFunc(flag, complete); err != nil {
		panic(err)
	}
}

func positionalCompletions(completions ...cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) < len(completions) && completions[len(args)] != nil {
			return completions[len(args)](cmd, args, prefix)
		}
		return cobra.NoFileCompletions(cmd, args, prefix)
	}
}

func httpMethodCompletion() cobra.CompletionFunc {
	return command.CompleteValues("GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE")
}
