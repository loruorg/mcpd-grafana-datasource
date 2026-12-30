package plugin

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

const (
	healthy = `{"status":"ok","version":"0.2.0","spec_version":"1.0.0","uptime_seconds":5}`
	twoRuns = `{"from":"2026-12-29T10:00:00Z","to":"2026-12-30T10:00:00Z","groups":[{"values":{"count":2}}],"truncated":false}`
	noRuns  = `{"from":"2026-12-29T10:00:00Z","to":"2026-12-30T10:00:00Z","groups":[{"values":{"count":0}}],"truncated":false}`
)

func TestSaveAndTest(t *testing.T) {
	for _, c := range []struct {
		name    string
		answers map[string]string
		key     string
		ok      bool
		want    string
	}{
		{"good", map[string]string{"/healthz": healthy, analyticsPath: twoRuns, "/v1/api/projects": `["shop"]`}, "k", true,
			"Connected to mcpd 0.2.0. Project shop has 2 runs in the last 24 hours."},
		{"quiet project", map[string]string{"/healthz": healthy, analyticsPath: noRuns, "/v1/api/projects": `["shop"]`}, "k", true,
			"has 0 runs"},
		{"no key", map[string]string{"/healthz": healthy, analyticsPath: `401 {"error":"unauthorized","message":"m"}`}, "", false,
			"mcpd wants a key"},
		{"wrong key", map[string]string{"/healthz": healthy, analyticsPath: `401 {"error":"unauthorized","message":"m"}`}, "k", false,
			"does not know this key"},
		{"key of another project", map[string]string{"/healthz": healthy, analyticsPath: `403 {"error":"forbidden","message":"that key does not reach the project \"shop\""}`}, "k", false,
			"does not reach the project"},
		{"wrong project", map[string]string{"/healthz": healthy, analyticsPath: noRuns, "/v1/api/projects": `["default","shop-eu"]`}, "k", false,
			`the project "shop" holds no data. Projects with data: default, shop-eu.`},
		{"another server", map[string]string{"/healthz": `200 <html></html>`}, "", false, "not like mcpd"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := daemon(t, c.answers)
			got, err := source(t, s.URL, `{"project":"shop"}`, c.key).CheckHealth(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if (got.Status == backend.HealthStatusOk) != c.ok || !strings.Contains(got.Message, c.want) {
				t.Errorf("got %s: %s", got.Status, got.Message)
			}
		})
	}
}

func TestADeadDaemon(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := source(t, url, `{}`, "secret-key").CheckHealth(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"No answer from mcpd at " + url, "refused", "localhost is that container"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("%q is not in: %s", want, got.Message)
		}
	}
	if strings.Contains(got.Message, "secret-key") {
		t.Error("the message holds the key")
	}
}

func TestSettings(t *testing.T) {
	read := func(url, json string) settings {
		s, err := readSettings(backend.DataSourceInstanceSettings{URL: url, JSONData: []byte(json)})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	equal(t, "defaults", []string{read("", "").endpoint, read("", "").project}, []string{defaultEndpoint, defaultProject})
	equal(t, "the interface of hosted mcpd", read("https://api.mcpd.sh/", "").app, "https://mcpd.sh/app")
	equal(t, "own interface", read("http://mcpd:4317", `{"appUrl":"https://m.example.com/"}`).app, "https://m.example.com/app")
	equal(t, "own interface, copied from the browser", read("", `{"appUrl":"https://m.example.com/app"}`).app, "https://m.example.com/app")
	for _, wrong := range []string{"mcpd:4317", "ftp://mcpd", "http://"} {
		if _, err := readSettings(backend.DataSourceInstanceSettings{URL: wrong}); err == nil {
			t.Errorf("%q is not an address", wrong)
		}
	}
}
