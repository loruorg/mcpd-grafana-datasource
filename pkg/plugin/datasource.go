// Package plugin is the backend of the mcpd data source: it holds the key, asks
// mcpd and answers with data frames, for panels and for alert rules alike.
package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	mcpd "github.com/loruorg/mcpd/sdks/go"
)

var (
	_ backend.QueryDataHandler      = (*Datasource)(nil)
	_ backend.CheckHealthHandler    = (*Datasource)(nil)
	_ instancemgmt.InstanceDisposer = (*Datasource)(nil)
)

// atOnce is how many queries of one request run together. A dashboard sends all
// queries of a panel in one request, and mcpd on SQLite has four readers.
const atOnce = 4

// Datasource answers the queries of one configured data source.
type Datasource struct {
	client *client
	now    func() time.Time
}

// New makes the instance for one configured data source.
func New(ctx context.Context, s backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	read, err := readSettings(s)
	if err != nil {
		return nil, backend.DownstreamError(err)
	}
	opts, err := s.HTTPClientOptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("the connection settings are not usable: %w", err)
	}
	http, err := httpclient.New(opts)
	if err != nil {
		return nil, fmt.Errorf("the connection settings are not usable: %w", err)
	}
	return &Datasource{client: &client{http: http, settings: read}, now: time.Now}, nil
}

// Dispose closes idle connections when the settings change.
func (d *Datasource) Dispose() { d.client.http.CloseIdleConnections() }

// The kinds of query, as `queryType` names them.
const (
	kindNumbers  = "numbers"
	kindRuns     = "runs"
	kindRun      = "run"
	kindMonitors = "monitors"
	kindValues   = "values"
)

// query is one query as the editor stores it.
type query struct {
	QueryType string `json:"queryType"`
	// Project reads another project than the one in the settings.
	Project string           `json:"project"`
	Source  mcpd.QuerySource `json:"source"`
	Filters []condition      `json:"filters"`
	// Where is a filter in mcpd's own JSON, on top of Filters.
	Where string `json:"where"`
	Limit uint32 `json:"limit"`

	// Numbers.
	Measures []mcpd.Measure `json:"measures"`
	GroupBy  []string       `json:"groupBy"`
	Format   string         `json:"format"`
	Bucket   string         `json:"bucket"`
	Legend   string         `json:"legend"`

	// Runs.
	Sort    string `json:"sort"`
	Order   string `json:"order"`
	Preview bool   `json:"preview"`

	// Run.
	TraceID string `json:"traceId"`

	// Monitors: what they say now, or what they said over time.
	History bool `json:"history"`

	// Values.
	Field string `json:"field"`

	window   backend.TimeRange
	interval time.Duration
}

// QueryData answers each query of a panel or an alert rule.
func (d *Datasource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	out := backend.NewQueryDataResponse()
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, atOnce)
	for _, q := range req.Queries {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			answer := d.answer(ctx, q)
			mu.Lock()
			defer mu.Unlock()
			out.Responses[q.RefID] = answer
		})
	}
	wg.Wait()
	return out, nil
}

func (d *Datasource) answer(ctx context.Context, asked backend.DataQuery) backend.DataResponse {
	var q query
	if err := json.Unmarshal(asked.JSON, &q); err != nil {
		return failed(fmt.Errorf("the query is not one this plugin can read: %w", err))
	}
	q.window, q.interval = asked.TimeRange, asked.Interval
	if q.QueryType == "" {
		q.QueryType = asked.QueryType
	}
	if q.Project = strings.TrimSpace(q.Project); q.Project == "" {
		q.Project = d.client.project
	}

	var frames data.Frames
	var err error
	switch q.QueryType {
	case kindNumbers, "":
		frames, err = d.numbers(ctx, q)
	case kindRuns:
		frames, err = d.runs(ctx, q)
	case kindRun:
		frames, err = d.run(ctx, q)
	case kindMonitors:
		frames, err = d.monitors(ctx, q)
	case kindValues:
		frames, err = d.values(ctx, q)
	default:
		err = fmt.Errorf("%q is not a kind of query: use numbers, runs, run or monitors", q.QueryType)
	}
	if err != nil {
		return failed(err)
	}
	return backend.DataResponse{Frames: frames, Status: backend.StatusOK}
}

func at(t time.Time) *string { return mcpd.Ptr(t.UTC().Format(time.RFC3339Nano)) }
