// Package server runs the MCP server that exposes the RAG pipeline as a tool.
package server

import (
	"context"
	"fmt"
	"log"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"rag-mcp-gemini/llm"
	"rag-mcp-gemini/mcp"
)

const (
	serverName    = "rag-mcp-gemini"
	serverVersion = "1.0.0"
)

// RAGToolInput is the input schema for the RAG tool.
type RAGToolInput struct {
	Question string `json:"question" jsonschema:"The user's question to answer using the RAG knowledge base (Red Hat KCS, Gemini CLI docs)."`
}

// RAGSource is one source cited in the answer.
type RAGSource struct {
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
	Source string `json:"source"`
}

// RAGToolOutput is the structured output of the RAG tool.
type RAGToolOutput struct {
	Answer         string      `json:"answer" jsonschema:"The generated answer from the LLM using retrieved context."`
	ContextExcerpt string      `json:"context_excerpt,omitempty" jsonschema:"Short excerpt of the retrieved context used."`
	Sources        []RAGSource `json:"sources,omitempty" jsonschema:"List of document sources (title, url, source) used."`
}

// Run starts the MCP server on stdio. It registers the rag_query tool and runs
// until the context is cancelled or the transport closes.
// retriever and gemini must not be nil; they are used when the tool is invoked.
func Run(ctx context.Context, retriever *mcp.Retriever, gemini *llm.Client) error {
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    serverName,
		Version: serverVersion,
	}, &mcpsdk.ServerOptions{
		Capabilities: &mcpsdk.ServerCapabilities{
			Tools: &mcpsdk.ToolCapabilities{ListChanged: true},
		},
	})

	mcpsdk.AddTool(srv, &mcpsdk.Tool{
		Name:        "rag_query",
		Description: "Answer a question using the RAG knowledge base. Retrieves relevant docs from Red Hat (RHEL, OpenShift) and Gemini CLI, then generates a detailed, context-aware answer. Use this when the user asks about Red Hat, OpenShift, RHEL, or Gemini CLI.",
		Title:       "RAG: Ask the knowledge base",
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, args RAGToolInput) (*mcpsdk.CallToolResult, RAGToolOutput, error) {
		out, err := runRAGTool(ctx, retriever, gemini, args.Question)
		if err != nil {
			return nil, RAGToolOutput{}, err
		}
		// Return nil result so the SDK fills Content from the structured output;
		// we also set Content explicitly so the primary text is the answer (better for LLMs).
		return &mcpsdk.CallToolResult{
			Content: []mcpsdk.Content{
				&mcpsdk.TextContent{Text: formatRAGResponse(out)},
			},
		}, out, nil
	})

	log.Printf("MCP server %s %s starting (stdio)", serverName, serverVersion)
	return srv.Run(ctx, &mcpsdk.StdioTransport{})
}

// RunRAG runs the full RAG pipeline (retrieve + generate) and returns the structured output. Used by MCP tool and HTTP API.
func RunRAG(ctx context.Context, retriever *mcp.Retriever, gemini *llm.Client, question string) (RAGToolOutput, error) {
	return runRAGTool(ctx, retriever, gemini, question)
}

func runRAGTool(ctx context.Context, retriever *mcp.Retriever, gemini *llm.Client, question string) (RAGToolOutput, error) {
	var out RAGToolOutput

	contextStr, chunks, err := retriever.RetrieveWithChunks(ctx, question)
	if err != nil {
		return out, fmt.Errorf("retrieve: %w", err)
	}

	systemPrompt := "You are a helpful assistant with access to Red Hat (RHEL, OpenShift) and Gemini CLI documentation. Answer the user's question in detail using ONLY the provided context. If the context does not contain enough information, say so and suggest where to look. Do not make up facts."
	fullContext := systemPrompt + "\n\n---\n\n" + contextStr

	answer, err := gemini.Generate(ctx, fullContext, question)
	if err != nil {
		// No API key or Gemini failed: return retrieved context as the answer (no LLM)
		prefix := "Retrieved results (no Gemini key):\n\n"
		if len(chunks) > 0 {
			switch chunks[0].Source {
			case "google_search":
				prefix = "Results from Google:\n\n"
			case "web_search":
				prefix = "Results from web search:\n\n"
			}
		} else {
			// Empty chunks: contextStr is already a helpful message from buildContext
			prefix = ""
		}
		answer = prefix + contextStr
	}

	out.Answer = answer
	out.ContextExcerpt = truncate(contextStr, 500)
	out.Sources = make([]RAGSource, 0, len(chunks))
	for _, c := range chunks {
		out.Sources = append(out.Sources, RAGSource{
			Title:  c.Title,
			URL:    c.URL,
			Source: c.Source,
		})
	}
	return out, nil
}

func formatRAGResponse(out RAGToolOutput) string {
	var b strings.Builder
	b.WriteString(out.Answer)
	if len(out.Sources) > 0 {
		b.WriteString("\n\n---\n**Sources:**\n")
		for i, s := range out.Sources {
			b.WriteString(fmt.Sprintf("%d. %s", i+1, s.Title))
			if s.URL != "" {
				b.WriteString(" — ")
				b.WriteString(s.URL)
			}
			b.WriteString(" (" + s.Source + ")\n")
		}
	}
	return b.String()
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
