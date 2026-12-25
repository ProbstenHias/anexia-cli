package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/anexia/go-anxsdk/v1/common"
	"github.com/spf13/cobra"
	vspherev1 "go.anx.io/go-anxcloud/pkg/apis/vsphere/v1"
	"go.anx.io/go-anxcloud/pkg/client"
	"go.anx.io/go-anxcloud/pkg/vsphere/info"
	"go.anx.io/go-anxcloud/pkg/vsphere/powercontrol"
	cputypes "go.anx.io/go-anxcloud/pkg/vsphere/provisioning/cpuperformancetypes"
	"go.anx.io/go-anxcloud/pkg/vsphere/provisioning/disktype"
	"go.anx.io/go-anxcloud/pkg/vsphere/provisioning/nictype"
	"go.anx.io/go-anxcloud/pkg/vsphere/provisioning/progress"
	"go.anx.io/go-anxcloud/pkg/vsphere/provisioning/vm"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

const defaultVMNICType = "virtio"

type vmCreateFlags struct {
	name, location, template, build, vlan, cpuType, diskType, nicType string
	ssh, password, script                                             string
	usersIPs, dns                                                     []string
	cpus, disk                                                        int
	memory                                                            float64
}

type vmCreateResult struct {
	*vmDetails
	TaskID string `json:"task_id,omitempty"`
}

func newVMCreate(opts *globalOptions) *cobra.Command {
	var input vmCreateFlags
	var wait *bool
	var timeout *time.Duration
	columns := []resource.Column[vmCreateResult]{
		{Name: "name", Value: func(result *vmCreateResult) string {
			if result.vmDetails != nil {
				return result.Name
			}
			return ""
		}},
		{Name: "identifier", Value: func(result *vmCreateResult) string {
			if result.vmDetails != nil {
				return result.Identifier
			}
			return ""
		}},
		{Name: "task", Value: func(result *vmCreateResult) string { return result.TaskID }},
	}
	cmd := command.Create(opts, "VM", columns, func(_ context.Context, cmd *cobra.Command) (vmCreateResult, error) {
		if *wait && *timeout <= 0 {
			return vmCreateResult{}, errmap.Usagef("--wait-timeout must be greater than zero")
		}
		definition, err := prepareVMDefinition(cmd, opts, &input)
		if err != nil {
			return vmCreateResult{}, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return vmCreateResult{}, err
		}
		return provisionVM(cmd, opts, c, &definition, *wait, *timeout)
	})
	flags := cmd.Flags()
	flags.StringVar(&input.name, "name", "", "VM hostname")
	flags.StringVar(&input.location, "location", "", "vSphere location code, name or ID")
	registerCompletion(cmd, "location", provisioningLocationCompletion(opts))
	flags.StringVar(&input.template, "template", "", "template name or ID")
	flags.StringVar(&input.build, "build", "", "template build (newest by default)")
	flags.IntVar(&input.cpus, "cpus", 0, "number of CPUs")
	flags.Float64Var(&input.memory, "memory", 0, "memory in GiB")
	flags.IntVar(&input.disk, "disk", 0, "primary disk size in whole GiB")
	flags.StringVar(&input.vlan, "vlan", "", "VLAN name or ID")
	registerCompletion(cmd, "vlan", vlanCompletion(opts))
	flags.StringArrayVar(&input.usersIPs, "ip", nil, "IP address or ID (repeatable)")
	flags.StringVar(&input.cpuType, "cpu-type", "", "CPU type (Engine default if omitted)")
	flags.StringVar(&input.diskType, "disk-type", "", "disk type (location default if omitted)")
	flags.StringVar(&input.nicType, "nic-type", defaultVMNICType, "NIC type")
	flags.StringVar(&input.ssh, "ssh-key", "", "SSH public key file (- for stdin)")
	flags.StringVar(&input.password, "password-file", "", "password file (- for stdin)")
	flags.StringVar(&input.script, "script", "", "first-boot script file (- for stdin)")
	flags.StringArrayVar(&input.dns, "dns", nil, "DNS server address (repeatable, up to four)")
	registerCompletion(cmd, "template", vmTemplateCompletion(opts, false))
	registerCompletion(cmd, "build", vmTemplateCompletion(opts, true))
	registerCompletion(cmd, "disk-type", vmCreateDiskCompletion(opts))
	registerCompletion(cmd, "cpu-type", vmCPUCompletion(opts))
	registerCompletion(cmd, "nic-type", vmNICCompletion(opts))
	registerCompletion(cmd, "ip", vmFreeIPCompletion(opts))
	command.Required(cmd, "name", "template", "cpus", "memory", "disk", "vlan")
	opts.requirePlacementLocation(cmd)
	wait, timeout = command.WaitFlags(cmd)
	cmd.Example = "  anexia vm create --name web-01 --location ANX04 --template 'Ubuntu 24.04' --cpus 2 --memory 4 --disk 40 --vlan VLAN1234 --ssh-key ~/.ssh/id_ed25519.pub --wait"
	return cmd
}

