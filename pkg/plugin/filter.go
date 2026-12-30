package plugin

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	mcpd "github.com/loruorg/mcpd/sdks/go"
)

// condition is one row of the filter in the query editor.
type condition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values"`
}

// everything is the value of a variable that stands for "All": the condition
// falls away, so runs without a value for the field stay in too.
const everything = "*"

// maxValues is how many values mcpd takes in one list.
const maxValues = 100

var stepFields = []string{
	"span_id", "parent_span_id", "finish_reason", "time_to_first_token_ms", "entity_kind", "entity_id",
	"entity_name", "tool_version", "mcp_server", "model", "provider", "is_root", "is_event",
}

var runFields = []string{
	"span_count", "error_count", "blocked_count", "model_count", "tool_count", "min_score", "is_complete",
}

func isStepField(name string) bool {
	return slices.Contains(stepFields, name) || strings.HasPrefix(name, "attributes.")
}

// filterOf joins the rows of the editor and the filter written by hand into
// what mcpd reads. It returns nil when nothing is asked.
func filterOf(source mcpd.QuerySource, rows []condition, byHand string) (json.RawMessage, error) {
	var all []json.RawMessage
	for _, row := range rows {
		one, err := row.filter(source)
		if err != nil {
			return nil, err
		}
		if one != nil {
			all = append(all, one)
		}
	}
	if byHand = strings.TrimSpace(byHand); byHand != "" {
		if !json.Valid([]byte(byHand)) {
			return nil, fmt.Errorf("the JSON filter is not valid JSON")
		}
		all = append(all, json.RawMessage(byHand))
	}
	switch len(all) {
	case 0:
		return nil, nil
	case 1:
		return all[0], nil
	default:
		return mcpd.AllOf(all...), nil
	}
}

func (c condition) filter(source mcpd.QuerySource) (json.RawMessage, error) {
	if c.Field == "" {
		return nil, nil
	}
	test, negated, err := c.test()
	if err != nil || test == nil {
		return nil, err
	}
	// A field of the steps asked about a run means "one of its steps", and the
	// other way round "the run it is in". The negation stays outside: a run
	// without the model is one in which no step used it.
	switch {
	case source == mcpd.QuerySourceTraces && isStepField(c.Field):
		test = mcpd.SomeSpan(test)
	case source == mcpd.QuerySourceSpans && slices.Contains(runFields, c.Field):
		test = mcpd.InTrace(test)
	}
	if negated {
		test = mcpd.NoneOf(test)
	}
	return test, nil
}

// test is the condition without its negation, and whether it is negated.
func (c condition) test() (test json.RawMessage, negated bool, err error) {
	switch c.Op {
	case "exists":
		return mcpd.Exists(c.Field), false, nil
	case "not_exists":
		return mcpd.Exists(c.Field), true, nil
	}
	values := slices.DeleteFunc(slices.Clone(c.Values), func(v string) bool { return v == "" })
	if len(values) == 0 {
		return nil, false, nil
	}
	if c.Field == "user_id" || c.Field == "author_id" {
		for _, v := range values {
			if strings.HasPrefix(v, "sha256:") {
				return nil, false, fmt.Errorf("mcpd keeps %s as a digest, and a digest cannot be looked up: filter with the plain id that your agent sent", c.Field)
			}
		}
	}
	switch c.Op {
	case "", "eq", "in", "ne", "not_in":
		if slices.Contains(values, everything) {
			return nil, false, nil
		}
		negated = c.Op == "ne" || c.Op == "not_in"
		return oneOf(c.Field, values), negated, nil
	case "gt", "gte", "lt", "lte", "contains", "starts_with":
		if len(values) > 1 {
			return nil, false, fmt.Errorf("the condition on %s takes one value and got %d", c.Field, len(values))
		}
		return mcpd.Where(c.Field, mcpd.FilterOp(c.Op), values[0]), false, nil
	default:
		return nil, false, fmt.Errorf("%q is not an operator of a filter", c.Op)
	}
}

func oneOf(field string, values []string) json.RawMessage {
	if len(values) == 1 {
		return mcpd.Where(field, mcpd.FilterOpEq, values[0])
	}
	var lists []json.RawMessage
	for part := range slices.Chunk(values, maxValues) {
		lists = append(lists, mcpd.Where(field, mcpd.FilterOpIn, part))
	}
	if len(lists) == 1 {
		return lists[0]
	}
	return mcpd.AnyOf(lists...)
}
