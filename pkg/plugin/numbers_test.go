package plugin

import (
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

const analyticsPath = "/v1/api/analytics/query"

const costByModel = `{
  "from": "2026-12-30T10:00:30Z", "to": "2026-12-30T10:04:30Z", "bucket_seconds": 60, "truncated": true,
  "groups": [
    {"group": {"model": "gpt-4o"}, "values": {"Cost": 0.3, "p95_duration_ms": 900}},
    {"group": {"model": null}, "values": {"Cost": 0, "p95_duration_ms": null}}
  ],
  "series": [
    {"timestamp": "2026-12-30T10:00:00Z", "group": {"model": "gpt-4o"}, "values": {"Cost": 0.1, "p95_duration_ms": 500}},
    {"timestamp": "2026-12-30T10:03:00Z", "group": {"model": "gpt-4o"}, "values": {"Cost": 0.2, "p95_duration_ms": 900}}
  ]
}`

func TestSeriesHasAPointForEachBucket(t *testing.T) {
	s := daemon(t, map[string]string{analyticsPath: costByModel})
	got := ask(t, source(t, s.URL, `{"project":"shop"}`, "k1"), `{
	  "queryType": "numbers", "source": "spans", "groupBy": ["model"], "legend": "{{model}}: {{measure}}",
	  "measures": [{"agg": "sum", "field": "cost", "label": "Cost"}, {"agg": "p95", "field": "duration_ms"}]
	}`)
	if got.Error != nil {
		t.Fatal(got.Error)
	}
	if len(got.Frames) != 4 {
		t.Fatalf("two groups with two measures are 4 frames, got %d", len(got.Frames))
	}
	cost, p95 := got.Frames[0], got.Frames[1]
	equal(t, "times", column(t, cost, "Time").Len(), 5)
	equal(t, "a sum fills a gap with zero", floats(cost.Fields[1]), []any{0.1, 0.0, 0.0, 0.2, 0.0})
	equal(t, "a quantile leaves a gap", floats(p95.Fields[1]), []any{500.0, nil, nil, 900.0, nil})
	equal(t, "labels", cost.Fields[1].Labels, data.Labels{"model": "gpt-4o", "measure": "Cost"})
	equal(t, "unit", []string{cost.Fields[1].Config.Unit, p95.Fields[1].Config.Unit}, []string{"currencyUSD", "ms"})
	equal(t, "legend", cost.Fields[1].Config.DisplayNameFromDS, "gpt-4o: Cost")
	equal(t, "a group without a value", got.Frames[2].Fields[1].Labels["model"], none)
	if len(cost.Meta.Notices) != 1 {
		t.Error("a list of groups that is cut must say so")
	}

	sent := s.seen[0]
	equal(t, "key", sent.key, "Bearer k1")
	equal(t, "project", sent.body["project"], "shop")
	equal(t, "bucket", sent.body["bucket"], "60s")
	equal(t, "steps without a model are left out", sent.body["filter"],
		map[string]any{"field": "model", "op": "exists", "value": true})
}

func TestTotalsAreNumbersForAlertRules(t *testing.T) {
	s := daemon(t, map[string]string{analyticsPath: costByModel})
	got := ask(t, source(t, s.URL, `{}`, ""), `{
	  "queryType": "numbers", "source": "spans", "groupBy": ["model"], "format": "totals",
	  "measures": [{"agg": "sum", "field": "cost", "label": "Cost"}]
	}`)
	if got.Error != nil {
		t.Fatal(got.Error)
	}
	frame := got.Frames[0]
	equal(t, "type", frame.Meta.Type, data.FrameTypeNumericLong)
	equal(t, "groups", floats(column(t, frame, "model")), []any{"gpt-4o", none})
	equal(t, "cost", floats(column(t, frame, "Cost")), []any{0.3, 0.0})
	if _, bucket := s.seen[0].body["bucket"]; bucket {
		t.Error("totals ask for no series")
	}
	equal(t, "no key, no header", s.seen[0].key, "")
	equal(t, "project", s.seen[0].body["project"], "default")
}

func TestNoGroupsIsNoDataAndNotAnError(t *testing.T) {
	s := daemon(t, map[string]string{analyticsPath: `{"from":"2026-12-30T10:00:30Z","to":"2026-12-30T10:04:30Z","bucket_seconds":60,"groups":[],"series":[],"truncated":false}`})
	got := ask(t, source(t, s.URL, `{}`, ""), `{"measures":[{"agg":"count"}],"groupBy":["release"]}`)
	if got.Error != nil || len(got.Frames) != 1 || len(got.Frames[0].Fields) != 0 {
		t.Errorf("want one empty frame, got %v and %v", got.Frames, got.Error)
	}
}

func TestTheIntervalStaysWithinWhatMcpdDraws(t *testing.T) {
	q := query{Bucket: "1s", GroupBy: []string{"model"}}
	q.window.From, q.window.To = from, from.AddDate(0, 0, 30)
	width, err := q.width(200)
	if err != nil {
		t.Fatal(err)
	}
	points := int64(30*86400)/width + 1
	if points*200 > maxPoints {
		t.Errorf("%d points for 200 groups is more than mcpd takes", points)
	}
	q.Bucket = "soon"
	if _, err := q.width(1); err == nil || !strings.Contains(err.Error(), "5m") {
		t.Errorf("a wrong interval must say how to write one: %v", err)
	}
}

func TestRecordedTextsAreNoGroupsWhenTheyAreHidden(t *testing.T) {
	s := daemon(t, map[string]string{analyticsPath: costByModel})
	hidden := `{"source":"spans","measures":[{"agg":"count"}],"groupBy":["attributes.gen_ai.prompt"],"format":"totals"}`
	if got := ask(t, source(t, s.URL, `{}`, ""), hidden); got.Error == nil || len(s.seen) != 0 {
		t.Errorf("a prompt left as a group: %v", got.Error)
	}
	if got := ask(t, source(t, s.URL, `{"showContent":true}`, ""), hidden); got.Error != nil {
		t.Error(got.Error)
	}
}

func TestValuesOfAField(t *testing.T) {
	s := daemon(t, map[string]string{analyticsPath: costByModel, "/v1/api/projects": `["default","shop"]`})
	d := source(t, s.URL, `{}`, "")
	models := ask(t, d, `{"queryType":"values","source":"spans","field":"model"}`)
	equal(t, "models", floats(models.Frames[0].Fields[0]), []any{"gpt-4o"})
	projects := ask(t, d, `{"queryType":"values","field":"project"}`)
	equal(t, "projects", floats(projects.Frames[0].Fields[0]), []any{"default", "shop"})
}
