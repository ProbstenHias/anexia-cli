package cli

import "github.com/spf13/cobra"

func newAccountCommands(_ *globalOptions) []*cobra.Command {
	return []*cobra.Command{
		{Use: "user", Short: "Manage users", Hidden: true},
		{Use: "permission-group", Short: "Manage permission groups", Hidden: true},
	}
}
