// Package akvorado is a read-only client for the HTTP API of the Akvorado
// console.
package akvorado

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	apiPath          = "api/v0/console"
	maxResponseBytes = 16 << 20
	// Documentation and error messages reach the model, so they are kept short.
	maxDocumentBytes = 64 << 10
	maxMessageBytes  = 1 << 10
	maxLoggedBytes   = 4 << 10
	documentType     = "text/markdown"
	defaultTimeout   = 60 * time.Second
	userAgent        = "akvorado-mcp"
	// MaxConcurrentRequests bounds the load put on the console and its
	// database, however many calls arrive at once.
	MaxConcurrentRequests = 8
)

// Options configures a Client.
type Options struct {
	// BaseURL is the address of the console, with its path prefix if any.
	BaseURL string
	// Headers are added to every request, for authentication.
	Headers http.Header
	// Timeout bounds one request. Zero selects a default.
	Timeout time.Duration
}

// Client queries one Akvorado console.
type Client struct {
	base    *url.URL
	headers http.Header
	http    *http.Client
	// slots holds one entry per request in flight.
	slots chan struct{}
}

// New returns a client for the console described by the options.
func New(options Options) (*Client, error) {
	base, err := url.Parse(options.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Akvorado URL: %w", err)
	}
	if (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, errors.New("invalid Akvorado URL: want http(s)://host[:port][/prefix]")
	}
	if base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("invalid Akvorado URL: credentials, query and fragment are not allowed")
	}
	if base.Scheme == "http" && len(options.Headers) > 0 {
		slog.Warn("authentication headers are sent in cleartext: use https unless the network is trusted")
	}
	timeout := options.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	return &Client{
		base:    base.JoinPath(apiPath),
		headers: options.Headers.Clone(),
		slots:   make(chan struct{}, MaxConcurrentRequests),
		http: &http.Client{
			Timeout: timeout,
			// A redirect means a login page sits in front of the console.
			// Following it would also forward the authentication headers.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Configuration returns the version and the available dimensions.
func (c *Client) Configuration(ctx context.Context) (Configuration, error) {
	var out Configuration
	err := c.do(ctx, http.MethodGet, "configuration", nil, &out)
	return out, err
}

// Exporters returns the names of the devices sending flows.
func (c *Client) Exporters(ctx context.Context) ([]string, error) {
	var out struct {
		Exporters []string `json:"exporters"`
	}
	err := c.do(ctx, http.MethodGet, "widget/exporters", nil, &out)
	return out.Exporters, err
}

// Line returns time series for the top dimension combinations.
func (c *Client) Line(ctx context.Context, query LineQuery) (Line, error) {
	var out Line
	if err := c.do(ctx, http.MethodPost, "graph/line", query, &out); err != nil {
		return Line{}, err
	}
	if !out.consistent() {
		return Line{}, errors.New("akvorado graph/line: inconsistent result")
	}
	return out, nil
}

// Reverse returns the dimensions and the filter for the opposite direction.
func (c *Client) Reverse(ctx context.Context, dimensions []string, filter string) (Reversed, error) {
	var out Reversed
	input := Reversed{Dimensions: dimensions, Filter: filter}
	err := c.do(ctx, http.MethodPost, "graph/reverse", input, &out)
	return out, err
}

// Document returns a page of the documentation shipped with the console, as
// Markdown.
func (c *Client) Document(ctx context.Context, name string) (string, error) {
	endpoint := "docs/" + url.PathEscape(name)
	release, err := c.acquire(ctx, endpoint)
	if err != nil {
		return "", err
	}
	defer release()
	body, contentType, err := c.fetch(ctx, http.MethodGet, endpoint, documentType, nil)
	if err != nil {
		return "", err
	}
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != documentType {
		slog.Warn("akvorado documentation has the wrong type", "endpoint", endpoint, "contentType", contentType)
		return "", fmt.Errorf("akvorado %s: got something other than Markdown (is the URL right?)", endpoint)
	}
	if len(body) > maxDocumentBytes {
		return "", fmt.Errorf("akvorado %s: document is larger than %d bytes", endpoint, maxDocumentBytes)
	}
	return string(body), nil
}

// ValidateFilter checks the syntax of a filter expression.
func (c *Client) ValidateFilter(ctx context.Context, filter string) (FilterValidation, error) {
	var out FilterValidation
	input := map[string]string{"filter": filter}
	err := c.do(ctx, http.MethodPost, "filter/validate", input, &out)
	return out, err
}

// CompleteFilter proposes columns, operators or values for a filter.
func (c *Client) CompleteFilter(ctx context.Context, query CompleteQuery) ([]Completion, error) {
	var out struct {
		Completions []Completion `json:"completions"`
	}
	err := c.do(ctx, http.MethodPost, "filter/complete", query, &out)
	return out.Completions, err
}

// acquire waits for one of the request slots. The caller holds it until it is
// done with the answer, so that answers being decoded count towards the limit.
func (c *Client) acquire(ctx context.Context, endpoint string) (release func(), err error) {
	select {
	case c.slots <- struct{}{}:
		return func() { <-c.slots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("akvorado %s: gave up waiting for earlier queries: %w", endpoint, ctx.Err())
	}
}

func (c *Client) do(ctx context.Context, method, endpoint string, input, output any) error {
	release, err := c.acquire(ctx, endpoint)
	if err != nil {
		return err
	}
	defer release()
	body, _, err := c.fetch(ctx, method, endpoint, "application/json", input)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, output); err != nil {
		return fmt.Errorf("akvorado %s: invalid JSON in response (is the URL right?): %w", endpoint, err)
	}
	return nil
}

// fetch sends one request and returns the body of a successful answer with its
// content type.
func (c *Client) fetch(ctx context.Context, method, endpoint, accept string, input any) ([]byte, string, error) {
	req, err := c.newRequest(ctx, method, endpoint, input)
	if err != nil {
		return nil, "", fmt.Errorf("akvorado %s: %w", endpoint, err)
	}
	req.Header.Set("Accept", accept)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", unreachable(endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, "", unreachable(endpoint, err)
	}
	if len(body) > maxResponseBytes {
		return nil, "", fmt.Errorf("akvorado %s: response too large, narrow the query", endpoint)
	}
	if err := checkStatus(endpoint, resp.StatusCode, body); err != nil {
		return nil, "", fmt.Errorf("akvorado %s: %w", endpoint, err)
	}
	return body, resp.Header.Get("Content-Type"), nil
}

// unreachable describes a transport failure. The error of the HTTP client
// names addresses of the console, so it goes to the log only.
func unreachable(endpoint string, err error) error {
	slog.Warn("akvorado request failed", "endpoint", endpoint, "error", err)
	var timeout interface{ Timeout() bool }
	switch {
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("akvorado %s: %w", endpoint, context.Canceled)
	case errors.As(err, &timeout) && timeout.Timeout():
		return fmt.Errorf("akvorado %s: timed out, try a shorter range or fewer dimensions", endpoint)
	}
	return fmt.Errorf("akvorado %s: cannot reach Akvorado (see the log of this server)", endpoint)
}

func (c *Client) newRequest(ctx context.Context, method, endpoint string, input any) (*http.Request, error) {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.JoinPath(endpoint).String(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	for name, values := range c.headers {
		req.Header[name] = values
	}
	// Go takes the host from the request, not from its headers.
	if host := c.headers.Get("Host"); host != "" {
		req.Host = host
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// checkStatus turns a failed answer into an error. Only the reason for refusing
// a query is passed on; anything else the backend says goes to the log.
func checkStatus(endpoint string, status int, body []byte) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status >= 300 && status < 400:
		return fmt.Errorf("unexpected redirect (HTTP %d): a login page is probably in front of the console", status)
	}
	var apiError struct {
		Message string `json:"message"`
	}
	explained := status == http.StatusBadRequest && json.Unmarshal(body, &apiError) == nil && apiError.Message != ""
	if explained && len(apiError.Message) <= maxMessageBytes {
		return fmt.Errorf("HTTP %d: %s", status, apiError.Message)
	}
	slog.Warn("akvorado answered with an error", "endpoint", endpoint, "status", status,
		"body", cut(string(body), maxLoggedBytes))
	if explained {
		return fmt.Errorf("HTTP %d: %s", status, cut(apiError.Message, maxMessageBytes))
	}
	return fmt.Errorf("HTTP %d %s (see the log of this server)", status, http.StatusText(status))
}

// cut shortens a text to a number of bytes without splitting a character.
func cut(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "") + "…"
}
