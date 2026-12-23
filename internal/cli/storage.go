package cli

import "github.com/spf13/cobra"

func newStorageCommand(_ *globalOptions) *cobra.Command {
	return &cobra.Command{Use: "storage", Short: "Object storage", Hidden: true}
}
