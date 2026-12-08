package meilisearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxResponseBytes = 2 << 20
	defaultTimeout   = 10 * time.Second
)

// Client calls Meilisearch REST API over stdlib net/http.
type Client struct {
	HostURL    string
	APIKey     string
	HTTPClient *http.Client
}

func NewClient(cfg Config) *Client {
	return &Client{
		HostURL:    strings.TrimRight(strings.TrimSpace(cfg.HostURL), "/"),
		APIKey:     strings.TrimSpace(cfg.APIKey),
		HTTPClient: &http.Client{Timeout: defaultTimeout},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: defaultTimeout}
}

type SearchParams struct {
	Query  string `json:"q"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Filter string `json:"filter,omitempty"`
}

func (c *Client) UpsertDocuments(ctx context.Context, index string, docs []map[string]any) error {
	if len(docs) == 0 {
		return nil
	}
	path := "/indexes/" + url.PathEscape(index) + "/documents"
	return c.doJSON(ctx, http.MethodPost, path, docs, nil)
}

func (c *Client) DeleteDocument(ctx context.Context, index, id string) error {
	path := "/indexes/" + url.PathEscape(index) + "/documents/" + url.PathEscape(strings.TrimSpace(id))
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

func (c *Client) Search(ctx context.Context, index string, params SearchParams) (json.RawMessage, error) {
	path := "/indexes/" + url.PathEscape(index) + "/search"
	var raw json.RawMessage
	if err := c.doJSON(ctx, http.MethodPost, path, params, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func (c *Client) Health(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodGet, "/health", nil, nil)
}

func (c *Client) doJSON(ctx context.Context, method, path string, payload any, dest any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("meilisearch: marshal request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.HostURL, "/")+path, body)
	if err != nil {
		return fmt.Errorf("meilisearch: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("meilisearch: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("meilisearch: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("meilisearch api (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if dest != nil {
		if err := json.Unmarshal(raw, dest); err != nil {
			return fmt.Errorf("meilisearch: decode response: %w", err)
		}
	}
	return nil
}
