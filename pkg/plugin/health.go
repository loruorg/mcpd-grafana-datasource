package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	mcpd "github.com/loruorg/mcpd/sdks/go"
)

// CheckHealth answers "Save & test". It asks in the order in which things go
// wrong: the address, the key, then the project.
func (d *Datasource) CheckHealth(ctx context.Context, _ *backend.CheckHealthRequest) (*backend.CheckHealthResult, error) {
	message, err := d.check(ctx)
	if err != nil {
		return &backend.CheckHealthResult{Status: backend.HealthStatusError, Message: err.Error()}, nil
	}
	return &backend.CheckHealthResult{Status: backend.HealthStatusOk, Message: message}, nil
}

func (d *Datasource) check(ctx context.Context) (string, error) {
	var health mcpd.HealthStatus
	if err := d.client.get(ctx, "/healthz", nil, &health); err != nil {
		return "", err
	}
	if health.Version == "" || health.SpecVersion == "" {
		return "", d.client.notMcpd(http.StatusOK)
	}

	project := d.client.project
	var found mcpd.AnalyticsResult
	err := d.client.post(ctx, "/v1/api/analytics/query", mcpd.AnalyticsQuery{
		Project:  &project,
		Source:   mcpd.QuerySourceTraces,
		From:     mcpd.Ptr("-24h"),
		Measures: []mcpd.Measure{{Agg: mcpd.AggregateFnCount}},
	}, &found)
	var said *apiError
	if errors.As(err, &said) && said.status == http.StatusNotFound {
		return "", fmt.Errorf("this is mcpd %s, and the data source needs 0.2.0 or later", health.Version)
	}
	if err != nil {
		return "", err
	}
	var answer struct {
		Count int64 `json:"count"`
	}
	if len(found.Groups) > 0 {
		if err := json.Unmarshal(found.Groups[0].Values, &answer); err != nil {
			return "", d.client.notMcpd(http.StatusOK)
		}
	}

	// mcpd has no list of projects to compare with: one exists as soon as data
	// names it. So a name with a typo in it is a project without data.
	var known []string
	if err := d.client.get(ctx, "/v1/api/projects", nil, &known); err != nil {
		return "", err
	}
	if answer.Count == 0 && project != everything {
		for _, one := range strings.Split(project, ",") {
			if one = strings.TrimSpace(one); !slices.Contains(known, one) {
				return "", fmt.Errorf("mcpd %s answers, but the project %q holds no data. %s", health.Version, one, suggest(known))
			}
		}
	}
	runs := "runs"
	if answer.Count == 1 {
		runs = "run"
	}
	return fmt.Sprintf("Connected to mcpd %s. Project %s has %d %s in the last 24 hours.", health.Version, project, answer.Count, runs), nil
}

func suggest(known []string) string {
	const shown = 10
	if len(known) == 0 {
		return "This key sees no project with data. Send a run first."
	}
	names := strings.Join(known[:min(shown, len(known))], ", ")
	if len(known) > shown {
		names += " and more"
	}
	return "Projects with data: " + names + "."
}
