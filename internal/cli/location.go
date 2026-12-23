package cli

import (
	"github.com/spf13/cobra"
	corev1 "go.anx.io/go-anxcloud/pkg/apis/core/v1"

	"github.com/ProbstenHias/anexia-cli/internal/resource"
)

func newLocationCommand(opts *globalOptions) *cobra.Command {
	return resource.Command(opts, resource.Spec[corev1.Location, *corev1.Location]{
		Noun: "location", Short: "Work with Anexia locations", List: true, Get: true,
		Identify: func(l *corev1.Location, id string) { l.Identifier = id },
		Columns: []resource.Column[corev1.Location]{
			{Name: "identifier", Value: func(l *corev1.Location) string { return l.Identifier }},
			{Name: "code", Value: func(l *corev1.Location) string { return l.Code }},
			{Name: "name", Value: func(l *corev1.Location) string { return l.Name }},
			{Name: "country", Value: func(l *corev1.Location) string { return l.CountryCode }},
			{Name: "city", Value: func(l *corev1.Location) string { return l.CityCode }},
		},
	})
}
