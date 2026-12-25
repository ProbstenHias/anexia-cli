package output

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/itchyny/gojq"
	"github.com/spf13/cobra"

	"github.com/ProbstenHias/anexia-cli/internal/errmap"
)

const (
	columnsAnnotation  = "anexia.output-columns"
	mutationAnnotation = "anexia.output-after-mutation"
)

// Selection holds an output projection validated before executing a command.
type Selection struct {
	ctx      context.Context
	query    *gojq.Code
	columns  []int
	mutation bool
}

// Selectable registers the result's column names in rendering order. A command
// that does not register a result rejects both selection flags.
func Selectable(cmd *cobra.Command, mutation bool, columns ...string) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = make(map[string]string)
	}
	cmd.Annotations[columnsAnnotation] = strings.Join(columns, ",")
	if mutation {
		cmd.Annotations[mutationAnnotation] = "true"
	}
	return cmd
}

// Select validates the requested projection against the command's result.
func Select(cmd *cobra.Command, format Format, query, columns string) (Selection, error) {
	registered, ok := cmd.Annotations[columnsAnnotation]
	if !ok {
		return Selection{}, fmt.Errorf("%s does not support --query or --columns", cmd.CommandPath())
	}
	if cmd.Flags().Changed("query") && !format.Structured() {
		return Selection{}, errors.New("--query requires -o json or -o yaml")
	}
	if cmd.Flags().Changed("columns") && format.Structured() {
		return Selection{}, errors.New("--columns requires -o table or -o tsv")
	}
	if cmd.Flags().Changed("query") {
		code, err := compile(query)
		if err != nil {
			return Selection{}, fmt.Errorf("invalid --query: %w", err)
		}
		return Selection{ctx: cmd.Context(), query: code, mutation: cmd.Annotations[mutationAnnotation] == "true"}, nil
	}
	indexes, err := columnIndexes(strings.Split(registered, ","), columns)
	return Selection{columns: indexes}, err
}

func compile(expr string) (*gojq.Code, error) {
	if strings.TrimSpace(expr) == "" {
		return nil, errors.New("expected a jq expression")
	}
	query, err := gojq.Parse(expr)
	if err != nil {
		return nil, err
	}
	return gojq.Compile(query)
}

func columnIndexes(headers []string, columns string) ([]int, error) {
	var indexes []int
	for name := range strings.SplitSeq(columns, ",") {
		name = strings.TrimSpace(name)
		index := slices.IndexFunc(headers, func(header string) bool { return strings.EqualFold(header, name) })
		if name == "" || index < 0 {
			return nil, fmt.Errorf("unknown column %q; valid columns: %s", name, strings.Join(headers, ", "))
		}
		indexes = append(indexes, index)
	}
	return indexes, nil
}

// SetSelection applies a prevalidated projection to subsequent writes.
func (w *Writer) SetSelection(selection Selection) {
	w.selection = selection
}

func selectCells(row []string, indexes []int) []string {
	selected := make([]string, len(indexes))
	for i, index := range indexes {
		selected[i] = row[index]
	}
	return selected
}

func (s Selection) evaluate(v any) (any, error) {
	input, err := queryInput(v)
	if err != nil {
		return nil, s.queryError(err)
	}
	iter := s.query.RunWithContext(s.ctx, input)
	var values []any
	for v, ok := iter.Next(); ok; v, ok = iter.Next() {
		if err, ok := v.(error); ok {
			if halt, ok := errors.AsType[*gojq.HaltError](err); ok && halt.Value() == nil {
				break
			}
			return nil, s.queryError(err)
		}
		if _, err := json.Marshal(v); err != nil {
			return nil, s.queryError(err)
		}
		values = append(values, v)
	}
	switch len(values) {
	case 0:
		return nil, nil
	case 1:
		return values[0], nil
	default:
		return values, nil
	}
}

func queryInput(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var input any
	if err := dec.Decode(&input); err != nil {
		return nil, err
	}
	return input, nil
}

func (s Selection) queryError(err error) error {
	if s.mutation {
		return errmap.Usagef("the request succeeded, but evaluating --query failed, so the full result was printed: %v", err)
	}
	return errmap.Usagef("evaluating --query: %v", err)
}

// CompleteColumns completes the current element of a comma-separated projection.
func CompleteColumns(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	registered, ok := cmd.Annotations[columnsAnnotation]
	if !ok {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	split := strings.LastIndexByte(prefix, ',') + 1
	prior, current := prefix[:split], strings.TrimSpace(prefix[split:])
	var matches []string
	for column := range strings.SplitSeq(registered, ",") {
		if column != "" && strings.HasPrefix(strings.ToLower(column), strings.ToLower(current)) {
			matches = append(matches, prior+column)
		}
	}
	return matches, cobra.ShellCompDirectiveNoFileComp
}
