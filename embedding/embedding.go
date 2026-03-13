package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// Client calls the Gemini embedding API (REST).
type Client struct {
	APIKey string
	Model  string
	Client *http.Client
}

// NewClient creates an embedding client.
func NewClient(apiKey, model string) *Client {
	if model == "" {
		model = "text-embedding-004"
	}
	return &Client{
		APIKey: apiKey,
		Model:  model,
		Client: http.DefaultClient,
	}
}

// embedRequest matches the Gemini REST API for embedContent.
type embedRequest struct {
	Content struct {
		Parts []struct {
			Text string `json:"text"`
		} `json:"parts"`
	} `json:"content"`
}

type embedResponse struct {
	Embedding struct {
		Values []float32 `json:"values"`
	} `json:"embedding"`
}

// Embed returns the embedding vector for the given text.
func (c *Client) Embed(ctx context.Context, text string) ([]float32, error) {
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:embedContent?key=%s", c.Model, c.APIKey)
	body := embedRequest{
		Content: struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		}{
			Parts: []struct {
				Text string `json:"text"`
			}{{Text: text}},
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("embedding API: 403 Forbidden — set GOOGLE_API_KEY and ensure Generative Language API is enabled (Google AI Studio: aistudio.google.com/apikey)")
		}
		return nil, fmt.Errorf("embedding API: %s", resp.Status)
	}
	var out embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Embedding.Values, nil
}
