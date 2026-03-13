package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

const redHatSearchBase = "https://access.redhat.com/hydra/rest/search/kcs"

// RedHatDoc is a single document from the Red Hat KCS/search API.
type RedHatDoc struct {
	ID                string   `json:"id"`
	ViewURI           string   `json:"view_uri"`
	AllTitle          string   `json:"allTitle"`
	PublishedTitle    string   `json:"publishedTitle"`
	PublishedAbstract string   `json:"publishedAbstract"`
	Abstract          string   `json:"abstract"`
	Snippet           string   `json:"snippet"`
	DocumentKind      string   `json:"documentKind"`
	StandardProduct   []string `json:"standard_product"`
}

// RedHatSearchResponse is the API response.
type RedHatSearchResponse struct {
	Response struct {
		Docs  []RedHatDoc `json:"docs"`
		Start int        `json:"start"`
		Rows  int        `json:"rows"`
	} `json:"response"`
}

// RedHatClient fetches documents from the Red Hat search API.
type RedHatClient struct {
	BaseURL string
	Client  *http.Client
}

// NewRedHatClient creates a Red Hat API client.
func NewRedHatClient() *RedHatClient {
	return &RedHatClient{
		BaseURL: redHatSearchBase,
		Client:  http.DefaultClient,
	}
}

// Search runs a search and returns documents (KCS, solutions, etc.).
func (r *RedHatClient) Search(ctx context.Context, query string, rows int) ([]RedHatDoc, error) {
	if rows <= 0 {
		rows = 10
	}
	u, err := url.Parse(r.BaseURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("rows", fmt.Sprintf("%d", rows))
	q.Set("start", "0")
	q.Set("fl", "id,view_uri,allTitle,publishedTitle,publishedAbstract,abstract,snippet,documentKind,standard_product")
	q.Add("fq", "language:(en)")
	q.Add("fq", "-documentKind:(PortalProduct OR ContainerVendor OR Packages)")
	q.Add("fq", "-id:Other")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("redhat search: %s", resp.Status)
	}
	var out RedHatSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Response.Docs, nil
}

// DocToContent returns a single text block for embedding (title + abstract).
func (r *RedHatDoc) DocToContent() string {
	title := r.PublishedTitle
	if title == "" {
		title = r.AllTitle
	}
	body := r.PublishedAbstract
	if body == "" {
		body = r.Abstract
	}
	if r.Snippet != "" {
		body = r.Snippet + " " + body
	}
	return title + "\n" + body
}
