package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/gtime"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	mcpd "github.com/loruorg/mcpd/sdks/go"
)

const (
	formatTotals = "totals"

	defaultGroups = 20
	maxGroups     = 200
	// maxPoints is how many points mcpd puts in one series, over all groups.
	maxPoints = 20_000

	// none is the group of the rows that have no value for the field.
	none = "(none)"
)

// numbers counts, sums and averages, over time or for the whole window.
func (d *Datasource) numbers(ctx context.Context, q query) (data.Frames, error) {
	ask, err := q.analytics(d.client.content)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(ask.Measures))
	for i, m := range ask.Measures {
		names[i] = nameOf(m)
	}
	totals := q.Format == formatTotals
	if !totals {
		width, err := q.width(*ask.Limit)
		if err != nil {
			return nil, err
		}
		ask.Bucket = mcpd.Ptr(fmt.Sprintf("%ds", width))
	}
	var found mcpd.AnalyticsResult
	if err := d.client.post(ctx, "/v1/api/analytics/query", ask, &found); err != nil {
		return nil, err
	}
	var frames data.Frames
	if totals {
		frames, err = table(ask, names, found)
	} else {
		frames, err = q.series(ask, names, found)
	}
	if err != nil {
		return nil, err
	}
	if found.Truncated && len(frames) > 0 {
		frames[0].AppendNotices(data.Notice{
			Severity: data.NoticeSeverityInfo,
			Text:     fmt.Sprintf("There are more than %d groups. This shows the first ones by %s.", *ask.Limit, names[0]),
		})
	}
	return frames, nil
}

// analytics is the query as mcpd takes it, still without a bucket.
func (q query) analytics(content bool) (mcpd.AnalyticsQuery, error) {
	var ask mcpd.AnalyticsQuery
	source := q.Source
	if source == "" {
		source = mcpd.QuerySourceTraces
	}
	if len(q.Measures) == 0 {
		return ask, fmt.Errorf("choose at least one number to show")
	}
	rows := q.Filters
	for _, field := range q.GroupBy {
		if !content && isContent(source, field) {
			return ask, fmt.Errorf("%s holds recorded texts, and this data source does not show them. An administrator can turn on prompts and answers in its settings", field)
		}
		// Tool calls have no model, and grouping by model would show them as a
		// group without a name and without a cost.
		if source == mcpd.QuerySourceSpans && isStepField(field) {
			rows = append(rows[:len(rows):len(rows)], condition{Field: field, Op: "exists"})
		}
	}
	filter, err := filterOf(source, rows, q.Where)
	if err != nil {
		return ask, err
	}
	limit := q.Limit
	if limit == 0 {
		limit = defaultGroups
	}
	limit = min(limit, maxGroups)
	return mcpd.AnalyticsQuery{
		Project:  &q.Project,
		Source:   source,
		Filter:   filter,
		From:     at(q.window.From),
		To:       at(q.window.To),
		Measures: q.Measures,
		GroupBy:  q.GroupBy,
		Limit:    &limit,
	}, nil
}

// isContent says that the values of a field are what a person or a model wrote,
// or can be: instrumentations put prompts into attributes.
func isContent(source mcpd.QuerySource, field string) bool {
	return strings.HasPrefix(field, "attributes.") ||
		(source == mcpd.QuerySourceFeedback && (field == "value" || field == "comment"))
}

// width is how many seconds each point covers: what the query says, else the
// interval of the panel, and never so few that mcpd refuses the series.
func (q query) width(groups uint32) (int64, error) {
	wanted := q.interval
	switch raw := strings.TrimSpace(q.Bucket); raw {
	case "", "$__interval", "${__interval}", "auto":
	default:
		parsed, err := gtime.ParseDuration(raw)
		if err != nil {
			return 0, fmt.Errorf("%q is not an interval: write 30s, 5m, 1h or 1d", raw)
		}
		wanted = parsed
	}
	if len(q.GroupBy) == 0 {
		groups = 1
	}
	window := q.window.To.Sub(q.window.From).Seconds()
	narrowest := math.Ceil(window / float64(maxPoints/int(groups)-1))
	return int64(max(1, math.Ceil(wanted.Seconds()), narrowest)), nil
}