func prepareVMDefinition(cmd *cobra.Command, opts *globalOptions, in *vmCreateFlags) (vm.Definition, error) {
	if err := validateVMCreate(cmd, in); err != nil {
		return vm.Definition{}, err
	}
	memory, err := vmMemoryMiB(in.memory)
	if err != nil {
		return vm.Definition{}, err
	}
	def := vm.Definition{Hostname: in.name, Memory: memory, CPUs: in.cpus, Disk: in.disk, TemplateType: string(vspherev1.TypeTemplate)}
	if err := readVMCreateFiles(cmd, in, &def); err != nil {
		return vm.Definition{}, err
	}
	ctx, cancel := opts.Context(cmd.Context())
	defer cancel()
	location, err := vmLocationPath(ctx, cmd, opts, in.location)
	if err != nil {
		return vm.Definition{}, err
	}
	templates, err := listVMTemplatesAt(ctx, cmd, opts, location, vspherev1.TypeTemplate, 0)
	if err != nil {
		return vm.Definition{}, err
	}
	template, err := selectVMTemplate(in.template, in.build, templates)
	if err != nil {
		return vm.Definition{}, err
	}
	templateID, err := command.PathID("template", template.Identifier)
	if err != nil {
		return vm.Definition{}, err
	}
	c, err := opts.Client(cmd.Flags())
	if err != nil {
		return vm.Definition{}, err
	}
	cpu, err := resolveVMCPUType(ctx, c, in.cpuType)
	if err != nil {
		return vm.Definition{}, err
	}
	disk, err := resolveVMDiskType(ctx, c, location, in.diskType)
	if err != nil {
		return vm.Definition{}, err
	}
	network, err := resolveVMNetwork(ctx, cmd, opts, c, in.vlan, in.nicType, in.usersIPs)
	if err != nil {
		return vm.Definition{}, err
	}
	def.Location, def.TemplateID = location, templateID
	def.DiskType, def.CPUPerformanceType, def.Network = disk, cpu, []vm.Network{network}
	for i, dest := range []*string{&def.DNS1, &def.DNS2, &def.DNS3, &def.DNS4} {
		if i < len(in.dns) {
			*dest = in.dns[i]
		}
	}
	return def, nil
}

