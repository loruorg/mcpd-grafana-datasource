package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

const (
	defaultEndpoint = "http://localhost:4317"
	defaultProject  = "default"

	hostedAPI = "api.mcpd.sh"
	hostedApp = "https://mcpd.sh"
	// appPath is where a daemon and the hosted site serve the interface. The
	// root of both is a home page.
	appPath = "/app"
)

// settings is what an administrator filled in for one data source.
type settings struct {
	endpoint string
	project  string
	key      string
	// app is the address of the interface that people open. It differs from the
	// endpoint when Grafana reaches mcpd over a private network.
	app string
	// content lets prompts, answers, tool data and error texts out of the backend.
	content bool
	// uid names this data source in links from one query to another.
	uid  string
	name string
}

func readSettings(s backend.DataSourceInstanceSettings) (settings, error) {
	var stored struct {
		Project     string `json:"project"`
		AppURL      string `json:"appUrl"`
		ShowContent bool   `json:"showContent"`
	}
	if len(s.JSONData) > 0 {
		if err := json.Unmarshal(s.JSONData, &stored); err != nil {
			return settings{}, fmt.Errorf("the stored settings of this data source are not valid JSON, save them again: %w", err)
		}
	}
	endpoint, err := address(s.URL, defaultEndpoint)
	if err != nil {
		return settings{}, fmt.Errorf("the URL of mcpd is not usable: %w", err)
	}
	app := endpoint
	if at, err := url.Parse(endpoint); err == nil && at.Host == hostedAPI {
		app = hostedApp
	}
	if app, err = address(stored.AppURL, app); err != nil {
		return settings{}, fmt.Errorf("the address for links is not usable: %w", err)
	}
	if !strings.HasSuffix(app, appPath) {
		app += appPath
	}
	project := strings.TrimSpace(stored.Project)
	if project == "" {
		project = defaultProject
	}
	return settings{
		endpoint: endpoint,
		project:  project,
		key:      strings.TrimSpace(s.DecryptedSecureJSONData["apiKey"]),
		app:      app,
		content:  stored.ShowContent,
		uid:      s.UID,
		name:     s.Name,
	}, nil
}

func address(raw, fallback string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return fallback, nil
	}
	at, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("write it as http://host:4317 or https://host")
	}
	if (at.Scheme != "http" && at.Scheme != "https") || at.Host == "" {
		return "", fmt.Errorf("%q has no http:// or https:// and a host, such as http://localhost:4317", raw)
	}
	return raw, nil
}
