package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// Client calls the Gemini generateContent API (REST).
type Client struct {
	APIKey string
	Model  string
	Client *http.Client
}

// NewClient creates an LLM client.
func NewClient(apiKey, model string) *Client {
	if model == "" {
		model = "gemini-2.0-flash"
	}
	return &Client{
		APIKey: apiKey,
		Model:  model,
		Client: http.DefaultClient,
	}
}

type generateRequest struct {
	Contents         []contentItem `json:"contents"`
	GenerationConfig *genConfig    `json:"generationConfig,omitempty"`
}

type contentItem struct {
	Parts []part `json:"parts"`
	Role  string `json:"role,omitempty"`
}

type part struct {
	Text string `json:"text"`
}

type genConfig struct {
	Temperature     float64 `json:"temperature,omitempty"`
	MaxOutputTokens int     `json:"maxOutputTokens,omitempty"`
}

type generateResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

// Generate sends the combined prompt (system context + user query) and returns the model response.
func (c *Client) Generate(ctx context.Context, systemContext, userQuery string) (string, error) {
	// Single user message with full context in the prompt
	fullPrompt := systemContext + "\n\n---\n\nUser question: " + userQuery

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", c.Model, c.APIKey)
	body := generateRequest{
		Contents: []contentItem{
			{Parts: []part{{Text: fullPrompt}}, Role: "user"},
		},
		GenerationConfig: &genConfig{
			Temperature:     0.3,
			MaxOutputTokens: 2048,
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("generate API: %s", resp.Status)
	}
	var out generateResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Candidates) == 0 || len(out.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("no content in response")
	}
	return out.Candidates[0].Content.Parts[0].Text, nil
}
