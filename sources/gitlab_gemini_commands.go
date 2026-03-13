// Package sources: fetches content from the CEE Gemini CLI commands GitLab repo for RAG.
package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

const (
	defaultRef = "main"
	// maxContentLen limits each chunk for embedding API; truncate if larger.
	maxContentLen = 9000
)

// geminiCommandsExts are file extensions we ingest (docs and scripts).
var geminiCommandsExts = map[string]bool{
	".md": true, ".mdx": true, ".txt": true, ".adoc": true,
	".rst": true, ".sh": true, ".bash": true,
}

// GitLabTreeItem is one entry from GitLab repository tree API.
type GitLabTreeItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"` // "blob" or "tree"
}

// GeminiCommandsClient fetches the gemini-cli-commands GitLab repo via GitLab API.
type GeminiCommandsClient struct {
	BaseURL    string // e.g. https://gitlab.cee.redhat.com
	ProjectPath string // e.g. cee-data-engineering/gemini-cli-commands
	Ref        string // branch/tag, e.g. main
	Token      string // GitLab private token (optional for public repo)
	Client     *http.Client
}

// NewGeminiCommandsClient creates a client. Pass empty baseURL to use default repo URL.
func NewGeminiCommandsClient(baseURL, projectPath, ref, token string) *GeminiCommandsClient {
	if baseURL == "" {
		baseURL = "https://gitlab.cee.redhat.com"
	}
	if projectPath == "" {
		projectPath = "cee-data-engineering/gemini-cli-commands"
	}
	if ref == "" {
		ref = defaultRef
	}
	return &GeminiCommandsClient{
		BaseURL:     strings.TrimSuffix(baseURL, "/"),
		ProjectPath: projectPath,
		Ref:         ref,
		Token:       token,
		Client:      http.DefaultClient,
	}
}

// FetchDocs lists repository tree and fetches raw content for doc/script files; returns one DocChunk per file.
func (g *GeminiCommandsClient) FetchDocs(ctx context.Context) ([]DocChunk, error) {
	projectID := url.PathEscape(g.ProjectPath)
	apiBase := g.BaseURL + "/api/v4"
	treeURL := apiBase + "/projects/" + projectID + "/repository/tree?recursive=true&per_page=100&ref=" + url.QueryEscape(g.Ref)

	var allTrees []GitLabTreeItem
	for treeURL != "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, treeURL, nil)
		if err != nil {
			return nil, err
		}
		g.setAuth(req)
		req.Header.Set("User-Agent", "RAG-MCP-Gemini/1.0")
		resp, err := g.Client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("gitlab tree request: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("gitlab tree: %s", resp.Status)
		}
		var items []GitLabTreeItem
		if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
			resp.Body.Close()
			return nil, err
		}
		resp.Body.Close()
		allTrees = append(allTrees, items...)
		treeURL = g.nextPage(resp)
	}

	var chunks []DocChunk
	repoURL := g.BaseURL + "/" + g.ProjectPath + "/-/blob/" + g.Ref
	for _, item := range allTrees {
		if item.Type != "blob" {
			continue
		}
		ext := strings.ToLower(path.Ext(item.Path))
		if !geminiCommandsExts[ext] {
			continue
		}
		raw, err := g.getFileRaw(ctx, projectID, item.Path)
		if err != nil {
			continue
		}
		content := strings.TrimSpace(raw)
		if content == "" {
			continue
		}
		if len(content) > maxContentLen {
			content = content[:maxContentLen] + "\n...[truncated]"
		}
		fileURL := repoURL + "/" + strings.ReplaceAll(item.Path, "/", "%2F")
		chunkID := "gemini_commands_" + strings.ReplaceAll(item.Path, "/", "_")
		chunks = append(chunks, DocChunk{
			ID:      chunkID,
			Source:  "gemini_cli_commands",
			Title:   item.Path,
			Content: content,
			URL:     fileURL,
		})
	}
	return chunks, nil
}

func (g *GeminiCommandsClient) setAuth(req *http.Request) {
	if g.Token != "" {
		req.Header.Set("PRIVATE-TOKEN", g.Token)
	}
}

func (g *GeminiCommandsClient) nextPage(resp *http.Response) string {
	links := resp.Header.Get("Link")
	for _, part := range strings.Split(links, ",") {
		part = strings.TrimSpace(part)
		if strings.HasSuffix(part, `rel="next"`) {
			i := strings.Index(part, "<")
			j := strings.Index(part, ">")
			if i >= 0 && j > i {
				return strings.Trim(part[i+1:j], " ")
			}
		}
	}
	return ""
}

func (g *GeminiCommandsClient) getFileRaw(ctx context.Context, projectID, filePath string) (string, error) {
	encodedPath := url.PathEscape(filePath)
	rawURL := g.BaseURL + "/api/v4/projects/" + projectID + "/repository/files/" + encodedPath + "/raw?ref=" + url.QueryEscape(g.Ref)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	g.setAuth(req)
	req.Header.Set("User-Agent", "RAG-MCP-Gemini/1.0")
	resp, err := g.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("file %s: %s", filePath, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}
