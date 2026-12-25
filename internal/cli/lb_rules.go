package cli

import (
	"context"

	"github.com/spf13/cobra"
	lbv1 "go.anx.io/go-anxcloud/pkg/apis/lbaas/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func lbRuleParent[T any](opts *globalOptions, apply func(*T, string, string)) lbPayload[T] {
	front := lbParent[lbv1.Frontend, *lbv1.Frontend](opts, "frontend", lbFrontendIdentity, func(o *T, id string) { apply(o, "frontend", id) })
	back := lbParent[lbv1.Backend, *lbv1.Backend](opts, "backend", lbBackendIdentity, func(o *T, id string) { apply(o, "backend", id) })
	return func(ctx context.Context, cmd *cobra.Command, o *T) error {
		f := cmd.Flags()
		if f.Changed("frontend") && f.Changed("backend") {
			return errmap.Usagef("choose either --frontend or --backend")
		}
		if f.Changed("backend") {
			return back(ctx, cmd, o)
		}
		return front(ctx, cmd, o)
	}
}

func newLBACLCommand(opts *globalOptions) *cobra.Command {
	parent := lbRuleParent(opts, func(o *lbv1.ACL, kind, id string) {
		o.ParentType = kind
		if kind == "frontend" {
			o.Frontend.Identifier = id
		} else {
			o.Backend.Identifier = id
		}
	})
	identity := func(o *lbv1.ACL) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} }
	return lbCRUD[lbv1.ACL, *lbv1.ACL](opts, lbSpec[lbv1.ACL]{
		noun: "acl", plural: "acls", parent: "frontend", otherParent: "backend", filter: parent,
		identity: identity, identify: func(o *lbv1.ACL, id string) { o.Identifier = id }, columns: lbIdentityColumns(identity),
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv1.ACL] {
		return lbRuleFlags(cmd, create, parent, func(o *lbv1.ACL) (**int, []lbRuleField) {
			return &o.Index, []lbRuleField{{"name", "ACL name", &o.Name}, {"criterion", "match criterion", &o.Criterion}, {"value", "match value", &o.Value}}
		})
	})
}

func newLBRuleCommand(opts *globalOptions) *cobra.Command {
	parent := lbRuleParent(opts, func(o *lbv1.Rule, kind, id string) {
		o.ParentType = kind
		if kind == "frontend" {
			o.Frontend.Identifier = id
		} else {
			o.Backend.Identifier = id
		}
	})
	identity := func(o *lbv1.Rule) command.Identity { return command.Identity{ID: o.Identifier, Name: o.Name} }
	return lbCRUD[lbv1.Rule, *lbv1.Rule](opts, lbSpec[lbv1.Rule]{
		noun: "rule", plural: "rules", parent: "frontend", otherParent: "backend", filter: parent,
		identity: identity, identify: func(o *lbv1.Rule, id string) { o.Identifier = id }, columns: lbIdentityColumns(identity),
	}, func(cmd *cobra.Command, create bool) lbPayload[lbv1.Rule] {
		return lbRuleFlags(cmd, create, parent, func(o *lbv1.Rule) (**int, []lbRuleField) {
			return &o.Index, []lbRuleField{
				{"name", "rule name", &o.Name},
				{"condition", "rule condition", &o.Condition},
				{"condition-test", "condition expression", &o.ConditionTest},
				{"type", "rule type", &o.Type},
				{"action", "rule action", &o.Action},
				{"redirect-type", "redirect type", &o.RedirectionType},
				{"redirect-value", "redirect target", &o.RedirectionValue},
				{"redirect-code", "redirect HTTP status", &o.RedirectionCode},
				{"rule-type", "Engine rule classification", &o.RuleType},
			}
		})
	})
}

type lbRuleField struct {
	flag, help string
	target     *string
}

func lbRuleFlags[T any](cmd *cobra.Command, create bool, parent lbPayload[T], fields func(*T) (**int, []lbRuleField)) lbPayload[T] {
	f := cmd.Flags()
	index := f.Int("index", 0, "rule position")
	var example T
	_, definitions := fields(&example)
	names := []string{"index"}
	for _, field := range definitions {
		f.String(field.flag, "", field.help)
		names = append(names, field.flag)
	}
	if create {
		required := []string{"name"}
		if f.Lookup("criterion") != nil {
			required = append(required, "criterion", "value")
		} else {
			required = append(required, "type", "action")
		}
		command.Required(cmd, required...)
		for _, name := range []string{"frontend", "backend"} {
			f.String(name, "", name+" name or identifier (choose one parent)")
		}
	}
	return func(ctx context.Context, cmd *cobra.Command, o *T) error {
		if !create {
			if err := command.RequireChanges(cmd, names...); err != nil {
				return err
			}
		}
		position, targets := fields(o)
		for _, field := range targets {
			if !f.Changed(field.flag) {
				continue
			}
			value, err := f.GetString(field.flag)
			if err != nil {
				return err
			}
			if value == "" {
				return errmap.Usagef("--%s cannot be set to an empty value", field.flag)
			}
			*field.target = value
		}
		if f.Changed("index") {
			if *index < 0 {
				return errmap.Usagef("--index must not be negative")
			}
			*position = index
		}
		if !create {
			return nil
		}
		if !f.Changed("frontend") && !f.Changed("backend") {
			return errmap.Usagef("specify --frontend or --backend")
		}
		return parent(ctx, cmd, o)
	}
}