func validateVMCreate(cmd *cobra.Command, in *vmCreateFlags) error {
	for _, item := range []struct{ flag, value string }{
		{"name", in.name},
		{"location", in.location},
		{"template", in.template},
		{"vlan", in.vlan},
		{"build", in.build},
		{"ssh-key", in.ssh},
		{"password-file", in.password},
		{"script", in.script},
		{"disk-type", in.diskType},
		{"cpu-type", in.cpuType},
		{"nic-type", in.nicType},
	} {
		if cmd.Flags().Changed(item.flag) && strings.TrimSpace(item.value) == "" {
			return errmap.Usagef("--%s must not be empty", item.flag)
		}
	}
	if in.cpus <= 0 || in.disk <= 0 {
		return errmap.Usagef("--cpus and --disk must be greater than zero")
	}
	if (in.ssh == "") == (in.password == "") {
		return errmap.Usagef("specify exactly one of --ssh-key or --password-file")
	}
	if in.script == "-" && (in.ssh == "-" || in.password == "-") {
		return errmap.Usagef("only one input may read standard input")
	}
	if len(in.dns) > 4 {
		return errmap.Usagef("specify at most four --dns addresses")
	}
	for _, dns := range in.dns {
		if ip, err := netip.ParseAddr(dns); err != nil || ip.Zone() != "" {
			return errmap.Usagef("--dns requires an IP address")
		}
	}
	return validateVMIPs(in.usersIPs)
}

func readVMCreateFiles(cmd *cobra.Command, in *vmCreateFlags, def *vm.Definition) error {
	for _, item := range []struct {
		flag, path string
		dest       *string
	}{
		{"ssh-key", in.ssh, &def.SSH}, {"password-file", in.password, &def.Password}, {"script", in.script, &def.Script},
	} {
		if item.path == "" {
			continue
		}
		data, err := command.ReadInput(cmd.InOrStdin(), item.path)
		if err != nil {
			return fmt.Errorf("reading --%s: %w", item.flag, err)
		}
		*item.dest = string(data)
		if item.flag == "password-file" {
			*item.dest = strings.TrimSuffix(strings.TrimSuffix(*item.dest, "\n"), "\r")
		}
		if strings.TrimSpace(*item.dest) == "" {
			return errmap.Usagef("--%s input must not be empty", item.flag)
		}
	}
	return nil
}

func vmMemoryMiB(gib float64) (int, error) {
	mib := gib * 1024
	if !(mib > 0 && mib < math.MaxInt) || mib != math.Trunc(mib) {
		return 0, errmap.Usagef("--memory must be positive GiB in whole MiB increments")
	}
	return int(mib), nil
}

func validateVMIPs(ips []string) error {
	for _, input := range ips {
		if common.IsEngineIdentifier(input) {
			continue
		}
		if ip, err := netip.ParseAddr(input); err != nil || ip.Zone() != "" {
			return errmap.Usagef("--ip requires an IP address or ID")
		}
	}
	return nil
}

func resolveVMNetwork(ctx context.Context, cmd *cobra.Command, opts *globalOptions, c client.Client, vlan, nic string, ips []string) (vm.Network, error) {
	sdk, err := opts.SDK(cmd.Flags())
	if err != nil {
		return vm.Network{}, err
	}
	path, err := vlanPath(ctx, cmd, sdk.V1().Vlans(), vlan)
	if err != nil {
		return vm.Network{}, err
	}
	vlanID, err := url.PathUnescape(path)
	if err != nil {
		return vm.Network{}, err
	}
	if nic != defaultVMNICType {
		types, err := nictype.NewAPI(c).List(ctx)
		if err != nil {
			return vm.Network{}, err
		}
		for _, candidate := range types {
			if strings.EqualFold(candidate, nic) {
				return vm.Network{VLAN: vlanID, NICType: candidate, IPs: ips}, nil
			}
		}
		return vm.Network{}, errmap.Usagef("unknown NIC type %q; see 'vm nic-type list'", nic)
	}
	return vm.Network{VLAN: vlanID, NICType: nic, IPs: ips}, nil
}

func resolveVMCPUType(ctx context.Context, c client.Client, cpu string) (string, error) {
	if cpu == "" {
		return "", nil
	}
	types, err := cputypes.NewAPI(c).List(ctx)
	if err != nil {
		return "", err
	}
	for _, candidate := range types {
		if strings.EqualFold(candidate.ID, cpu) {
			return candidate.ID, nil
		}
	}
	return "", errmap.Usagef("unknown CPU type %q; see 'vm cpu-type list'", cpu)
}

