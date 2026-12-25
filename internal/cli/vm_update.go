package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"go.anx.io/go-anxcloud/pkg/client"
	"go.anx.io/go-anxcloud/pkg/vsphere/info"
	"go.anx.io/go-anxcloud/pkg/vsphere/provisioning/vm"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/confirm"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

type vmUpdateFlags struct {
	cpus, sockets            int
	memory                   float64
	cpuType, vlan, nic       string
	ips, add, change, remove []string
	reboot                   bool
}

func newVMUpdate(opts *globalOptions) *cobra.Command {
	var in vmUpdateFlags
	columns := []resource.Column[vm.ProvisioningResponse]{
		{Name: "task", Value: func(task *vm.ProvisioningResponse) string { return task.Identifier }},
	}
	cmd := command.Update(opts, "VM", columns, func(ctx context.Context, cmd *cobra.Command, input string) (vm.ProvisioningResponse, error) {
		return updateVM(ctx, cmd, opts, input, &in)
	})
	flags := cmd.Flags()
	flags.IntVar(&in.cpus, "cpus", 0, "number of CPUs")
	flags.IntVar(&in.sockets, "sockets", 0, "number of CPU sockets")
	flags.Float64Var(&in.memory, "memory", 0, "memory in GiB")
	flags.StringVar(&in.cpuType, "cpu-type", "", "CPU type")
	flags.StringArrayVar(&in.add, "add-disk", nil, "add a disk: GIB:TYPE (repeatable)")
	flags.StringArrayVar(&in.change, "change-disk", nil, "grow or change a disk: ID:GIB[:TYPE] (repeatable)")
	flags.StringArrayVar(&in.remove, "delete-disk", nil, "delete a disk by its ID (repeatable, confirmation required)")
	flags.StringVar(&in.vlan, "add-vlan", "", "add a NIC to this VLAN name or ID (VM must be powered off)")
	registerCompletion(cmd, "add-vlan", vlanCompletion(opts))
	flags.StringArrayVar(&in.ips, "ip", nil, "IP address or ID for the new NIC (repeatable)")
	flags.StringVar(&in.nic, "nic-type", defaultVMNICType, "type for the new NIC")
	flags.BoolVar(&in.reboot, "allow-reboot", false, "allow the Engine to reboot if necessary (confirmation required)")
	registerCompletion(cmd, "cpu-type", vmCPUCompletion(opts))
	registerCompletion(cmd, "nic-type", vmNICCompletion(opts))
	registerCompletion(cmd, "ip", cobra.NoFileCompletions)
	for _, flag := range []string{"add-disk", "change-disk", "delete-disk"} {
		registerCompletion(cmd, flag, vmUpdateDiskCompletion(opts, flag))
	}
	cmd.Example = "  anexia vm update web-01 --memory 8"
	return cmd
}

func updateVM(ctx context.Context, cmd *cobra.Command, opts *globalOptions, input string, in *vmUpdateFlags) (vm.ProvisioningResponse, error) {
	change, err := vmUpdateChange(cmd, in)
	if err != nil {
		return vm.ProvisioningResponse{}, err
	}
	id, err := vmPath(ctx, cmd, opts, input)
	if err != nil {
		return vm.ProvisioningResponse{}, err
	}
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return vm.ProvisioningResponse{}, err
	}
	if err := resolveVMChanges(ctx, cmd, opts, c, id, in, &change); err != nil {
		return vm.ProvisioningResponse{}, err
	}
	if in.reboot || len(change.DeleteDiskIDs) > 0 {
		var actions []string
		if in.reboot {
			actions = append(actions, "allow a reboot")
		}
		if len(change.DeleteDiskIDs) > 0 {
			actions = append(actions, fmt.Sprintf("permanently delete disk(s) %v", change.DeleteDiskIDs))
		}
		question := fmt.Sprintf("Update VM %q (%s) and %s?", input, id, strings.Join(actions, " and "))
		if err := confirm.Prompt(cmd.InOrStdin(), cmd.ErrOrStderr(), question, opts.AssumeYes()); err != nil {
			return vm.ProvisioningResponse{}, err
		}
	}
	ctx, cancel := opts.Context(cmd.Context())
	defer cancel()
	result, err := vm.NewAPI(c).Update(ctx, id, change)
	if err != nil {
		return vm.ProvisioningResponse{}, err
	}
	_, err = fmt.Fprintln(cmd.ErrOrStderr(), "started VM update")
	return result, err
}

