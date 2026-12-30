package plugin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// asked is one request that the stub of mcpd got.
type asked struct {
	path, query, key string
	body             map[string]any
}

type stub struct {
	*httptest.Server
	mu   sync.Mutex
	seen []asked
}

// daemon is a stub that answers each path with a status and a body.
func daemon(t *testing.T, answers map[string]string) *stub {
	t.Helper()
	s := &stub{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := asked{path: r.URL.Path, query: r.URL.RawQuery, key: r.Header.Get("Authorization")}
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			if err := json.Unmarshal(raw, &got.body); err != nil {
				t.Errorf("the plugin sent a body that is not JSON: %v", err)
			}
		}
		s.mu.Lock()
		s.seen = append(s.seen, got)
		s.mu.Unlock()
		answer, ok := answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not_found","message":"no such trace"}`))
			return
		}
		status := http.StatusOK
		if code, body, found := strings.Cut(answer, " "); found && len(code) == 3 {
			status = map[string]int{"401": 401, "403": 403, "400": 400, "200": 200}[code]
			answer = body
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(s.Close)
	return s
}

func source(t *testing.T, url, jsonData, key string) *Datasource {
	t.Helper()
	made, err := New(context.Background(), backend.DataSourceInstanceSettings{
		UID: "uid-1", Name: "mcpd", URL: url, JSONData: []byte(jsonData),
		DecryptedSecureJSONData: map[string]string{"apiKey": key},
	})
	if err != nil {
		t.Fatal(err)
	}
	return made.(*Datasource)
}

var (
	from = time.Date(2026, 12, 30, 10, 0, 30, 0, time.UTC)
	to   = time.Date(2026, 12, 30, 10, 4, 30, 0, time.UTC)
)

func ask(t *testing.T, d *Datasource, query string) backend.DataResponse {
	t.Helper()
	out, err := d.QueryData(context.Background(), &backend.QueryDataRequest{Queries: []backend.DataQuery{{
		RefID: "A", JSON: []byte(query), Interval: time.Minute, TimeRange: backend.TimeRange{From: from, To: to},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return out.Responses["A"]
}

func column(t *testing.T, frame *data.Frame, name string) *data.Field {
	t.Helper()
	field, _ := frame.FieldByName(name)
	if field == nil {
		t.Fatalf("no field %q in the frame", name)
	}
	return field
}

func floats(field *data.Field) []any {
	out := make([]any, field.Len())
	for i := range out {
		if v, ok := field.ConcreteAt(i); ok {
			out[i] = v
		}
	}
	return out
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := asJSON(t, got), asJSON(t, want); g != w {
		t.Errorf("%s:\n got %s\nwant %s", what, g, w)
	}
}
