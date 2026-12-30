package plugin

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

const traceID = "7a41f0c2e5b8493da1c0f6d27e34b915"

const oneRun = `{
  "trace": {"trace_id": "` + traceID + `"},
  "spans": [
    {"trace_id": "` + traceID + `", "span_id": "aa", "name": "support_agent", "kind": "agent_run", "status": "error", "is_root": true,
     "start_time": "2026-12-30T10:00:00.5Z", "end_time": "2026-12-30T10:00:03.5Z", "duration_ns": 3000000000,
     "input": "Where is my order?", "output": {"answer": "On Friday"},
     "error": {"message": "customer 4417 not found", "kind": "LookupError"},
     "correlation": {"project": "shop", "service_name": "support", "environment": "production"}},
    {"trace_id": "` + traceID + `", "span_id": "bb", "parent_span_id": "aa", "name": "chat", "kind": "model_generation", "status": "ok",
     "start_time": "2026-12-30T10:00:01Z", "model": "gpt-4o", "provider": "openai",
     "usage": {"input_tokens": 1200, "output_tokens": 80, "input_details": {"cache_read": 1000}},
     "cost": {"currency": "USD", "total_cost": 0.0020999999999999998, "is_estimated": true},
     "links": [{"trace_id": "ff", "kind": "retry_of"}],
     "correlation": {"project": "shop"}}
  ],
  "logs": [{"span_id": "bb", "timestamp": "2026-12-30T10:00:02Z", "level": "warn", "message": "slow answer"}],
  "scores": [{"scorer_id": "faithfulness", "value": 0.25}, {"span_id": "bb", "scorer_id": "length", "value": 1}]
}`

func tagsOf(t *testing.T, frame *data.Frame, row int) map[string]any {
	t.Helper()
	var tags []tag
	if err := json.Unmarshal(column(t, frame, "tags").At(row).(json.RawMessage), &tags); err != nil {
		t.Fatal(err)
	}
	all := map[string]any{}
	for _, one := range tags {
		all[one.Key] = one.Value
	}
	return all
}

func TestARunIsATrace(t *testing.T) {
	s := daemon(t, map[string]string{"/v1/api/traces/" + traceID: oneRun})
	got := ask(t, source(t, s.URL, `{}`, ""), `{"queryType":"run","traceId":" `+strings.ToUpper(traceID)+` "}`)
	if got.Error != nil {
		t.Fatal(got.Error)
	}
	frame := got.Frames[0]
	equal(t, "view", frame.Meta.PreferredVisualization, data.VisTypeTrace)
	equal(t, "service", floats(column(t, frame, "serviceName")), []any{"support", "shop"})
	equal(t, "duration", floats(column(t, frame, "duration")), []any{3000.0, 0.0})
	equal(t, "status", floats(column(t, frame, "statusCode")), []any{2, 1})

	root, model := tagsOf(t, frame, 0), tagsOf(t, frame, 1)
	equal(t, "the score of the run", root["score.faithfulness"], 0.25)
	equal(t, "the score of a step", model["score.length"], 1)
	equal(t, "link", root["mcpd.url"], s.URL+"/app?project=shop&screen=runs&trace="+traceID)
	equal(t, "cached tokens", model["tokens.input.cached"], 1000)
	equal(t, "cost", model["cost.usd"], 0.0021)

	whole := asJSON(t, frame)
	for _, secret := range []string{"Where is my order", "On Friday", "4417", "slow answer"} {
		if strings.Contains(whole, secret) {
			t.Errorf("%q left the backend with texts off", secret)
		}
	}
	equal(t, "the kind of the error stays", column(t, frame, "statusMessage").At(0), "LookupError")
	equal(t, "logs are not even asked for", s.seen[0].query, "include=scores")
}

func TestTextsShowWhenTheyAreOn(t *testing.T) {
	s := daemon(t, map[string]string{"/v1/api/traces/" + traceID: oneRun})
	got := ask(t, source(t, s.URL, `{"showContent":true}`, ""), `{"queryType":"run","traceId":"`+traceID+`"}`)
	frame := got.Frames[0]
	root := tagsOf(t, frame, 0)
	equal(t, "input", root["input"], "Where is my order?")
	equal(t, "output", root["output"], `{"answer": "On Friday"}`)
	equal(t, "error", column(t, frame, "statusMessage").At(0), "customer 4417 not found")
	if logs := string(column(t, frame, "logs").At(1).(json.RawMessage)); !strings.Contains(logs, "slow answer") {
		t.Errorf("no log line on its step: %s", logs)
	}
}

func TestARunThatIsNotThere(t *testing.T) {
	s := daemon(t, nil)
	got := ask(t, source(t, s.URL, `{}`, ""), `{"queryType":"run","traceId":"`+traceID+`"}`)
	if got.Error == nil || !strings.Contains(got.Error.Error(), "no run with the trace ID "+traceID) {
		t.Errorf("got %v", got.Error)
	}
}

func TestTheTableOfRuns(t *testing.T) {
	s := daemon(t, map[string]string{"/v1/api/traces/query": `{"page":{"has_more":false},"traces":[
	  {"trace_id":"` + traceID + `","name":"support_agent","kind":"agent_run","status":"error","outcome":"failed",
	   "start_time":"2026-12-30T10:00:00Z","duration_ns":3180000000,"span_count":7,"error_count":1,"model_count":2,"tool_count":1,
	   "usage":{"input_tokens":2100},"cost":{"currency":"USD","total_cost":0.01,"is_estimated":true},
	   "input_preview":"Where is my order?","tags":["demo","support"],"correlation":{"project":"shop","release":"1.4.2"}}]}`})
	query := `{"queryType":"runs","sort":"cost","limit":900,"preview":true,"filters":[{"field":"outcome","op":"eq","values":["failed"]}]}`
	got := ask(t, source(t, s.URL, `{"appUrl":"https://mcpd.example.com/"}`, ""), query)
	if got.Error != nil {
		t.Fatal(got.Error)
	}
	frame := got.Frames[0]
	equal(t, "duration", floats(column(t, frame, "Duration")), []any{3180.0})
	equal(t, "output tokens nobody counted", floats(column(t, frame, "Output tokens")), []any{nil})
	link := column(t, frame, "Run").Config.Links[0].URL
	equal(t, "link", link, `https://mcpd.example.com/app?screen=runs&project=default&trace=${__data.fields["Trace ID"]:percentencode}`)
	if all := (settings{app: "a"}).runLink("shop,eu"); !strings.Contains(all, `project=${__data.fields["Project"]:percentencode}`) {
		t.Errorf("the link names one project for runs of several: %s", all)
	}
	equal(t, "trace link", column(t, frame, columnTrace).Config.Links[0].Internal.DatasourceUID, "uid-1")
	if strings.Contains(asJSON(t, frame), "Where is my order") || s.seen[0].body["preview"] != nil {
		t.Error("a question left with texts off")
	}
	equal(t, "limit", s.seen[0].body["limit"], maxRuns)
}