func vmUpdateChange(cmd *cobra.Command, in *vmUpdateFlags) (vm.Change, error) {
	if err := command.RequireChanges(cmd, "cpus", "memory", "sockets", "cpu-type", "add-disk", "change-disk", "delete-disk", "add-vlan", "ip", "nic-type"); err != nil {
		return vm.Change{}, err
	}
	if (cmd.Flags().Changed("cpus") && in.cpus <= 0) || (cmd.Flags().Changed("sockets") && in.sockets <= 0) {
		return vm.Change{}, errmap.Usagef("--cpus and --sockets must be greater than zero")
	}
	if in.cpus > 0 && in.sockets > 0 && in.cpus%in.sockets != 0 {
		return vm.Change{}, errmap.Usagef("--cpus must be a multiple of --sockets")
	}
	for _, item := range []struct{ flag, value string }{{"cpu-type", in.cpuType}, {"add-vlan", in.vlan}, {"nic-type", in.nic}} {
		if cmd.Flags().Changed(item.flag) && strings.TrimSpace(item.value) == "" {
			return vm.Change{}, errmap.Usagef("--%s must not be empty", item.flag)
		}
	}
	if in.vlan == "" && (len(in.ips) > 0 || cmd.Flags().Changed("nic-type")) {
		return vm.Change{}, errmap.Usagef("--ip and --nic-type require --add-vlan")
	}
	if err := validateVMIPs(in.ips); err != nil {
		return vm.Change{}, err
	}
	if cmd.Flags().Changed("allow-reboot") && !in.reboot {
		return vm.Change{}, errmap.Usagef("omit --allow-reboot to disallow reboot")
	}
	change := vm.Change{CPUs: in.cpus, CPUSockets: in.sockets, Reboot: in.reboot}
	if cmd.Flags().Changed("memory") {
		memory, err := vmMemoryMiB(in.memory)
		if err != nil {
			return vm.Change{}, err
		}
		change.MemoryMBs = memory
	}
	if err := parseVMDiskChanges(in, &change); err != nil {
		return vm.Change{}, err
	}
	return change, nil
}

func parseVMDiskChanges(in *vmUpdateFlags, change *vm.Change) error {
	seen := make(map[int]bool)
	for _, value := range in.add {
		size, kind, _ := strings.Cut(value, ":")
		gib, err := strconv.Atoi(size)
		if err != nil || gib <= 0 || strings.TrimSpace(kind) == "" {
			return errmap.Usagef("--add-disk expects GIB:TYPE with a positive whole size")
		}
		change.AddDisks = append(change.AddDisks, vm.Disk{SizeGBs: gib, Type: kind})
	}
	for _, value := range in.change {
		id, rest, _ := strings.Cut(value, ":")
		size, kind, hasType := strings.Cut(rest, ":")
		diskID, idErr := strconv.Atoi(id)
		gib, err := strconv.Atoi(size)
		if idErr != nil || diskID <= 0 || err != nil || gib <= 0 || (hasType && strings.TrimSpace(kind) == "") {
			return errmap.Usagef("--change-disk expects ID:GIB[:TYPE] with positive disk ID and size")
		}
		if seen[diskID] {
			return errmap.Usagef("disk %d may only be changed or deleted once", diskID)
		}
		seen[diskID] = true
		change.ChangeDisks = append(change.ChangeDisks, vm.Disk{ID: diskID, SizeGBs: gib, Type: kind})
	}
	for _, value := range in.remove {
		id, err := strconv.Atoi(value)
		if err != nil || id < 0 {
			return errmap.Usagef("--delete-disk expects a non-negative disk ID")
		}
		if seen[id] {
			return errmap.Usagef("disk %d may only be changed or deleted once", id)
		}
		seen[id] = true
		change.DeleteDiskIDs = append(change.DeleteDiskIDs, id)
	}
	change.EnableDangerous = len(change.DeleteDiskIDs) > 0
	return nil
}

