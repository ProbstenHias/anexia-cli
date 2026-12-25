package cli

import (
	"context"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
	frontier "go.anx.io/go-anxcloud/pkg/apis/frontier/v1"

	"github.com/ProbstenHias/anexia-cli/internal/command"
	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

func newFrontierAction(opts *globalOptions) *cobra.Command {
	r := frontierResource[frontier.Action, *frontier.Action]{opts: opts, noun: "action", plural: "actions", object: func(id string) *frontier.Action { return &frontier.Action{Identifier: id} }, identity: func(a *frontier.Action) command.Identity {
		return command.Identity{ID: a.Identifier, Name: a.HTTPRequestMethod}
	}, scopeFlag: "endpoint", scopeID: func(a *frontier.Action) string { return a.EndpointIdentifier }, scopeResolve: func(ctx context.Context, cmd *cobra.Command, input string) (string, error) {
		return frontierEndpoints(opts).resolve(ctx, cmd, input, "")
	}}
	create, update := r.writes(func(ctx context.Context, cmd *cobra.Command, a *frontier.Action, scope string) error {
		if cmd.Name() == "update" {
			if err := command.RequireChanges(cmd, "method", "type", "rewrite-url", "mock-body", "mock-language", "function"); err != nil {
				return err
			}
		}
		a.EndpointIdentifier = scope
		if err := frontierString(cmd, "method", &a.HTTPRequestMethod); err != nil {
			return err
		}
		a.HTTPRequestMethod = strings.ToUpper(a.HTTPRequestMethod)
		return configureFrontierAction(ctx, cmd, opts, a)
	})
	for _, cmd := range []*cobra.Command{create, update} {
		cmd.Flags().String("method", "", "HTTP method")
		cmd.Flags().String("type", "", "rewrite, mock, function, async-function, or async-result")
		cmd.Flags().String("rewrite-url", "", "target URL for rewrite")
		cmd.Flags().String("mock-body", "", "response body for mock")
		cmd.Flags().String("mock-language", "", "response language for mock")
		cmd.Flags().String("function", "", "e5e function name or identifier")
		registerCompletion(cmd, "function", functionResource(opts).completion())
		registerCompletion(cmd, "method", httpMethodCompletion())
		registerCompletion(cmd, "type", command.CompleteValues("rewrite", "mock", "function", "async-function", "async-result"))
	}
	command.Required(create, "method", "type")
	create.Example = "  anexia api-gateway action create --endpoint health --method GET --type mock --mock-body 'ok'"
	update.Example = "  anexia api-gateway action update GET --endpoint health --type mock --mock-body 'healthy'"
	return r.group("Manage Frontier actions; use the HTTP method as the action name", create, update)
}

func configureFrontierAction(ctx context.Context, cmd *cobra.Command, opts *globalOptions, a *frontier.Action) error {
	flags := cmd.Flags()
	old := a.Type
	if flags.Changed("type") {
		input, err := flags.GetString("type")
		if err != nil {
			return err
		}
		switch input {
		case "rewrite":
			a.Type = frontier.ActionTypeURLRewrite
		case "mock":
			a.Type = frontier.ActionTypeMockResponse
		case "function":
			a.Type = frontier.ActionTypeE5EFunction
		case "async-function":
			a.Type = frontier.ActionTypeE5EAsyncFunction
		case "async-result":
			a.Type = frontier.ActionTypeE5EAsyncResult
		default:
			return errmap.Usagef("--type must be rewrite, mock, function, async-function, or async-result")
		}
	}
	rewrite := a.Type == frontier.ActionTypeURLRewrite
	mock := a.Type == frontier.ActionTypeMockResponse
	function := a.Type == frontier.ActionTypeE5EFunction || a.Type == frontier.ActionTypeE5EAsyncFunction || a.Type == frontier.ActionTypeE5EAsyncResult
	if !rewrite && flags.Changed("rewrite-url") || !mock && (flags.Changed("mock-body") || flags.Changed("mock-language")) || !function && flags.Changed("function") {
		return errmap.Usagef("action flags must match the action type: --rewrite-url for rewrite, --mock-body/--mock-language for mock, or --function for function actions")
	}
	if old != a.Type || a.Meta == nil {
		a.Meta = &frontier.ActionMeta{}
	}
	switch {
	case rewrite:
		meta := frontier.ActionMetaURLRewrite{}
		if a.Meta.ActionMetaURLRewrite != nil {
			meta = *a.Meta.ActionMetaURLRewrite
		}
		if err := frontierString(cmd, "rewrite-url", &meta.URL); err != nil {
			return err
		}
		u, err := url.Parse(meta.URL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return errmap.Usagef("rewrite requires an HTTP or HTTPS --rewrite-url")
		}
		a.Meta = &frontier.ActionMeta{ActionMetaURLRewrite: &meta}
	case mock:
		meta := frontier.ActionMetaMockResponse{}
		if a.Meta.ActionMetaMockResponse != nil {
			meta = *a.Meta.ActionMetaMockResponse
		}
		if err := frontierString(cmd, "mock-body", &meta.Body); err != nil {
			return err
		}
		if err := frontierString(cmd, "mock-language", &meta.Language); err != nil {
			return err
		}
		if old != a.Type && !flags.Changed("mock-body") {
			return errmap.Usagef("mock requires --mock-body")
		}
		a.Meta = &frontier.ActionMeta{ActionMetaMockResponse: &meta}
	case function:
		if !flags.Changed("function") {
			if old != a.Type {
				return errmap.Usagef("function actions require --function")
			}
			return nil
		}
		input, err := flags.GetString("function")
		if err != nil {
			return err
		}
		id, err := functionResource(opts).resolve(ctx, cmd, input)
		if err != nil {
			return err
		}
		switch a.Type {
		case frontier.ActionTypeE5EFunction:
			a.Meta = &frontier.ActionMeta{ActionMetaE5EFunction: &frontier.ActionMetaE5EFunction{FunctionIdentifier: id}}
		case frontier.ActionTypeE5EAsyncFunction:
			a.Meta = &frontier.ActionMeta{ActionMetaE5EAsyncFunction: &frontier.ActionMetaE5EAsyncFunction{FunctionIdentifier: id}}
		case frontier.ActionTypeE5EAsyncResult:
			a.Meta = &frontier.ActionMeta{ActionMetaE5EAsyncResult: &frontier.ActionMetaE5EAsyncResult{FunctionIdentifier: id}}
		}
	default:
		if flags.Changed("type") {
			return errmap.Usagef("unsupported action type")
		}
	}
	return nil
}
