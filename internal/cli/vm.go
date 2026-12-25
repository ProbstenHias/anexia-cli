package cli

import (
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newVMCommand(opts *globalOptions) *cobra.Command {
	selectors := []*cobra.Command{
		newVMGet(opts), newVMDelete(opts), newVMUpdate(opts),
		newVMPower(opts, "start", "Start a VM", "on", false),
		newVMPower(opts, "stop", "Stop a VM", "shutdown", true),
		newVMPower(opts, "restart", "Restart a VM", "reboot", true),
	}
	for _, cmd := range selectors {
		cmd.ValidArgsFunction = firstCompletion(vmCompletion(opts))
	}
	return resource.Noun("vm", "vms", "Work with virtual machines",
		append(selectors, newVMList(opts), newVMCreate(opts), newVMTemplate(opts), newVMCPUType(opts), newVMNICType(opts), newVMFreeIP(opts))...,
	)
}
