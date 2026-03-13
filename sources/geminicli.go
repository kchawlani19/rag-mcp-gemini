package sources

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/net/html"
)

// GeminiCLIDocsURL is the main docs page.
const GeminiCLIDocsURL = "https://geminicli.com/docs/"

// StaticGeminiCLIContext is curated context from Gemini CLI docs and related resources
// (Gemini CLI docs, Google Doc summary, asciinema demo) for embedding when live fetch is not used.
var StaticGeminiCLIContext = []struct {
	ID    string
	Title string
	URL   string
	Text  string
}{
	{
		ID:    "geminicli-overview",
		Title: "Gemini CLI documentation",
		URL:   "https://geminicli.com/docs/",
		Text:  "Gemini CLI brings the power of Gemini models directly into your terminal. Use it to understand code, automate tasks, and build workflows with your local project context. Install: npm install -g @google/gemini-cli. Get started: Quickstart, Installation, Authentication, Examples, CLI cheatsheet. Use Gemini CLI: File management, Agent skills, Context and memory, Shell commands, Sessions and history, Todos, Web search and fetch, MCP server, Automate tasks. Features: Extensions, Agent Skills, Checkpointing, Headless mode, Hooks, IDE integration, MCP servers, Model routing, Model selection, Plan mode, Subagents, Rewind, Sandboxing, Settings, Telemetry, Token caching. Configuration: Custom commands, Enterprise configuration, .geminiignore, Model configuration, Project context (GEMINI.md), System prompt override, Themes, Trusted folders.",
	},
	{
		ID:    "geminicli-getting-started",
		Title: "Getting started with Gemini CLI",
		URL:   "https://docs.google.com/document/d/1cPijkmfvBgaRv8ioj329svJZL4ulyXXjo_hoeehdaB4/edit",
		Text:  "To get started with Gemini CLI: install via npm (npm install -g @google/gemini-cli), authenticate with your Google account, then use the CLI for code understanding, task automation, and workflows. Refer to the official docs at geminicli.com/docs and the getting-started Google Doc for step-by-step guidance.",
	},
	{
		ID:    "geminicli-demo-asciinema",
		Title: "Gemini CLI on SupportShell - Demo",
		URL:   "https://asciinema.org/a/uEummImEqJDU6KDrPNb38PFdT",
		Text:  "Demo recording showing Gemini CLI on SupportShell: using sushe cli to access Supportshell (preprod), Yank to access customer data (from stage), navigating directories and launching Gemini CLI to ask questions. Demonstrates practical usage of Gemini CLI in a support/triage workflow.",
	},
}

// GeminiCLIClient fetches or provides static Gemini CLI documentation for RAG.
type GeminiCLIClient struct {
	Client *http.Client
}

// NewGeminiCLIClient creates a client.
func NewGeminiCLIClient() *GeminiCLIClient {
	return &GeminiCLIClient{Client: http.DefaultClient}
}

// FetchDocs fetches the main docs page and extracts text, plus returns static chunks.
func (g *GeminiCLIClient) FetchDocs(ctx context.Context) ([]DocChunk, error) {
	var chunks []DocChunk

	// Add static curated chunks
	for _, s := range StaticGeminiCLIContext {
		chunks = append(chunks, DocChunk{
			ID:      s.ID,
			Source:  "geminicli_docs",
			Title:   s.Title,
			Content: s.Text,
			URL:     s.URL,
		})
	}

	// Optionally fetch live docs page and add as one chunk
	text, err := g.fetchPageText(ctx, GeminiCLIDocsURL)
	if err != nil {
		// Non-fatal: we already have static chunks
		return chunks, nil
	}
	if text != "" {
		chunks = append(chunks, DocChunk{
			ID:      "geminicli-live-docs",
			Source:  "geminicli_docs",
			Title:   "Gemini CLI documentation (live)",
			Content: text,
			URL:     GeminiCLIDocsURL,
		})
	}
	return chunks, nil
}

// DocChunk is a generic document chunk from any source.
type DocChunk struct {
	ID     string
	Source string
	Title  string
	Content string
	URL    string
}

func (g *GeminiCLIClient) fetchPageText(ctx context.Context, pageURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "RAG-MCP-Gemini/1.0")
	resp, err := g.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch %s: %s", pageURL, resp.Status)
	}
	return extractTextFromHTML(resp.Body), nil
}

func extractTextFromHTML(r interface{ Read([]byte) (int, error) }) string {
	doc, err := html.Parse(r)
	if err != nil {
		return ""
	}
	var b strings.Builder
	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(strings.TrimSpace(n.Data))
			if n.Data != "" {
				b.WriteString(" ")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && (c.Data == "script" || c.Data == "style") {
				continue
			}
			f(c)
		}
	}
	f(doc)
	return strings.Join(strings.Fields(b.String()), " ")
}
