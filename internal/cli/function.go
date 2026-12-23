package cli

import "github.com/spf13/cobra"

func newFunctionCommand(_ *globalOptions) *cobra.Command {
	return &cobra.Command{Use: "function", Short: "Functions and applications", Hidden: true}
}
