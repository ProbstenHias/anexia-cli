package command

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"
)

type completionLookup struct{}

const completionTimeout = 5 * time.Second

// CompleteIdentities completes names, codes and IDs from a context-aware listing.
func CompleteIdentities(list func(context.Context, *cobra.Command, []string, string) ([]Identity, error)) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		var truncated int
		ctx, cancel := context.WithTimeout(context.WithValue(cmd.Context(), completionLookup{}, &truncated), completionTimeout)
		defer cancel()
		items, err := list(ctx, cmd, args, prefix)
		if err != nil || truncated != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return identitySuggestions(items, prefix), cobra.ShellCompDirectiveNoFileComp
	}
}

func identitySuggestions(items []Identity, prefix string) []string {
	owners := make(map[string]string)
	ambiguous := make(map[string]bool)
	for _, item := range items {
		for _, value := range []string{item.Name, item.Code, item.ID} {
			key := strings.ToLower(value)
			if id, ok := owners[key]; ok && id != item.ID {
				ambiguous[key] = true
			}
			owners[key] = item.ID
		}
	}
	var results []string
	seen := make(map[string]bool)
	prefix = strings.ToLower(prefix)
	for _, item := range items {
		preferred := item.Name
		if item.Code != "" {
			preferred = item.Code
		}
		if preferred == "" {
			preferred = item.ID
		}
		for _, value := range []string{preferred, item.Name, item.ID} {
			if value == "" || !strings.HasPrefix(strings.ToLower(value), prefix) {
				continue
			}
			candidate, description := value, item.ID
			if item.Code != "" {
				description = item.Code
			}
			if item.CompleteID || !safeCompletion(value) || ambiguous[strings.ToLower(value)] {
				candidate = item.ID
			}
			if candidate == item.ID || candidate == item.Code {
				description = item.Name
			}
			if !safeCompletion(candidate) || !strings.HasPrefix(strings.ToLower(candidate), prefix) || seen[candidate] {
				continue
			}
			seen[candidate] = true
			if candidate == description {
				description = ""
			}
			description = strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return ' '
				}
				return r
			}, description)
			if description != "" {
				candidate = cobra.CompletionWithDesc(candidate, description)
			}
			results = append(results, candidate)
			break
		}
	}
	return results
}

func safeCompletion(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && !strings.HasPrefix(value, "-") && !strings.ContainsFunc(value, unicode.IsControl)
}

// CompleteValues completes fixed flag or argument values without file fallback.
func CompleteValues(values ...string) cobra.CompletionFunc {
	return func(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
		var result []string
		for _, value := range values {
			if strings.HasPrefix(strings.ToLower(value), strings.ToLower(prefix)) {
				result = append(result, value)
			}
		}
		return result, cobra.ShellCompDirectiveNoFileComp
	}
}
