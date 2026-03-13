package mcp

import (
	"context"
	"fmt"
	"strings"

	"rag-mcp-gemini/embedding"
	"rag-mcp-gemini/sources"
	"rag-mcp-gemini/vectorstore"
)

// Retriever implements MCP-style retrieval: embed query → search vector DB → build context.
// When embedding fails: try Google CSE (if set), then SearX, then DuckDuckGo (no key), then store text search.
type Retriever struct {
	Embedder     *embedding.Client
	Store        *vectorstore.Store
	GoogleSearch *sources.GoogleSearchClient // optional: Google Custom Search when embed fails
	SearX        *sources.SearXClient         // optional: SearX/SearXNG web search (no API key)
	DuckDuckGo   *sources.DuckDuckGoClient    // optional: DuckDuckGo Instant Answer (no API key)
	TopK         int
}

// NewRetriever creates a Retriever.
func NewRetriever(embedder *embedding.Client, store *vectorstore.Store, topK int) *Retriever {
	if topK <= 0 {
		topK = 5
	}
	return &Retriever{Embedder: embedder, Store: store, TopK: topK}
}

// Retrieve runs the MCP retrieval pipeline and returns combined context for the LLM.
func (r *Retriever) Retrieve(ctx context.Context, userQuery string) (string, error) {
	contextStr, _, err := r.RetrieveWithChunks(ctx, userQuery)
	return contextStr, err
}

// RetrieveWithChunks runs the retrieval pipeline and returns both the combined context
// and the raw chunks (for including sources in tool output).
// If embedding fails (e.g. no API key): use Google Custom Search if configured, else full-text search on the store.
func (r *Retriever) RetrieveWithChunks(ctx context.Context, userQuery string) (contextStr string, chunks []vectorstore.DocumentChunk, err error) {
	// 1. Try embedding the user query
	queryEmbedding, err := r.Embedder.Embed(ctx, userQuery)
	if err != nil {
		// No API key or 403: try Google CSE (if set), then SearX (no key), then text search
		if r.GoogleSearch != nil {
			results, searchErr := r.GoogleSearch.Search(ctx, userQuery, r.TopK)
			if searchErr == nil && len(results) > 0 {
				chunks = make([]vectorstore.DocumentChunk, 0, len(results))
				for i, res := range results {
					chunks = append(chunks, vectorstore.DocumentChunk{
						ID:      fmt.Sprintf("google_%d", i+1),
						Source:  "google_search",
						Title:   res.Title,
						Content: res.Snippet,
						URL:     res.Link,
					})
				}
				return r.buildContext(chunks), chunks, nil
			}
		}
		if r.SearX != nil {
			results, searchErr := r.SearX.Search(ctx, userQuery, r.TopK)
			if searchErr == nil && len(results) > 0 {
				chunks = make([]vectorstore.DocumentChunk, 0, len(results))
				for i, res := range results {
					chunks = append(chunks, vectorstore.DocumentChunk{
						ID:      fmt.Sprintf("searx_%d", i+1),
						Source:  "web_search",
						Title:   res.Title,
						Content: res.Snippet,
						URL:     res.Link,
					})
				}
				return r.buildContext(chunks), chunks, nil
			}
		}
		if r.DuckDuckGo != nil {
			results, searchErr := r.DuckDuckGo.Search(ctx, userQuery, r.TopK)
			if searchErr == nil && len(results) > 0 {
				chunks = make([]vectorstore.DocumentChunk, 0, len(results))
				for i, res := range results {
					chunks = append(chunks, vectorstore.DocumentChunk{
						ID:      fmt.Sprintf("ddg_%d", i+1),
						Source:  "web_search",
						Title:   res.Title,
						Content: res.Snippet,
						URL:     res.Link,
					})
				}
				return r.buildContext(chunks), chunks, nil
			}
		}
		chunks, searchErr := r.Store.SearchByText(ctx, userQuery, r.TopK)
		if searchErr != nil {
			return "", nil, fmt.Errorf("embed query: %w (web/text search fallback: %v)", err, searchErr)
		}
		return r.buildContext(chunks), chunks, nil
	}

	// 2. Search the vector database for relevant document chunks
	chunks, err = r.Store.Search(ctx, queryEmbedding, r.TopK)
	if err != nil {
		return "", nil, fmt.Errorf("vector search: %w", err)
	}

	// 3. Combine search results into a single context string (MCP context)
	return r.buildContext(chunks), chunks, nil
}

// buildContext formats retrieved chunks into a single context block for the LLM.
func (r *Retriever) buildContext(chunks []vectorstore.DocumentChunk) string {
	if len(chunks) == 0 {
		return "No results from web search or the knowledge base. Try a different question, or set GOOGLE_API_KEY / SEARX_URL to enable more sources."
	}
	var b strings.Builder
	b.WriteString("Relevant documentation and knowledge base excerpts:\n\n")
	for i, c := range chunks {
		b.WriteString(fmt.Sprintf("[%d] Source: %s | Title: %s\n", i+1, c.Source, c.Title))
		if c.URL != "" {
			b.WriteString(fmt.Sprintf("    URL: %s\n", c.URL))
		}
		b.WriteString("    Content: " + c.Content + "\n\n")
	}
	return strings.TrimSpace(b.String())
}
