package cli

import (
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	corev1 "go.anx.io/go-anxcloud/pkg/apis/core/v1"

	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newInventoryCommands(opts *globalOptions) []*cobra.Command {
	return []*cobra.Command{
		newCoreResourceCommand(opts),
		newCoreTagCommand(opts),
		newCoreServiceCommand(opts),
	}
}

// newCoreResourceCommand builds "core resource". Resources are the Engine's
// generic handle on anything provisioned, and are read-only apart from their
// tags, which get their own sub-noun.
func newCoreResourceCommand(opts *globalOptions) *cobra.Command {
	cmd := resource.Command(opts, resource.Spec[corev1.Resource, *corev1.Resource]{
		Noun:  "resource",
		Short: "Work with Anexia resources",
		List:  true,
		Get:   true,
		Identify: func(r *corev1.Resource, id string) {
			r.Identifier = id
		},
		Filters: func(flags *pflag.FlagSet) func(*corev1.Resource) {
			tag := flags.String("tag", "", "only list resources carrying this tag")

			return func(r *corev1.Resource) {
				if *tag != "" {
					r.Tags = []string{*tag}
				}
			}
		},
		Columns: []resource.Column[corev1.Resource]{
			{Name: "identifier", Value: func(r *corev1.Resource) string { return r.Identifier }},
			{Name: "name", Value: func(r *corev1.Resource) string { return r.Name }},
			{Name: "type", Value: func(r *corev1.Resource) string { return r.Type.Name }},
			{Name: "created", Value: func(r *corev1.Resource) string { return r.CreatedAt }},
		},
	})

	cmd.AddCommand(newCoreResourceTagCommand(opts))

	return cmd
}
