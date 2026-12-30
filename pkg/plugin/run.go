package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
	mcpd "github.com/loruorg/mcpd/sdks/go"
)

// maxText bounds one prompt or answer in the trace view, which draws each one
// as a single table cell. The run in mcpd has the whole text.
const maxText = 16 << 10

// tag is one detail of a span, in the form Grafana's trace view reads.
type tag struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}

type traceLog struct {
	Timestamp float64 `json:"timestamp"`
	Name      string  `json:"name,omitempty"`
	Fields    []tag   `json:"fields"`
}

type traceLink struct {
	TraceID string `json:"traceID"`
	SpanID  string `json:"spanID"`
	Tags    []tag  `json:"tags,omitempty"`
}

// run answers with one run as a trace.
func (d *Datasource) run(ctx context.Context, q query) (data.Frames, error) {
	id := strings.ToLower(strings.TrimSpace(q.TraceID))
	if id == "" {
		return nil, fmt.Errorf("give the trace ID of a run")
	}
	include := "scores"
	if d.client.content {
		include = "scores,logs"
	}
	var found mcpd.TraceDetail
	err := d.client.get(ctx, "/v1/api/traces/"+url.PathEscape(id), url.Values{"include": {include}}, &found)
	var said *apiError
	if errors.As(err, &said) && said.status == http.StatusNotFound {
		return nil, &apiError{status: said.status, message: fmt.Sprintf("mcpd has no run with the trace ID %s. It can be older than what mcpd keeps, or in a project that this key does not reach.", id)}
	}
	if err != nil {
		return nil, err
	}
	frame, err := d.traceFrame(found)
	if err != nil {
		return nil, err
	}
	return data.Frames{frame}, nil
}

func (d *Datasource) traceFrame(found mcpd.TraceDetail) (*data.Frame, error) {
	scores := map[string][]mcpd.Score{}
	for _, s := range found.Scores {
		scores[text(s.SpanID)] = append(scores[text(s.SpanID)], s)
	}
	logs := map[string][]mcpd.LogRecord{}
	if d.client.content {
		for _, l := range found.Logs {
			logs[text(l.SpanID)] = append(logs[text(l.SpanID)], l)
		}
	}

	frame := data.NewFrame("Trace",
		data.NewField("traceID", nil, []string{}),
		data.NewField("spanID", nil, []string{}),
		data.NewField("parentSpanID", nil, []*string{}),
		data.NewField("operationName", nil, []string{}),
		data.NewField("serviceName", nil, []string{}),
		data.NewField("kind", nil, []string{}),
		data.NewField("statusCode", nil, []int64{}),
		data.NewField("statusMessage", nil, []string{}),
		data.NewField("startTime", nil, []float64{}),
		data.NewField("duration", nil, []float64{}),
		data.NewField("serviceTags", nil, []json.RawMessage{}),
		data.NewField("tags", nil, []json.RawMessage{}),
		data.NewField("logs", nil, []json.RawMessage{}),
		data.NewField("references", nil, []json.RawMessage{}),
		data.NewField("warnings", nil, []json.RawMessage{}),
	)
	frame.SetMeta(&data.FrameMeta{PreferredVisualization: data.VisTypeTrace})

	for _, s := range found.Spans {
		// What belongs to the run and to no step of it shows on the first step.
		about := []string{s.SpanID}
		if s.IsRoot {
			about = append(about, "")
		}
		tags := d.tags(s)
		if s.IsRoot {
			tags = append(tags, tag{"mcpd.url", d.client.runURL(s.Correlation.Project, s.TraceID)})
		}
		entries := d.stepLogs(s)
		for _, id := range about {
			for _, score := range scores[id] {
				tags = append(tags, tag{"score." + score.ScorerID, score.Value})
			}
			for _, l := range logs[id] {
				entries = append(entries, traceLog{
					Timestamp: millis(l.Timestamp),
					Fields:    []tag{{"level", l.Level}, {"message", cut(l.Message)}},
				})
			}
		}
		links := make([]traceLink, 0, len(s.Links))
		for _, l := range s.Links {
			link := traceLink{TraceID: l.TraceID, SpanID: text(l.SpanID)}
			if l.Kind != nil {
				link.Tags = []tag{{"kind", *l.Kind}}
			}
			links = append(links, link)
		}
		warnings := []string{}
		if s.EndTime == nil && !s.IsEvent {
			warnings = append(warnings, "This step has no end yet. It is still running, or its process stopped before it could say so.")
		}
		var cells []json.RawMessage
		for _, part := range []any{serviceTags(s.Correlation), tags, entries, links, warnings} {
			cell, err := json.Marshal(part)
			if err != nil {
				return nil, fmt.Errorf("the details of step %s cannot be written as JSON: %w", s.SpanID, err)
			}
			cells = append(cells, cell)
		}
		code, message := d.status(s)
		service := s.Correlation.Project
		if s.Correlation.ServiceName != nil {
			service = *s.Correlation.ServiceName
		}
		frame.AppendRow(s.TraceID, s.SpanID, s.ParentSpanID, s.Name, service, string(s.Kind), code, message,
			millis(s.StartTime), duration(s), cells[0], cells[1], cells[2], cells[3], cells[4])
	}
	return frame, nil
}