// nameOf is the name mcpd gives a measure in its answer.
func nameOf(m mcpd.Measure) string {
	switch {
	case m.Label != nil && *m.Label != "":
		return *m.Label
	case m.Field != nil && *m.Field != "":
		return fmt.Sprintf("%s_%s", m.Agg, *m.Field)
	default:
		return string(m.Agg)
	}
}

// unitOf is Grafana's unit for a measure, empty when the number has none.
func unitOf(m mcpd.Measure) string {
	switch m.Agg {
	case mcpd.AggregateFnShare:
		return "percentunit"
	case mcpd.AggregateFnCount, mcpd.AggregateFnCountDistinct:
		return "short"
	}
	if m.Field == nil {
		return ""
	}
	switch *m.Field {
	case "cost":
		// mcpd counts every total in US dollars.
		return "currencyUSD"
	case "duration_ms", "time_to_first_token_ms":
		return "ms"
	case "input_tokens", "output_tokens", "total_tokens", "span_count", "error_count", "blocked_count", "model_count", "tool_count":
		return "short"
	}
	return ""
}

// addsUp says that a bucket without rows is a zero and not a gap: nothing was
// spent in an hour without runs, but its median duration is not known.
func addsUp(m mcpd.Measure) bool {
	return m.Agg == mcpd.AggregateFnCount || m.Agg == mcpd.AggregateFnCountDistinct || m.Agg == mcpd.AggregateFnSum
}

// group is the value of each `group_by` field of one row, in the order asked.
type group []string

func (g group) key() string { return strings.Join(g, "\x00") }

func groupOf(row mcpd.AnalyticsRow, by []string) (group, error) {
	if len(by) == 0 {
		return nil, nil
	}
	var said map[string]*string
	if err := json.Unmarshal(row.Group, &said); err != nil {
		return nil, fmt.Errorf("mcpd named a group in a form this plugin does not know: %w", err)
	}
	g := make(group, len(by))
	for i, field := range by {
		if g[i] = none; said[field] != nil {
			g[i] = *said[field]
		}
	}
	return g, nil
}

func valuesOf(row mcpd.AnalyticsRow, names []string) ([]*float64, error) {
	var said map[string]*float64
	if err := json.Unmarshal(row.Values, &said); err != nil {
		return nil, fmt.Errorf("mcpd gave a value that is not a number: %w", err)
	}
	values := make([]*float64, len(names))
	for i, name := range names {
		values[i] = said[name]
	}
	return values, nil
}

// table is one row for each group, in a form that alert rules read as numbers too.
func table(ask mcpd.AnalyticsQuery, names []string, found mcpd.AnalyticsResult) (data.Frames, error) {
	groups := make([][]string, len(ask.GroupBy))
	values := make([][]*float64, len(names))
	for _, row := range found.Groups {
		g, err := groupOf(row, ask.GroupBy)
		if err != nil {
			return nil, err
		}
		v, err := valuesOf(row, names)
		if err != nil {
			return nil, err
		}
		for i := range g {
			groups[i] = append(groups[i], g[i])
		}
		for i := range v {
			values[i] = append(values[i], v[i])
		}
	}
	frame := data.NewFrame("")
	frame.SetMeta(&data.FrameMeta{Type: data.FrameTypeNumericLong, TypeVersion: data.FrameTypeVersion{0, 1}})
	for i, field := range ask.GroupBy {
		frame.Fields = append(frame.Fields, data.NewField(field, nil, groups[i]))
	}
	for i, m := range ask.Measures {
		field := data.NewField(names[i], nil, values[i])
		field.SetConfig(&data.FieldConfig{Unit: unitOf(m)})
		frame.Fields = append(frame.Fields, field)
	}
	return data.Frames{frame}, nil
}

