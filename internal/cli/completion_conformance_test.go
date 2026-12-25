package cli_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/ProbstenHias/anexia-cli/internal/cli"
)

func TestCommandTreeCompletions(t *testing.T) {
	root := cli.NewRootCommand(cli.Deps{})
	free := map[string]string{
		"anexia lb acl create --criterion": "Engine ACL syntax", "anexia lb acl update --criterion": "Engine ACL syntax",
		"anexia lb acl create --value": "depends on the ACL criterion", "anexia lb acl update --value": "depends on the ACL criterion",
		"health-check": "Engine health check configuration", "certificate-path": "remote load balancer path",
		"condition": "Engine rule expression", "condition-test": "Engine rule expression", "redirect-value": "literal redirect target", "redirect-code": "literal HTTP status code",
		"rule-type": "opaque Engine rule classification", "redirect-type": "Engine-defined rule value, no enum in SDK", "action": "Engine-defined rule action, no enum in SDK",
		"anexia lb rule create --type": "Engine-defined rule type, no enum in SDK", "anexia lb rule update --type": "Engine-defined rule type, no enum in SDK",
		"api-base-url": "endpoint URL", "query": "jq expression", "token": "secret", "address": "new address or contact detail", "rdns": "DNS name", "search": "search text",
		"organization": "no organization listing wired in the CLI", "status": "opaque Engine status filter", "order": "opaque server sort field",
		"mock-body": "response text", "mock-language": "unvalidated response language", "rewrite-url": "target URL", "slug": "new deployment slug", "path": "new route path",
		"comment": "user text", "region": "DNS provider region without a selector list", "rdata": "record data", "admin-email": "SOA contact", "master-ns": "SOA server", "notify-allowed-ip": "literal IP",
		"entrypoint": "code entrypoint", "env": "user data", "git-branch": "external Git ref", "git-url": "external Git URL", "hostname": "literal host mapping", "runtime": "no runtime list call in either pinned SDK",
		"s3-bucket": "external S3 bucket", "s3-endpoint": "external S3 endpoint", "s3-object": "external S3 key", "secret-env": "secret input specification",
		"api-server-allowlist": "literal CIDRs", "version": "no Kubernetes version list call in either pinned SDK", "size": "prefix length", "vlan-description": "user text",
		"maintenance-window-start": "Engine date text", "maintenance-window-duration": "Engine duration text",
		"annotations": "literal Kubernetes annotations", "labels": "literal Kubernetes labels", "taints": "literal Kubernetes taints", "ssh-public-keys": "literal public key text",
		"dns-ipv4-primary": "literal IPv4 address", "dns-ipv4-secondary": "literal IPv4 address", "dns-ipv6-primary": "literal IPv6 address", "dns-ipv6-secondary": "literal IPv6 address",
		"city": "contact detail", "country": "contact detail", "email": "contact detail", "fax": "contact detail", "first-name": "contact detail", "language": "contact detail", "last-name": "contact detail", "mobile-phone": "contact detail", "phone": "contact detail", "position": "contact detail", "zip": "contact detail",
		"anexia address reserve --ip": "literal IP to reserve", "anexia resource list --type": "no independent resource-type listing",
		"anexia resource get":      "resource pages take about 40 seconds",
		"anexia resource tag list": "resource pages take about 40 seconds",
		"anexia vm update --ip":    "update has no provisioning location flag for a free-IP lookup",

		"name": "new name or arbitrary search", "tag": "arbitrary tag search", "dns": "literal DNS server address",
		"description": "user text", "full-name": "user text", "expires": "date or duration",
		"ssh-key": "file", "password-file": "file", "script": "file",
	}
	noFile := reflect.ValueOf(cobra.NoFileCompletions).Pointer()
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		if strings.ContainsAny(cmd.Use, "<[") && free[cmd.CommandPath()] == "" && (cmd.ValidArgsFunction == nil || reflect.ValueOf(cmd.ValidArgsFunction).Pointer() == noFile) {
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
				if free[f.Name] == "" && free[cmd.CommandPath()+" --"+f.Name] == "" && reflect.ValueOf(completion).Pointer() == noFile {
					t.Errorf("%s --%s: missing value completion", cmd.CommandPath(), f.Name)
				}
			}
		})
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	visit(root)
}
