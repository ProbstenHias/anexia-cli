package cli

import (
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newVMCommand(opts *globalOptions) *cobra.Command {
	return resource.Noun("vm", "vms", "Work with virtual machines",
		newVMList(opts), newVMGet(opts), newVMDelete(opts),
		newVMCreate(opts), newVMUpdate(opts),
		newVMPower(opts, "start", "Start a VM", "on", false),
		newVMPower(opts, "stop", "Stop a VM", "shutdown", true),
		newVMPower(opts, "restart", "Restart a VM", "reboot", true),
		newVMTemplate(opts), newVMCPUType(opts), newVMNICType(opts), newVMFreeIP(opts),
	)
}
