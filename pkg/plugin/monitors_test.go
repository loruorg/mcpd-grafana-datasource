package plugin

import (
	"testing"
)

func TestAlertsOfMonitors(t *testing.T) {
	s := daemon(t, map[string]string{
		"/v1/api/monitors": `[
		  {"monitor":{"id":"m1","name":"Errors","project":"default","watch":"error_rate","compare":"above","threshold":0.2,"enabled":true},
		   "condition":"nominal","groups":[]},
		  {"monitor":{"id":"m2","name":"Cost","project":"default","watch":"cost","compare":"above","threshold":5,"enabled":true},
		   "condition":"tripped","tripped_at":"2026-12-30T10:03:00Z","groups":[],
		   "last":{"monitor_id":"m2","at":"2026-12-30T10:04:00Z","value":7.5,"samples":12,"condition":"tripped","detail":"d"}},
		  {"monitor":{"id":"m3","name":"Slow","project":"default","watch":"latency_p95","compare":"above","threshold":900,"enabled":true},
		   "condition":"tripped","tripped_at":"2026-12-30T10:02:00Z","groups":[
		     {"key":"gpt-4o","condition":"tripped","tripped_at":"2026-12-30T10:02:00Z"},{"key":"o3","condition":"nominal"}]}
		]`,
		"/v1/api/deliveries": `[
		  {"id":"4","project":"default","event":"run.failed","summary":"x","state":"delivered","created_at":"2026-12-30T10:03:30Z"},
		  {"id":"3","project":"default","event":"monitor.recovered","summary":"Errors recovered","state":"delivered","created_at":"2026-12-30T10:02:00Z"},
		  {"id":"2","project":"default","event":"monitor.tripped","summary":"Errors is alerting","state":"dead","created_at":"2026-12-30T10:01:00.2Z"},
		  {"id":"1","project":"default","event":"monitor.tripped","summary":"Errors is alerting","state":"delivered","created_at":"2026-12-30T10:01:00.1Z"},
		  {"id":"5","project":"default","event":"monitor.tripped","summary":"Slow for gpt-4o is alerting","state":"delivered","created_at":"2026-12-30T10:02:00.5Z"},
		  {"id":"0","project":"default","event":"monitor.tripped","summary":"Old is alerting","state":"delivered","created_at":"2026-12-29T10:01:00Z"}
		]`,
	})
	d := source(t, s.URL, `{}`, "")

	fired := ask(t, d, `{"queryType":"monitors","history":true}`)
	if fired.Error != nil {
		t.Fatal(fired.Error)
	}
	frame := fired.Frames[0]
	equal(t, "each alert once, with the one that told nobody", floats(column(t, frame, "title")), []any{"Errors", "Slow for gpt-4o", "Cost"})
	ends := column(t, frame, "timeEnd")
	if ends.NilAt(0) || !ends.NilAt(1) || !ends.NilAt(2) {
		t.Error("only the monitor that recovered has an end")
	}

	now := ask(t, d, `{"queryType":"monitors"}`)
	equal(t, "a row for each group", floats(column(t, now.Frames[0], "Group")), []any{"", "", "gpt-4o", "o3"})
	equal(t, "value", floats(column(t, now.Frames[0], "Value")), []any{nil, 7.5, nil, nil})
}