func resolveVMDiskType(ctx context.Context, c client.Client, location, disk string) (string, error) {
	if disk == "" {
		return "", nil
	}
	types, err := disktype.NewAPI(c).List(ctx, location, 1, 1000)
	if err != nil {
		return "", err
	}
	for _, candidate := range types {
		if strings.EqualFold(candidate.ID, disk) {
			return candidate.ID, nil
		}
	}
	return "", errmap.Usagef("unknown disk type %q at this location; see 'location get'", disk)
}

type vmProvisionError struct {
	message string
	cause   error
}

func (e vmProvisionError) Error() string { return e.message }
func (e vmProvisionError) Unwrap() error { return e.cause }

func safeVMProvisionError(prefix string, err error, def *vm.Definition) error {
	message := errmap.Detail(err)
	const withheld = "Engine details withheld"
	if echoesVMScript(message, def.Script) {
		return vmProvisionError{prefix + ": " + withheld, err}
	}
	if def.Password != "" {
		encoded, marshalErr := json.Marshal(def.Password)
		if marshalErr == nil {
			message = strings.NewReplacer(string(encoded[1:len(encoded)-1]), "[redacted]", def.Password, "[redacted]").Replace(message)
		}
		if strings.Contains(decodeVMJSONEscapes(message), def.Password) {
			message = withheld
		}
	}
	return vmProvisionError{prefix + ": " + message, err}
}

func echoesVMScript(message, script string) bool {
	if script == "" {
		return false
	}
	decoded := decodeVMJSONEscapes(message)
	for _, text := range []string{message, decoded} {
		if strings.Contains(text, script) {
			return true
		}
		for _, value := range []string{script, strings.TrimSpace(script)} {
			if value != "" && strings.Contains(text, base64.StdEncoding.EncodeToString([]byte(value))) {
				return true
			}
		}
		for line := range strings.SplitSeq(script, "\n") {
			line = strings.TrimSpace(line)
			if utf8.RuneCountInString(line) >= 8 && strings.Contains(text, line) {
				return true
			}
		}
	}
	return false
}

func decodeVMJSONEscapes(message string) string {
	return vmJSONEscape.ReplaceAllStringFunc(message, func(escape string) string {
		var text string
		if err := json.Unmarshal([]byte(`"`+escape+`"`), &text); err != nil {
			return escape
		}
		return text
	})
}

var vmJSONEscape = regexp.MustCompile(`\\u[dD][89aAbB][0-9a-fA-F]{2}\\u[dD][c-fC-F][0-9a-fA-F]{2}|\\(?:u[0-9a-fA-F]{4}|["\\/bfnrt])`)

