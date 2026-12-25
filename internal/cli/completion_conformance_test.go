package cli_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
)

func TestNetworkSelectorCompletions(t *testing.T) {
	root := cli.NewRootCommand(cli.Deps{})
	for _, noun := range []string{"prefix", "address"} {
		for _, verb := range []string{"get", "update", "delete"} {
			cmd, _, err := root.Find([]string{noun, verb})
			if err != nil {
				t.Fatal(err)
			}
			if cmd.ValidArgsFunction == nil || reflect.ValueOf(cmd.ValidArgsFunction).Pointer() == reflect.ValueOf(cobra.NoFileCompletions).Pointer() {
				t.Errorf("%s: missing selector completion", cmd.CommandPath())
			}
		}
	}
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			complete, ok := cmd.GetFlagCompletionFunc(f.Name)
			if !ok {
				t.Errorf("%s --%s: no completion registered", cmd.CommandPath(), f.Name)
				return
			}
			if strings.Contains(" location vlan add-vlan prefix ", " "+f.Name+" ") && reflect.ValueOf(complete).Pointer() == reflect.ValueOf(cobra.NoFileCompletions).Pointer() {
				t.Errorf("%s --%s: missing resource completion", cmd.CommandPath(), f.Name)
			}
		})
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	visit(root)
}

func TestVMStorageCompletions(t *testing.T) {
	root := cli.NewRootCommand(cli.Deps{})
	free := map[string]string{
		"name": "new name or arbitrary search", "tag": "arbitrary tag search", "dns": "literal DNS server address",
		"description": "user text", "full-name": "user text", "expires": "date or duration",
		"ssh-key": "file", "password-file": "file", "script": "file",
	}
	noFile := reflect.ValueOf(cobra.NoFileCompletions).Pointer()
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		if strings.Contains(cmd.Use, "<name-or-id>") && (cmd.ValidArgsFunction == nil || reflect.ValueOf(cmd.ValidArgsFunction).Pointer() == noFile) {
			t.Errorf("%s: missing selector completion", cmd.CommandPath())
		}
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			completion, ok := cmd.GetFlagCompletionFunc(f.Name)
			if !ok {
				t.Errorf("%s --%s: no registration", cmd.CommandPath(), f.Name)
				return
			}
			switch f.Value.Type() {
			case "string", "stringArray", "stringSlice":
				if free[f.Name] == "" && reflect.ValueOf(completion).Pointer() == noFile {
					t.Errorf("%s --%s: missing value completion", cmd.CommandPath(), f.Name)
				}
			}
		})
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	for _, noun := range []string{"vm", "storage", "function", "api-gateway", "resource", "tag", "service", "user", "permission-group", "k8s"} {
		cmd, _, err := root.Find([]string{noun})
		if err != nil {
			t.Fatal(err)
		}
		visit(cmd)
	}
}
