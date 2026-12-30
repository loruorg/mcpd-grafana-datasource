package plugin

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
	mcpd "github.com/loruorg/mcpd/sdks/go"
)

// maxDeliveries is how many notifications mcpd lists at once.
const maxDeliveries = "500"

// monitors tells what the monitors of mcpd say now, or, for annotations, when
// they fired and when they recovered.
func (d *Datasource) monitors(ctx context.Context, q query) (data.Frames, error) {
	projects, err := d.projects(ctx, q.Project)
	if err != nil {
		return nil, err
	}
	var states []mcpd.MonitorState
	var sent []mcpd.Delivery
	for _, project := range projects {
		var some []mcpd.MonitorState
		if err := d.client.get(ctx, "/v1/api/monitors", url.Values{"project": {project}}, &some); err != nil {
			return nil, err
		}
		states = append(states, some...)
		if !q.History {
			continue
		}
		var told []mcpd.Delivery
		if err := d.client.get(ctx, "/v1/api/deliveries", url.Values{"project": {project}, "limit": {maxDeliveries}}, &told); err != nil {
			return nil, err
		}
		sent = append(sent, told...)
	}
	if q.History {
		return data.Frames{alertFrame(alertsOf(states, sent), q.window.From, q.window.To)}, nil
	}
	return data.Frames{monitorTable(states)}, nil
}

// projects reads a project setting that can name several, for the endpoints
// that take one at a time.
func (d *Datasource) projects(ctx context.Context, setting string) ([]string, error) {
	if setting == everything {
		var all []string
		err := d.client.get(ctx, "/v1/api/projects", nil, &all)
		return all, err
	}
	var named []string
	for _, one := range strings.Split(setting, ",") {
		if one = strings.TrimSpace(one); one != "" {
			named = append(named, one)
		}
	}
	return named, nil
}

func monitorTable(states []mcpd.MonitorState) *data.Frame {
	type row struct {
		monitor   mcpd.Monitor
		group     string
		condition mcpd.MonitorCondition
		last      *mcpd.MonitorReading
		since     *time.Time
	}
	var rows []row
	for _, s := range states {
		if len(s.Groups) == 0 {
			rows = append(rows, row{s.Monitor, "", s.Condition, s.Last, s.TrippedAt})
		}
		for _, g := range s.Groups {
			rows = append(rows, row{s.Monitor, g.Key, g.Condition, g.Last, g.TrippedAt})
		}
	}
	reading := func(read func(mcpd.MonitorReading) *float64) func(row) *float64 {
		return func(r row) *float64 {
			if r.last == nil {
				return nil
			}
			return read(*r.last)
		}
	}
	frame := data.NewFrame("",
		data.NewField("Monitor", nil, each(rows, func(r row) string { return r.monitor.Name })),
		data.NewField("Group", nil, each(rows, func(r row) string { return r.group })),
		data.NewField("Condition", nil, each(rows, func(r row) string {
			if !r.monitor.Enabled {
				return "off"
			}
			return string(r.condition)
		})),
		data.NewField("Value", nil, each(rows, reading(func(l mcpd.MonitorReading) *float64 { return l.Value }))),
		data.NewField("Alerts when", nil, each(rows, func(r row) string { return string(r.monitor.Compare) })),
		data.NewField("Threshold", nil, each(rows, func(r row) float64 { return r.monitor.Threshold })),
		data.NewField("Since", nil, each(rows, func(r row) *time.Time { return r.since })),
		data.NewField("Checked", nil, each(rows, func(r row) *time.Time {
			if r.last == nil {
				return nil
			}
			return &r.last.At
		})),
		data.NewField("Project", nil, each(rows, func(r row) string { return r.monitor.Project })),
	)
	frame.SetMeta(&data.FrameMeta{PreferredVisualization: data.VisTypeTable})
	return frame
}

// alert is one time a monitor fired, with its end when it has one.
type alert struct {
	of      string
	project string
	from    time.Time
	to      *time.Time
}

const (
	tripped   = "monitor.tripped"
	recovered = "monitor.recovered"
	// sameAlert is how far apart the reading that tripped a monitor and the
	// notification about it are written at most.
	sameAlert = 2 * time.Minute
)

// alertsOf puts the notifications of mcpd together into alerts. mcpd writes one
// for each destination, so the same event is there more than once. A monitor
// without a destination leaves only its present state.
func alertsOf(states []mcpd.MonitorState, sent []mcpd.Delivery) []alert {
	slices.SortStableFunc(sent, func(a, b mcpd.Delivery) int { return a.CreatedAt.Compare(b.CreatedAt) })
	var all []*alert
	open := map[string]*alert{}
	for _, n := range sent {
		switch n.Event {
		case tripped:
			of := strings.TrimSuffix(n.Summary, " is alerting")
			key := n.Project + "\x00" + of
			if open[key] == nil {
				open[key] = &alert{of: of, project: n.Project, from: n.CreatedAt}
				all = append(all, open[key])
			}
		case recovered:
			key := n.Project + "\x00" + strings.TrimSuffix(n.Summary, " recovered")
			if a := open[key]; a != nil {
				a.to = &n.CreatedAt
				delete(open, key)
			}
		}
	}
	for _, s := range states {
		standing := []alert{}
		if len(s.Groups) == 0 && s.TrippedAt != nil {
			standing = append(standing, alert{of: s.Monitor.Name, project: s.Monitor.Project, from: *s.TrippedAt})
		}
		for _, g := range s.Groups {
			if g.TrippedAt != nil {
				standing = append(standing, alert{of: s.Monitor.Name + " for " + g.Key, project: s.Monitor.Project, from: *g.TrippedAt})
			}
		}
		for _, now := range standing {
			known := slices.ContainsFunc(all, func(a *alert) bool {
				return a.of == now.of && a.project == now.project && a.from.Sub(now.from).Abs() < sameAlert
			})
			if !known {
				all = append(all, &now)
			}
		}
	}
	out := each(all, func(a *alert) alert { return *a })
	slices.SortStableFunc(out, func(a, b alert) int {
		return cmp.Or(a.from.Compare(b.from), strings.Compare(a.of, b.of))
	})
	return out
}

// alertFrame names its fields as Grafana reads annotations: a row without an
// end is a line, and one with an end is a region.
func alertFrame(alerts []alert, from, to time.Time) *data.Frame {
	alerts = slices.DeleteFunc(alerts, func(a alert) bool {
		return a.from.After(to) || (a.to != nil && a.to.Before(from)) || (a.to == nil && a.from.Before(from))
	})
	return data.NewFrame("",
		data.NewField("time", nil, each(alerts, func(a alert) time.Time { return a.from })),
		data.NewField("timeEnd", nil, each(alerts, func(a alert) *time.Time { return a.to })),
		data.NewField("title", nil, each(alerts, func(a alert) string { return a.of })),
		data.NewField("text", nil, each(alerts, func(a alert) string {
			if a.to == nil {
				return "Alerting in mcpd"
			}
			return "Alerting in mcpd for " + a.to.Sub(a.from).Round(time.Second).String()
		})),
		data.NewField("tags", nil, each(alerts, func(a alert) string { return "mcpd," + a.project })),
	)
}
