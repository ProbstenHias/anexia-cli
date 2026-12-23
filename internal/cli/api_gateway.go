package cli

import "github.com/spf13/cobra"

func newAPIGatewayCommand(_ *globalOptions) *cobra.Command {
	return &cobra.Command{Use: "api-gateway", Short: "API gateway", Hidden: true}
}
