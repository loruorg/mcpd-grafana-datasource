package plugin

import (
	"strings"
	"testing"

	mcpd "github.com/loruorg/mcpd/sdks/go"
)

func TestFilters(t *testing.T) {
	many := make([]string, 150)
	for i := range many {
		many[i] = strings.Repeat("m", i+1)
	}
	for _, c := range []struct {
		name   string
		source mcpd.QuerySource
		rows   []condition
		where  string
		want   string
	}{
		{"nothing", "traces", nil, "", ""},
		{"a row that is not filled in yet", "traces", []condition{{Field: "name", Op: "eq"}, {Op: "eq", Values: []string{"x"}}}, "", ""},
		{"one value", "traces", []condition{{"environment", "eq", []string{"production"}}}, "",
			`{"field":"environment","op":"eq","value":"production"}`},
		{"several values", "spans", []condition{{"model", "eq", []string{"a", "b"}}}, "",
			`{"field":"model","op":"in","value":["a","b"]}`},
		{"all values", "traces", []condition{{"environment", "eq", []string{"*"}}, {"name", "ne", []string{"*"}}}, "", ""},
		{"a run by the model of a step", "traces", []condition{{"model", "eq", []string{"a"}}}, "",
			`{"some_span":{"field":"model","op":"eq","value":"a"}}`},
		{"a run without the model", "traces", []condition{{"model", "ne", []string{"a"}}}, "",
			`{"not":{"some_span":{"field":"model","op":"eq","value":"a"}}}`},
		{"a step by its run", "spans", []condition{{"tool_count", "gt", []string{"3"}}}, "",
			`{"in_trace":{"field":"tool_count","op":"gt","value":"3"}}`},
		{"with a filter by hand", "traces", []condition{{"release", "not_exists", nil}}, `{"field":"cost","op":"gt","value":1}`,
			`{"and":[{"not":{"field":"release","op":"exists","value":true}},{"field":"cost","op":"gt","value":1}]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := filterOf(c.source, c.rows, c.where)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Errorf("\n got %s\nwant %s", got, c.want)
			}
		})
	}

	got, err := filterOf("spans", []condition{{"model", "eq", many}}, "")
	if err != nil || strings.Count(string(got), `"op":"in"`) != 2 {
		t.Errorf("mcpd takes 100 values in a list, so 150 are two lists: %v", err)
	}

	for name, rows := range map[string][]condition{
		"a digest":           {{"user_id", "eq", []string{"sha256:0a1b"}}},
		"two values for one": {{"cost", "gt", []string{"1", "2"}}},
		"no such operator":   {{"cost", "like", []string{"1"}}},
	} {
		if _, err := filterOf("traces", rows, ""); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	if _, err := filterOf("traces", nil, `{"field":`); err == nil {
		t.Error("broken JSON must be refused")
	}
}