func resolveVMChanges(ctx context.Context, cmd *cobra.Command, opts *globalOptions, c client.Client, id string, in *vmUpdateFlags, change *vm.Change) error {
	cpu, err := resolveVMCPUType(ctx, c, in.cpuType)
	if err != nil {
		return err
	}
	change.CPUPerformanceType = cpu
	if in.vlan != "" {
		network, err := resolveVMNetwork(ctx, cmd, opts, c, in.vlan, in.nic, in.ips)
		if err != nil {
			return err
		}
		change.AddNICs = []vm.Network{network}
	}
	if len(change.AddDisks)+len(change.ChangeDisks)+len(change.DeleteDiskIDs) == 0 {
		return nil
	}
	item, err := info.NewAPI(c).Get(ctx, id)
	if err != nil {
		return err
	}
	return resolveVMDiskChanges(ctx, c, &item, change)
}

func resolveVMDiskChanges(ctx context.Context, c client.Client, item *info.Info, change *vm.Change) error {
	current := make(map[int]info.DiskInfo, len(item.DiskInfo))
	for _, disk := range item.DiskInfo {
		current[disk.DiskID] = disk
	}
	for _, id := range change.DeleteDiskIDs {
		if _, ok := current[id]; !ok {
			return errmap.Usagef("disk %d is not attached to this VM", id)
		}
	}
	for i := range change.ChangeDisks {
		disk := &change.ChangeDisks[i]
		old, ok := current[disk.ID]
		if !ok {
			return errmap.Usagef("disk %d is not attached to this VM", disk.ID)
		}
		if float64(disk.SizeGBs) < old.DiskGB {
			return errmap.Usagef("disk %d cannot be shrunk", disk.ID)
		}
		if disk.Type == "" {
			disk.Type = old.DiskType
			continue
		}
		resolved, err := vmUpdateDiskType(ctx, c, item.LocationID, disk.Type)
		if err != nil {
			return err
		}
		disk.Type = resolved
	}
	for i := range change.AddDisks {
		disk := &change.AddDisks[i]
		resolved, err := vmUpdateDiskType(ctx, c, item.LocationID, disk.Type)
		if err != nil {
			return err
		}
		disk.Type = resolved
	}
	return nil
}

func vmUpdateDiskType(ctx context.Context, c client.Client, location, kind string) (string, error) {
	path, err := command.PathID("VM location", location)
	if err != nil {
		return "", err
	}
	return resolveVMDiskType(ctx, c, path, kind)
}

func vmUpdateDiskCompletion(opts *globalOptions, flag string) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, args []string, prefix string) ([]command.Identity, error) {
		if len(args) == 0 {
			return nil, nil
		}
		segments := strings.Split(prefix, ":")
		positive := func(value string) bool { n, err := strconv.Atoi(value); return err == nil && n > 0 }
		if (flag == "add-disk" && (len(segments) != 2 || !positive(segments[0]))) ||
			(flag == "change-disk" && len(segments) != 1 && (len(segments) != 3 || !positive(segments[0]) || !positive(segments[1]))) ||
			(flag == "delete-disk" && len(segments) != 1) {
			return nil, nil
		}
		id, err := vmPath(ctx, cmd, opts, args[0])
		if err != nil {
			return nil, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		item, err := info.NewAPI(c).Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if flag == "delete-disk" || (flag == "change-disk" && len(segments) == 1) {
			ids := make([]command.Identity, 0, len(item.DiskInfo))
			for _, disk := range item.DiskInfo {
				if disk.DiskID < 0 || (flag == "change-disk" && disk.DiskID == 0) {
					continue
				}
				ids = append(ids, command.Identity{ID: strconv.Itoa(disk.DiskID)})
			}
			return ids, nil
		}
		path, err := command.PathID("VM location", item.LocationID)
		if err != nil {
			return nil, err
		}
		return vmDiskIdentities(ctx, c, path, prefix[:strings.LastIndexByte(prefix, ':')+1])
	})
}
