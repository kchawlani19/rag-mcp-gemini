package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// GoogleSearchResult is one result from the Custom Search JSON API.
type GoogleSearchResult struct {
	Title   string `json:"title"`
	Link    string `json:"link"`
	Snippet string `json:"snippet"`
}

// GoogleSearchClient calls the Google Custom Search JSON API.
type GoogleSearchClient struct {
	APIKey string
	Cx     string // Custom Search Engine ID
	Client *http.Client
}

// NewGoogleSearchClient creates a client. API key and Cx are from Google Cloud (Custom Search API) and programmablesearchengine.google.com.
func NewGoogleSearchClient(apiKey, cx string) *GoogleSearchClient {
	return &GoogleSearchClient{
		APIKey: apiKey,
		Cx:     cx,
		Client: http.DefaultClient,
	}
}

// cseResponse matches the Custom Search JSON API response.
type cseResponse struct {
	Items []struct {
		Title   string `json:"title"`
		Link    string `json:"link"`
		Snippet string `json:"snippet"`
	} `json:"items"`
}

// Search runs a query and returns up to num results (title, link, snippet).
func (c *GoogleSearchClient) Search(ctx context.Context, query string, num int) ([]GoogleSearchResult, error) {
	if c.APIKey == "" || c.Cx == "" {
		return nil, fmt.Errorf("google custom search: API key and Cx (search engine ID) required")
	}
	if num <= 0 {
		num = 10
	}
	if num > 10 {
		num = 10 // API max per request
	}

	u := "https://www.googleapis.com/customsearch/v1?key=" + url.QueryEscape(c.APIKey) +
		"&cx=" + url.QueryEscape(c.Cx) +
		"&q=" + url.QueryEscape(query) +
		"&num=" + fmt.Sprintf("%d", num)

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
		return nil, fmt.Errorf("custom search API: %s", resp.Status)
	}

	var out cseResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}

	results := make([]GoogleSearchResult, 0, len(out.Items))
	for _, it := range out.Items {
		results = append(results, GoogleSearchResult{
			Title:   it.Title,
			Link:    it.Link,
			Snippet: it.Snippet,
		})
	}
	return results, nil
}