// status gives the code of OpenTelemetry, and the text of a failure when this
// data source may show texts.
func (d *Datasource) status(s mcpd.Span) (int64, string) {
	switch s.Status {
	case mcpd.SpanStatusOk:
		return 1, ""
	case mcpd.SpanStatusError:
		if s.Error == nil {
			return 2, ""
		}
		if d.client.content {
			return 2, cut(s.Error.Message)
		}
		return 2, text(s.Error.Kind)
	default:
		return 0, ""
	}
}

func (d *Datasource) tags(s mcpd.Span) []tag {
	tags := []tag{}
	add := func(key string, value *string) {
		if value != nil && *value != "" {
			tags = append(tags, tag{key, *value})
		}
	}
	count := func(key string, value *uint64) {
		if value != nil {
			tags = append(tags, tag{key, *value})
		}
	}
	if s.Status == mcpd.SpanStatusError {
		tags = append(tags, tag{"error", true})
	}
	if s.Outcome != nil {
		tags = append(tags, tag{"outcome", *s.Outcome})
	}
	if text(s.EntityName) != text(s.Model) {
		add("agent_or_tool", s.EntityName)
	}
	add("model", s.Model)
	add("provider", s.Provider)
	add("finish_reason", s.FinishReason)
	if u := s.Usage; u != nil {
		count("tokens.input", u.InputTokens)
		if u.InputDetails != nil {
			count("tokens.input.cached", u.InputDetails.CacheRead)
		}
		count("tokens.output", u.OutputTokens)
		if u.OutputDetails != nil {
			count("tokens.output.reasoning", u.OutputDetails.Reasoning)
		}
	}
	if s.Cost != nil && s.Cost.TotalCost != nil {
		tags = append(tags, tag{"cost." + strings.ToLower(s.Cost.Currency), rounded(*s.Cost.TotalCost, 1e9)})
	}
	if s.TimeToFirstTokenMs != nil {
		tags = append(tags, tag{"time_to_first_token_ms", rounded(*s.TimeToFirstTokenMs, 10)})
	}
	add("tool_version", s.ToolVersion)
	add("mcp_server", s.McpServer)
	if s.Error != nil {
		add("error.kind", s.Error.Kind)
	}
	if len(s.Tags) > 0 {
		tags = append(tags, tag{"tags", strings.Join(s.Tags, ", ")})
	}
	if d.client.content {
		for _, part := range []struct {
			key  string
			body json.RawMessage
		}{{"input", s.Input}, {"output", s.Output}} {
			if len(part.body) > 0 && string(part.body) != "null" {
				tags = append(tags, tag{part.key, readable(part.body)})
			}
		}
	}
	return tags
}

// stepLogs shows the error of a step as an event, where the trace view gives
// long texts room.
func (d *Datasource) stepLogs(s mcpd.Span) []traceLog {
	if s.Error == nil || !d.client.content {
		return []traceLog{}
	}
	when := s.StartTime
	if s.EndTime != nil {
		when = *s.EndTime
	}
	fields := []tag{{"message", cut(s.Error.Message)}}
	if s.Error.Stack != nil {
		fields = append(fields, tag{"stack", cut(*s.Error.Stack)})
	}
	return []traceLog{{Timestamp: millis(when), Name: "error", Fields: fields}}
}

func serviceTags(c mcpd.Correlation) []tag {
	tags := []tag{{"project", c.Project}}
	for _, one := range []struct {
		key   string
		value *string
	}{
		{"environment", c.Environment}, {"service.version", c.ServiceVersion}, {"release", c.Release},
		{"session", c.SessionID}, {"thread", c.ThreadID}, {"user", c.UserID},
	} {
		if one.value != nil {
			tags = append(tags, tag{one.key, *one.value})
		}
	}
	return tags
}

// readable is a JSON string without its quotes, and any other JSON as it is.
func readable(body json.RawMessage) string {
	var plain string
	if json.Unmarshal(body, &plain) == nil {
		return cut(plain)
	}
	return cut(string(body))
}

func cut(s string) string {
	if len(s) <= maxText {
		return s
	}
	return strings.ToValidUTF8(s[:maxText], "") + " [cut here, the run in mcpd has all of it]"
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// rounded takes off what a sum of floats leaves behind, for a person who reads it.
func rounded(v, places float64) float64 { return math.Round(v*places) / places }

func millis(t time.Time) float64 { return float64(t.UnixMicro()) / 1e3 }

func duration(s mcpd.Span) float64 {
	switch {
	case s.DurationNs != nil:
		return float64(*s.DurationNs) / 1e6
	case s.EndTime != nil:
		return float64(s.EndTime.Sub(s.StartTime)) / 1e6
	default:
		return 0
	}
}
