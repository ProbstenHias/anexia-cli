package cli

import "github.com/spf13/cobra"

func newLBCommand(_ *globalOptions) *cobra.Command {
	return &cobra.Command{Use: "lb", Short: "Load balancing", Hidden: true}
}