func provisionVM(cmd *cobra.Command, opts *globalOptions, c client.Client, def *vm.Definition, wait bool, timeout time.Duration) (vmCreateResult, error) {
	ctx, cancel := opts.Context(cmd.Context())
	result, err := vm.NewAPI(c).Provision(ctx, *def, true)
	cancel()
	if err != nil {
		message := "provisioning request failed"
		var rejected *client.ResponseError
		if !errors.As(err, &rejected) || rejected.Response == nil || rejected.Response.StatusCode < http.StatusBadRequest || rejected.Response.StatusCode >= http.StatusInternalServerError {
			message += "; the VM may still be created, check 'anexia vm list' before retrying"
		}
		return vmCreateResult{}, safeVMProvisionError(message, err, def)
	}
	task, err := command.PathID("provisioning task", result.Identifier)
	if err != nil || (def.Password != "" && strings.Contains(result.Identifier, def.Password)) {
		return vmCreateResult{}, errors.New("provisioning started but returned an invalid task identifier; do not retry creation")
	}
	if !wait {
		if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "started VM provisioning"); err != nil {
			return vmCreateResult{}, fmt.Errorf("provisioning started (task %q); do not retry creation: %w", result.Identifier, err)
		}
		return vmCreateResult{TaskID: result.Identifier}, nil
	}
	vmID, err := waitVMProvisioning(cmd, opts, c, task, timeout, def)
	if err != nil {
		return vmCreateResult{}, fmt.Errorf("provisioning started (task %q); do not retry creation: %w", result.Identifier, err)
	}
	id, err := command.PathID("VM", vmID)
	if err != nil || (def.Password != "" && strings.Contains(vmID, def.Password)) {
		return vmCreateResult{}, fmt.Errorf("provisioning started (task %q); do not retry creation: provisioning completed without a usable VM identifier", result.Identifier)
	}
	ctx, cancel = opts.Context(cmd.Context())
	defer cancel()
	item, err := info.NewAPI(c).Get(ctx, id)
	if err != nil {
		return vmCreateResult{}, fmt.Errorf("provisioning started (task %q, VM %q); do not retry creation: %w", result.Identifier, vmID,
			safeVMProvisionError("could not read its details", err, def))
	}
	state, err := powercontrol.NewAPI(c).Get(ctx, id)
	if err != nil {
		return vmCreateResult{}, fmt.Errorf("provisioning started (task %q, VM %q); do not retry creation: %w", result.Identifier, vmID,
			safeVMProvisionError("could not read its power state", err, def))
	}
	return vmCreateResult{vmDetails: &vmDetails{Info: item, PowerState: state}}, nil
}

func waitVMProvisioning(cmd *cobra.Command, opts *globalOptions, c client.Client, task string, timeout time.Duration, def *vm.Definition) (string, error) {
	var id string
	err := command.Poll(cmd.Context(), cmd.ErrOrStderr(), "VM provisioning", timeout, 5*time.Second, func(ctx context.Context) (bool, error) {
		ctx, cancel := opts.Context(ctx)
		defer cancel()
		state, err := progress.NewAPI(c).Get(ctx, task)
		if errmap.IsNotFound(err) {
			return false, nil
		}
		if err != nil && !errors.Is(err, progress.ErrProgress) {
			return false, safeVMProvisionError("reading provisioning progress failed", err, def)
		}
		if len(state.Errors) != 0 {
			return false, safeVMProvisionError("provisioning task reported errors", errors.New(strings.Join(state.Errors, "; ")), def)
		}
		switch state.Status {
		case progress.StatusFailed, progress.StatusCancelled:
			return false, errors.New("provisioning failed or was canceled by the Engine")
		case progress.StatusSuccess:
		case progress.StatusInProgress:
			return false, nil
		default:
			if state.Progress != 100 {
				return false, nil
			}
		}
		id = state.VMIdentifier
		return true, nil
	})
	return id, err
}

func vmCreateDiskCompletion(opts *globalOptions) cobra.CompletionFunc {
	return command.CompleteIdentities(func(ctx context.Context, cmd *cobra.Command, _ []string, _ string) ([]command.Identity, error) {
		location, err := cmd.Flags().GetString("location")
		if err != nil || location == "" {
			return nil, err
		}
		path, err := vmLocationPath(ctx, cmd, opts, location)
		if err != nil {
			return nil, err
		}
		c, err := opts.Client(cmd.Flags())
		if err != nil {
			return nil, err
		}
		return vmDiskIdentities(ctx, c, path, "")
	})
}

func vmDiskIdentities(ctx context.Context, c client.Client, location, leading string) ([]command.Identity, error) {
	types, err := disktype.NewAPI(c).List(ctx, location, 1, 1000)
	ids := make([]command.Identity, 0, len(types))
	for _, kind := range types {
		ids = append(ids, command.Identity{ID: leading + kind.ID})
	}
	return ids, err
}
