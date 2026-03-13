package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// DuckDuckGoResult is one result from the DuckDuckGo Instant Answer API (no key).
type DuckDuckGoResult struct {
	Title   string
	Link    string
	Snippet string
}

// DuckDuckGoClient calls the DuckDuckGo Instant Answer API. No API key required.
type DuckDuckGoClient struct {
	Client *http.Client
}

// NewDuckDuckGoClient creates a client.
func NewDuckDuckGoClient() *DuckDuckGoClient {
	return &DuckDuckGoClient{Client: http.DefaultClient}
}

// ddgResponse matches the Instant Answer API response.
type ddgResponse struct {
	Results []struct {
		FirstURL string `json:"FirstURL"`
		Text     string `json:"Text"`
	} `json:"Results"`
	RelatedTopics []struct {
		FirstURL string `json:"FirstURL"`
		Text     string `json:"Text"`
	} `json:"RelatedTopics"`
}

// Search runs a query and returns up to num results. No API key required.
func (c *DuckDuckGoClient) Search(ctx context.Context, query string, num int) ([]DuckDuckGoResult, error) {
	if num <= 0 {
		num = 10
	}
	u := "https://api.duckduckgo.com/?q=" + url.QueryEscape(query) + "&format=json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("duckduckgo: %s", resp.Status)
	}

	var out ddgResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}

	var results []DuckDuckGoResult
	for i, r := range out.Results {
		if i >= num {
			break
		}
		title := r.Text
		if len(title) > 80 {
			title = title[:77] + "..."
		}
		results = append(results, DuckDuckGoResult{
			Title:   title,
			Link:    r.FirstURL,
			Snippet: r.Text,
		})
	}
	// If Results was empty, use RelatedTopics (often have FirstURL + Text)
	for _, rt := range out.RelatedTopics {
		if len(results) >= num {
			break
		}
		if rt.FirstURL == "" || rt.Text == "" {
			continue
		}
		results = append(results, DuckDuckGoResult{
			Title:   rt.Text,
			Link:    rt.FirstURL,
			Snippet: rt.Text,
		})
	}
	return results, nil
}