// series is one frame for each group and measure, with a point for each bucket.
func (q query) series(ask mcpd.AnalyticsQuery, names []string, found mcpd.AnalyticsResult) (data.Frames, error) {
	if found.BucketSeconds == nil || *found.BucketSeconds == 0 {
		return nil, fmt.Errorf("mcpd answered without a time series")
	}
	step := int64(*found.BucketSeconds)
	first := found.From.Unix() / step
	last := (found.To.UnixNano() - 1) / int64(time.Second) / step
	size := int(last-first) + 1

	times := make([]time.Time, size)
	for i := range times {
		times[i] = time.Unix((first+int64(i))*step, 0).UTC()
	}

	type line struct {
		of     group
		values [][]*float64
	}
	var lines []*line
	byKey := map[string]*line{}
	for _, row := range found.Groups {
		g, err := groupOf(row, ask.GroupBy)
		if err != nil {
			return nil, err
		}
		l := &line{of: g, values: make([][]*float64, len(names))}
		for i, m := range ask.Measures {
			l.values[i] = make([]*float64, size)
			if addsUp(m) {
				for j := range l.values[i] {
					l.values[i][j] = new(float64)
				}
			}
		}
		lines = append(lines, l)
		byKey[g.key()] = l
	}
	for _, row := range found.Series {
		if row.Timestamp == nil {
			continue
		}
		g, err := groupOf(row, ask.GroupBy)
		if err != nil {
			return nil, err
		}
		v, err := valuesOf(row, names)
		if err != nil {
			return nil, err
		}
		l, slot := byKey[g.key()], int(row.Timestamp.Unix()/step-first)
		if l == nil || slot < 0 || slot >= size {
			continue
		}
		for i := range v {
			l.values[i][slot] = v[i]
		}
	}

	frames := make(data.Frames, 0, len(lines)*len(names))
	for _, l := range lines {
		for i, m := range ask.Measures {
			labels := data.Labels{}
			for j, field := range ask.GroupBy {
				labels[field] = l.of[j]
			}
			if len(names) > 1 {
				// Alert rules tell series apart by their labels alone.
				labels["measure"] = names[i]
			}
			value := data.NewField(names[i], labels, l.values[i])
			value.SetConfig(&data.FieldConfig{
				Unit:              unitOf(m),
				DisplayNameFromDS: q.legendOf(names[i], l.of, labels, len(names) > 1),
				Interval:          float64(step * 1000),
			})
			frame := data.NewFrame("", data.NewField(data.TimeSeriesTimeFieldName, nil, times), value)
			frame.SetMeta(&data.FrameMeta{Type: data.FrameTypeTimeSeriesMulti, TypeVersion: data.FrameTypeVersion{0, 1}})
			frames = append(frames, frame)
		}
	}
	if len(frames) == 0 {
		// An empty frame of the right type is "no data" for a panel and for an
		// alert rule. No frame at all is an error for a rule.
		frame := data.NewFrame("")
		frame.SetMeta(&data.FrameMeta{Type: data.FrameTypeTimeSeriesMulti, TypeVersion: data.FrameTypeVersion{0, 1}})
		frames = append(frames, frame)
	}
	return frames, nil
}

var legendPart = regexp.MustCompile(`\{\{\s*(.+?)\s*\}\}`)

func (q query) legendOf(name string, of group, labels data.Labels, several bool) string {
	if q.Legend != "" {
		return legendPart.ReplaceAllStringFunc(q.Legend, func(part string) string {
			field := legendPart.FindStringSubmatch(part)[1]
			if field == "measure" {
				return name
			}
			return labels[field]
		})
	}
	if len(of) == 0 {
		return name
	}
	label := strings.Join(of, ", ")
	if several {
		label += " " + name
	}
	return label
}
