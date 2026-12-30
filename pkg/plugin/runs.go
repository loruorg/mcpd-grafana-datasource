package plugin

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
	mcpd "github.com/loruorg/mcpd/sdks/go"
)

const (
	defaultRuns = 50
	maxRuns     = 500

	columnTrace   = "Trace ID"
	columnProject = "Project"
)

// runs lists runs, one row each, with a link that opens the run in mcpd and one
// that opens it as a trace here.
func (d *Datasource) runs(ctx context.Context, q query) (data.Frames, error) {
	filter, err := filterOf(mcpd.QuerySourceTraces, q.Filters, q.Where)
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit == 0 {
		limit = defaultRuns
	}
	limit = min(limit, maxRuns)
	ask := mcpd.TraceSearch{
		Project: &q.Project,
		Filter:  filter,
		From:    at(q.window.From),
		To:      at(q.window.To),
		Limit:   &limit,
	}
	if q.Sort != "" {
		ask.Sort = &q.Sort
	}
	if q.Order != "" {
		ask.Order = &q.Order
	}
	preview := q.Preview && d.client.content
	if preview {
		ask.Preview = &preview
	}
	var found mcpd.TraceListResponse
	if err := d.client.post(ctx, "/v1/api/traces/query", ask, &found); err != nil {
		return nil, err
	}
	frame := d.runTable(q.Project, found.Traces, preview)
	if q.Preview && !preview {
		frame.AppendNotices(data.Notice{
			Severity: data.NoticeSeverityInfo,
			Text:     "Questions and answers are left out. An administrator can turn on prompts and answers in the settings of this data source.",
		})
	}
	return data.Frames{frame}, nil
}

func (d *Datasource) runTable(project string, traces []mcpd.Trace, preview bool) *data.Frame {
	column := func(name string, unit string, values any, links ...data.DataLink) *data.Field {
		field := data.NewField(name, nil, values)
		field.SetConfig(&data.FieldConfig{Unit: unit, Links: links})
		return field
	}
	fields := []*data.Field{
		column("Started", "", each(traces, func(t mcpd.Trace) time.Time { return t.StartTime })),
		column("Run", "", each(traces, func(t mcpd.Trace) string { return t.Name }), data.DataLink{
			Title: "Open the run in mcpd", URL: d.client.runLink(project), TargetBlank: true,
		}),
		column("Outcome", "", each(traces, func(t mcpd.Trace) string {
			if t.Outcome == nil {
				return string(t.Status)
			}
			return string(*t.Outcome)
		})),
	}
	if preview {
		fields = append(fields,
			column("Question", "", each(traces, func(t mcpd.Trace) *string { return t.InputPreview })),
			column("Answer", "", each(traces, func(t mcpd.Trace) *string { return t.OutputPreview })),
		)
	}
	usage := func(read func(mcpd.TokenUsage) *uint64) []*float64 {
		return each(traces, func(t mcpd.Trace) *float64 {
			if t.Usage == nil {
				return nil
			}
			return float(read(*t.Usage))
		})
	}
	fields = append(fields,
		column("Duration", "ms", each(traces, func(t mcpd.Trace) *float64 {
			if t.DurationNs == nil {
				return nil
			}
			return mcpd.Ptr(float64(*t.DurationNs) / 1e6)
		})),
		column("Cost", costUnit(traces), each(traces, func(t mcpd.Trace) *float64 {
			if t.Cost == nil {
				return nil
			}
			return t.Cost.TotalCost
		})),
		column("Input tokens", "short", usage(func(u mcpd.TokenUsage) *uint64 { return u.InputTokens })),
		column("Output tokens", "short", usage(func(u mcpd.TokenUsage) *uint64 { return u.OutputTokens })),
		column("Steps", "short", each(traces, func(t mcpd.Trace) int64 { return int64(t.SpanCount) })),
		column("Failed steps", "short", each(traces, func(t mcpd.Trace) int64 { return int64(t.ErrorCount) })),
		column("Model calls", "short", each(traces, func(t mcpd.Trace) int64 { return int64(t.ModelCount) })),
		column("Tool calls", "short", each(traces, func(t mcpd.Trace) int64 { return int64(t.ToolCount) })),
		column("User", "", each(traces, func(t mcpd.Trace) *string { return t.Correlation.UserID })),
		column("Session", "", each(traces, func(t mcpd.Trace) *string { return t.Correlation.SessionID })),
		column("Environment", "", each(traces, func(t mcpd.Trace) *string { return t.Correlation.Environment })),
		column("Release", "", each(traces, func(t mcpd.Trace) *string { return t.Correlation.Release })),
		column("Tags", "", each(traces, func(t mcpd.Trace) string { return strings.Join(t.Tags, ", ") })),
		column(columnProject, "", each(traces, func(t mcpd.Trace) string { return t.Correlation.Project })),
		column(columnTrace, "", each(traces, func(t mcpd.Trace) string { return t.TraceID }), data.DataLink{
			Title: "Open the trace",
			Internal: &data.InternalDataLink{
				DatasourceUID:  d.client.uid,
				DatasourceName: d.client.name,
				Query:          map[string]string{"queryType": kindRun, "traceId": "${__value.raw}"},
			},
		}),
	)
	frame := data.NewFrame("", fields...)
	frame.SetMeta(&data.FrameMeta{PreferredVisualization: data.VisTypeTable})
	return frame
}

// runLink is the address of the run in a row, for Grafana to fill in. A query
// over several projects takes the project from the row as well.
func (s settings) runLink(project string) string {
	field := func(name string) string { return `${__data.fields["` + name + `"]:percentencode}` }
	of := url.QueryEscape(project)
	if project == everything || strings.Contains(project, ",") {
		of = field(columnProject)
	}
	return s.app + "?screen=runs&project=" + of + "&trace=" + field(columnTrace)
}

// runURL is the address of one run that is known.
func (s settings) runURL(project, trace string) string {
	return s.app + "?" + url.Values{"screen": {"runs"}, "project": {project}, "trace": {trace}}.Encode()
}

func costUnit(traces []mcpd.Trace) string {
	for _, t := range traces {
		if t.Cost != nil && t.Cost.Currency != "" && t.Cost.Currency != "USD" {
			return "currency:" + t.Cost.Currency + " "
		}
	}
	return "currencyUSD"
}

func each[T, V any](from []T, read func(T) V) []V {
	out := make([]V, len(from))
	for i, one := range from {
		out[i] = read(one)
	}
	return out
}

func float(n *uint64) *float64 {
	if n == nil {
		return nil
	}
	return mcpd.Ptr(float64(*n))
}
