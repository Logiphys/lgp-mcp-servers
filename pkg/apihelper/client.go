package apihelper

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"time"
)

type ClientConfig struct {
	CheckRedirect func(req *http.Request, via []*http.Request) error
	BaseURL       string
	Timeout       time.Duration
	MaxRetries    int
	UserAgent     string
	Headers       map[string]string
}

type Client struct {
	http    *http.Client
	baseURL string
	retries int
	agent   string
	headers map[string]string
}

type requestHeadersKey struct{}

// WithRequestHeaders returns a context whose requests made through Client
// carry the given extra headers. Headers from ClientConfig.Headers (e.g.
// credentials) take precedence and cannot be overridden this way.
func WithRequestHeaders(ctx context.Context, headers map[string]string) context.Context {
	merged := make(map[string]string, len(headers))
	if prev, ok := ctx.Value(requestHeadersKey{}).(map[string]string); ok {
		for k, v := range prev {
			merged[k] = v
		}
	}
	for k, v := range headers {
		merged[k] = v
	}
	return context.WithValue(ctx, requestHeadersKey{}, merged)
}

func NewClient(cfg ClientConfig) *Client {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	retries := cfg.MaxRetries
	if retries == 0 {
		retries = 3
	}
	agent := cfg.UserAgent
	if agent == "" {
		agent = "lgp-mcp-servers/dev"
	}
	return &Client{
		http:    &http.Client{Timeout: timeout, CheckRedirect: cfg.CheckRedirect},
		baseURL: cfg.BaseURL,
		retries: retries,
		agent:   agent,
		headers: cfg.Headers,
	}
}

func (c *Client) Get(ctx context.Context, path string, params map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	if params != nil {
		q := req.URL.Query()
		for k, v := range params {
			q.Set(k, v)
		}
		req.URL.RawQuery = q.Encode()
	}
	return c.do(req)
}

func (c *Client) Post(ctx context.Context, path string, body any) ([]byte, error) {
	return c.doWithBody(ctx, http.MethodPost, path, body)
}

// PostOnce disables retries for a non-idempotent create.
func (c *Client) PostOnce(ctx context.Context, path string, body any) ([]byte, error) {
	once := *c
	once.retries = 0
	return once.Post(ctx, path, body)
}

func (c *Client) Patch(ctx context.Context, path string, body any) ([]byte, error) {
	return c.doWithBody(ctx, http.MethodPatch, path, body)
}

// PatchEmptyOnce sends a bodyless action without replaying it on transient failures.
func (c *Client) PatchEmptyOnce(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	// A 307 or 308 would otherwise forward the action and API key.
	transport := *c.http
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	once := *c
	once.http = &transport
	once.retries = 0
	return once.do(req)
}

func (c *Client) Delete(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	_, err = c.do(req)
	return err
}

func (c *Client) doWithBody(ctx context.Context, method, path string, body any) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshaling body: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req)
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	req.Header.Set("User-Agent", c.agent)
	if extra, ok := req.Context().Value(requestHeadersKey{}).(map[string]string); ok {
		for k, v := range extra {
			req.Header.Set(k, v)
		}
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	// Save body for retries
	var bodyBytes []byte
	if req.Body != nil {
		bodyBytes, _ = io.ReadAll(req.Body) //nolint:errcheck
		req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(math.Pow(2, float64(attempt-1))) * 100 * time.Millisecond
			jitter := time.Duration(rand.IntN(int(backoff/2 + 1)))
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case <-time.After(backoff + jitter):
			}
			// Reset body for retry
			if bodyBytes != nil {
				req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			}
		}

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("request failed: %w", err)
			if req.Context().Err() != nil {
				return nil, lastErr
			}
			continue
		}

		body, _ := io.ReadAll(resp.Body) //nolint:errcheck
		_ = resp.Body.Close()            //nolint:errcheck

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return body, nil
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
			continue
		}

		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}
