package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

func addExamples(root *cobra.Command) {
	const clusterID = "0123456789abcdef0123456789abcdef"
	examples := map[string]string{
		"address create":                  "--prefix 192.0.2.0/24 --address 192.0.2.10",
		"address update":                  "192.0.2.10 --rdns web.example.com",
		"address reserve":                 "--location ANX04 --vlan frontend --count 2",
		"api":                             "GET /api/core/v1/location.json",
		"api-gateway action create":       "--endpoint health --method GET --type mock --mock-body 'ok'",
		"api-gateway action update":       "GET --endpoint health --type mock --mock-body 'healthy'",
		"api-gateway api create":          "--name storefront",
		"api-gateway api update":          "storefront --description 'Public storefront API'",
		"api-gateway deployment create":   "--api storefront --slug production",
		"api-gateway endpoint create":     "--api storefront --name health --path /health",
		"api-gateway endpoint update":     "health --api storefront --path /healthz",
		"dns record create":               "example.com www A 192.0.2.10",
		"dns record update":               "example.com www A --ttl 300",
		"dns record get":                  "example.com www A",
		"dns zone create":                 "--name example.com --admin-email dns@example.com",
		"dns zone update":                 "example.com --ttl 300",
		"dns zone import":                 "example.com --file example.com.zone",
		"dns zone apply":                  "example.com --file changes.json",
		"function app create":             "--name storefront",
		"function app update":             "storefront --name storefront-prod",
		"function create":                 "--name health --app storefront --runtime python --entrypoint main --archive source.zip",
		"function update":                 "health --archive source.zip",
		"k8s cluster create":              "--name storefront --location ANX04",
		"k8s cluster update":              clusterID,
		"k8s node-pool create":            "--cluster " + clusterID + " --name workers --cpus 2 --memory 4 --disk 40 --replicas 2",
		"k8s kubeconfig get":              clusterID,
		"login":                           "< token.txt",
		"permission-group create":         "--name operators --comment 'Storefront operators'",
		"permission-group update":         "operators --comment 'Production operators'",
		"prefix create":                   "--location ANX04 --ip-version 4 --size 24 --type private --vlan frontend --wait",
		"prefix update":                   "192.0.2.0/24 --description 'Frontend subnet'",
		"storage bucket create":           "--name assets --region europe --backend s3-primary --tenant storefront",
		"storage bucket update":           "assets --versioning",
		"storage key create":              "--backend s3-primary --tenant storefront --user backup --expires 24h",
		"storage key update":              "backup --description 'Nightly backups'",
		"storage server-interface create": "--name storage-net --ip-address 192.0.2.20",
		"storage server-interface update": "storage-net --ip-address 192.0.2.21",
		"storage tenant update":           "storefront --quota 100",
		"storage user create":             "--name backup --full-name 'Backup service' --backend s3-primary --tenant storefront",
		"storage user update":             "backup --full-name 'Nightly backup service'",
		"tag create":                      "--name production --service vsphere",
		"user create":                     "--email alex@example.com --first-name Alex --last-name Morgan",
		"vlan create":                     "--location ANX04 --description 'Frontend network'",
		"vlan update":                     "frontend --description 'Public frontend network'",
		"vm create":                       "--name web-01 --location ANX04 --template 'Ubuntu 24.04' --cpus 2 --memory 4 --disk 40 --vlan frontend --wait",
		"vm update":                       "web-01 --memory 8",
		"vm restart":                      "web-01 --wait --wait-timeout 5m",
		"vm list":                         "--columns name,location\n  anexia vm list -o json --query '.[].name'",
	}
	walkCompletionTree(root, func(cmd *cobra.Command) {
		if suffix, ok := examples[strings.TrimPrefix(cmd.CommandPath(), root.Name()+" ")]; ok {
			cmd.Example = "  " + cmd.CommandPath() + " " + suffix
		}
	})
}
