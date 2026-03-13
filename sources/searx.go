package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// DefaultSearXURL is a public SearXNG instance that may allow JSON. Override with SEARX_URL.
const DefaultSearXURL = "https://search.bus-hit.me"

// fallbackSearXURLs are tried if the primary instance returns 403 (JSON disabled).
var fallbackSearXURLs = []string{"https://searx.be", "https://search.sapti.me"}

// SearXResult is one result from a SearX(NG) search.
type SearXResult struct {
	Title   string
	Link    string
	Snippet string
}

// SearXClient calls a SearX/SearXNG instance (no API key). Use a public instance or your own.
type SearXClient struct {
	BaseURL string
	Client  *http.Client
}

// NewSearXClient creates a client. baseURL should be the instance root (e.g. https://search.bus-hit.me).
func NewSearXClient(baseURL string) *SearXClient {
	baseURL = strings.TrimSuffix(baseURL, "/")
	if baseURL == "" {
		baseURL = DefaultSearXURL
	}
	return &SearXClient{BaseURL: baseURL, Client: http.DefaultClient}
}

// searxResponse matches the JSON format of SearXNG /search?format=json.
type searxResponse struct {
	Results []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Content string `json:"content"`
	} `json:"results"`
}

// Search runs a query and returns up to num results. No API key required.
// Tries the configured instance first; if 403 (JSON disabled), tries fallback instances.
func (c *SearXClient) Search(ctx context.Context, query string, num int) ([]SearXResult, error) {
	if num <= 0 {
		num = 10
	}
	urls := []string{c.BaseURL}
	if c.BaseURL == DefaultSearXURL {
		urls = append(urls, fallbackSearXURLs...)
	}
	var lastErr error
	for _, base := range urls {
		results, err := c.searchOne(ctx, base, query, num)
		if err == nil && len(results) > 0 {
			return results, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("searx: no results")
}

func (c *SearXClient) searchOne(ctx context.Context, baseURL, query string, num int) ([]SearXResult, error) {
	u := strings.TrimSuffix(baseURL, "/") + "/search?q=" + url.QueryEscape(query) + "&format=json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("searx: %s", resp.Status)
	}

	var out searxResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}

	results := make([]SearXResult, 0, len(out.Results))
	for i, r := range out.Results {
		if i >= num {
			break
		}
		results = append(results, SearXResult{
			Title:   r.Title,
			Link:    r.URL,
			Snippet: r.Content,
		})
	}
	return results, nil
}
