package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// maxAnswer bounds one answer of mcpd. A run with long prompts takes some
// megabytes, and nothing a panel can show takes more than this.
const maxAnswer = 64 << 20

// client reads the query API of one mcpd. The SDK of mcpd gives the types. Its
// own client is made to record, so it retries, queues and reads its settings
// from the environment, which a server with many data sources must not do.
type client struct {
	http *http.Client
	settings
}

// apiError is a refusal or a failure, in words for the person who reads the panel.
type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string { return e.message }

func (c *client) get(ctx context.Context, path string, query url.Values, out any) error {
	return c.do(ctx, http.MethodGet, path, query, nil, out)
}

func (c *client) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("the query cannot be written as JSON: %w", err)
	}
	return c.do(ctx, http.MethodPost, path, nil, body, out)
}

func (c *client) do(ctx context.Context, method, path string, query url.Values, body []byte, out any) error {
	target := c.endpoint + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("the request to mcpd cannot be made: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return c.unreachable(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return c.unreachable(ctx, err)
	}
	if len(data) > maxAnswer {
		return &apiError{status: http.StatusBadGateway, message: "The answer of mcpd is over 64 MB. Choose a shorter time range or a lower limit."}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return c.refused(resp.StatusCode, data)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return c.notMcpd(resp.StatusCode)
	}
	return nil
}

func (c *client) unreachable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	reason := "the connection failed"
	var dns *net.DNSError
	var timeout net.Error
	switch {
	case errors.As(err, &dns):
		reason = "the host name is not known"
	case errors.As(err, &timeout) && timeout.Timeout():
		reason = "it took too long"
	case strings.Contains(err.Error(), "connection refused"):
		reason = "the connection was refused"
	case strings.Contains(err.Error(), "certificate"):
		reason = "its TLS certificate is not trusted"
	}
	message := fmt.Sprintf("No answer from mcpd at %s: %s. Check that mcpd runs and that the Grafana server can reach this address.", c.endpoint, reason)
	if at, parsed := url.Parse(c.endpoint); parsed == nil && isLoopback(at.Hostname()) {
		message += " When Grafana runs in a container, localhost is that container."
	}
	return &apiError{status: http.StatusBadGateway, message: message}
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func (c *client) notMcpd(status int) error {
	message := fmt.Sprintf("The server at %s answers, but not like mcpd (HTTP %d). Check the URL.", c.endpoint, status)
	if at, err := url.Parse(c.endpoint); err == nil && (at.Host == "mcpd.sh" || at.Host == "www.mcpd.sh") {
		message = "This is the website of mcpd. The URL of hosted mcpd is https://" + hostedAPI + "."
	}
	return &apiError{status: http.StatusBadGateway, message: message}
}

func (c *client) refused(status int, body []byte) error {
	var said struct {
		Code    string `json:"error"`
		Message string `json:"message"`
		Field   string `json:"field"`
	}
	if err := json.Unmarshal(body, &said); err != nil || said.Message == "" {
		return c.notMcpd(status)
	}
	message := said.Message
	switch status {
	case http.StatusUnauthorized:
		if c.key == "" {
			message = "mcpd wants a key. Put one with the read scope in the settings of this data source."
		} else {
			message = "mcpd does not know this key. Put a valid one with the read scope in the settings of this data source."
		}
	case http.StatusForbidden:
		message = "mcpd refused the key: " + said.Message + ". The data source needs a key with the read scope for its project."
	case http.StatusBadRequest:
		message = "mcpd cannot run this query: " + said.Message
		if said.Field != "" && !strings.Contains(said.Message, said.Field) {
			message += " (" + said.Field + ")"
		}
	}
	return &apiError{status: status, message: message}
}

// failed turns an error into the answer of one query. Every failure of mcpd is
// a downstream one, so Grafana does not count it against the plugin.
func failed(err error) backend.DataResponse {
	var said *apiError
	if errors.As(err, &said) {
		return backend.DataResponse{
			Error:       err,
			Status:      backend.Status(said.status),
			ErrorSource: backend.ErrorSourceDownstream,
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return backend.DataResponse{Error: err, Status: backend.StatusTimeout, ErrorSource: backend.ErrorSourceDownstream}
	}
	return backend.DataResponse{Error: err, Status: backend.StatusBadRequest, ErrorSource: backend.ErrorSourceDownstream}
}
