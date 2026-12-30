package plugin

import (
	"context"
	"fmt"

	"github.com/grafana/grafana-plugin-sdk-go/data"
	mcpd "github.com/loruorg/mcpd/sdks/go"
)

// values lists what a field held in the window, for a variable or a filter box.
// It asks the analytics rather than mcpd's discovery, which knows only some
// fields and no time.
func (d *Datasource) values(ctx context.Context, q query) (data.Frames, error) {
	if q.Field == "" {
		return nil, fmt.Errorf("choose the field whose values you want")
	}
	var found []string
	if q.Field == "project" {
		if err := d.client.get(ctx, "/v1/api/projects", nil, &found); err != nil {
			return nil, err
		}
		return data.Frames{data.NewFrame("", data.NewField("text", nil, found))}, nil
	}
	q.Measures = []mcpd.Measure{{Agg: mcpd.AggregateFnCount}}
	q.GroupBy = []string{q.Field}
	if q.Limit == 0 {
		q.Limit = maxGroups
	}
	ask, err := q.analytics(d.client.content)
	if err != nil {
		return nil, err
	}
	var answer mcpd.AnalyticsResult
	if err := d.client.post(ctx, "/v1/api/analytics/query", ask, &answer); err != nil {
		return nil, err
	}
	for _, row := range answer.Groups {
		g, err := groupOf(row, q.GroupBy)
		if err != nil {
			return nil, err
		}
		if g[0] != none {
			found = append(found, g[0])
		}
	}
	return data.Frames{data.NewFrame("", data.NewField("text", nil, found))}, nil
}
