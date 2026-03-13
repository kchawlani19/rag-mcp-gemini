// RAG system with MCP-style retrieval and Gemini.
// - Vector store: Pgvector for embedded document chunks.
// - MCP logic: embed query → search vector DB → combine context.
// - LLM: Gemini for context-aware responses.
// Data sources: Red Hat KCS/search API and Gemini CLI docs.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"rag-mcp-gemini/config"
	"rag-mcp-gemini/embedding"
	"rag-mcp-gemini/llm"
	"rag-mcp-gemini/mcp"
	"rag-mcp-gemini/server"
	"rag-mcp-gemini/sources"
	"rag-mcp-gemini/vectorstore"
)

//go:embed web
var webFS embed.FS

func main() {
	ingest := flag.Bool("ingest", false, "Ingest documents from Red Hat API and Gemini CLI docs into the vector DB, then exit")
	query := flag.String("query", "", "Ask a question (RAG: retrieve context + Gemini response)")
	httpAddr := flag.String("http", "", "Start HTTP server for web UI and API (e.g. :8080). Mutually exclusive with default MCP stdio mode.")
	redHatQuery := flag.String("redhat-q", "openshift rhel", "For ingest: Red Hat search query to fetch KCS/docs")
	redHatRows := flag.Int("redhat-rows", 20, "For ingest: number of Red Hat results to ingest")
	flag.Parse()

	cfg := config.Load()
	if cfg.GoogleAPIKey == "" {
		log.Print("GOOGLE_API_KEY not set: using web search fallback (SearX/DuckDuckGo) and no LLM. Set GOOGLE_API_KEY for Gemini embeddings and generated answers.")
	} else {
		log.Print("Using Gemini API key for embeddings and answer generation.")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	store, err := vectorstore.NewStore(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("vector store: %v", err)
	}
	defer store.Close(ctx)

	embedder := embedding.NewClient(cfg.GoogleAPIKey, cfg.EmbeddingModel)
	gemini := llm.NewClient(cfg.GoogleAPIKey, cfg.GenerationModel)
	retriever := mcp.NewRetriever(embedder, store, cfg.TopK)
	if cfg.GoogleCSEKey != "" && cfg.GoogleCSEcx != "" {
		retriever.GoogleSearch = sources.NewGoogleSearchClient(cfg.GoogleCSEKey, cfg.GoogleCSEcx)
	}
	// Web search with no API key: SearX first, then DuckDuckGo fallback
	retriever.SearX = sources.NewSearXClient(cfg.SearXURL)
	retriever.DuckDuckGo = sources.NewDuckDuckGoClient()

	if *ingest {
		if err := runIngest(ctx, cfg, store, embedder, *redHatQuery, *redHatRows); err != nil {
			log.Fatalf("ingest: %v", err)
		}
		fmt.Println("Ingest completed successfully.")
		return
	}

	if *query != "" {
		runQueryCLI(ctx, *query, retriever, gemini)
		return
	}

	if *httpAddr != "" {
		runHTTPServer(*httpAddr, cfg, store, embedder, retriever, gemini)
		return
	}

	// Default: run MCP server on stdio for Cursor / Claude Desktop (no timeout)
	// When IngestInterval > 0 and API key is set, run initial ingest and then re-ingest periodically in the background.
	if cfg.IngestInterval > 0 && cfg.GoogleAPIKey != "" {
		go runPeriodicIngest(cfg, store, embedder)
	}
	if err := server.Run(context.Background(), retriever, gemini); err != nil {
		log.Fatalf("MCP server: %v", err)
	}
}

func runQueryCLI(ctx context.Context, query string, retriever *mcp.Retriever, gemini *llm.Client) {

	// MCP pipeline: retrieve context then generate
	contextStr, err := retriever.Retrieve(ctx, query)
	if err != nil {
		log.Fatalf("retrieve: %v", err)
	}

	systemPrompt := "You are a helpful assistant with access to Red Hat (RHEL, OpenShift) and Gemini CLI documentation. Answer the user's question in detail using ONLY the provided context. If the context does not contain enough information, say so and suggest where to look. Do not make up facts."
	fullContext := systemPrompt + "\n\n---\n\n" + contextStr

	answer, err := gemini.Generate(ctx, fullContext, query)
	if err != nil {
		log.Fatalf("generate: %v", err)
	}

	fmt.Println("Context used (excerpt):")
	fmt.Println("---")
	fmt.Println(truncate(contextStr, 800))
	fmt.Println("---")
	fmt.Println("\nAnswer:")
	fmt.Println(answer)
}

// runPeriodicIngest runs an initial ingest, then re-ingests every cfg.IngestInterval.
// It runs in a goroutine and does not block. Each ingest uses a 15-minute timeout.
func runPeriodicIngest(cfg *config.Config, store *vectorstore.Store, embedder *embedding.Client) {
	ingestOnce := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := runIngest(ctx, cfg, store, embedder, cfg.RedHatQuery, cfg.RedHatRows); err != nil {
			log.Printf("periodic ingest: %v", err)
			return
		}
		log.Printf("periodic ingest: completed successfully")
	}
	ingestOnce()
	ticker := time.NewTicker(cfg.IngestInterval)
	defer ticker.Stop()
	for range ticker.C {
		ingestOnce()
	}
}

func runIngest(ctx context.Context, cfg *config.Config, store *vectorstore.Store, embedder *embedding.Client, redHatQuery string, redHatRows int) error {
	var allChunks []vectorstore.DocumentChunk

	// 1. Red Hat KCS/search API
	rh := sources.NewRedHatClient()
	docs, err := rh.Search(ctx, redHatQuery, redHatRows)
	if err != nil {
		return fmt.Errorf("redhat search: %w", err)
	}
	for _, d := range docs {
		content := d.DocToContent()
		if content == "" || content == "\n" {
			continue
		}
		emb, err := embedder.Embed(ctx, content)
		if err != nil {
			log.Printf("embed redhat doc %s: %v", d.ID, err)
			continue
		}
		if len(emb) != vectorstore.EmbeddingDim {
			log.Printf("redhat doc %s: embedding dim %d != %d", d.ID, len(emb), vectorstore.EmbeddingDim)
			continue
		}
		allChunks = append(allChunks, vectorstore.DocumentChunk{
			ID:        "redhat_" + d.ID,
			Source:    "redhat_kcs",
			Title:     d.PublishedTitle,
			Content:   content,
			URL:       d.ViewURI,
			Embedding: emb,
		})
	}
	log.Printf("Ingested %d Red Hat chunks", len(allChunks))

	// 2. Gemini CLI docs (static + optional live fetch)
	gc := sources.NewGeminiCLIClient()
	docChunks, err := gc.FetchDocs(ctx)
	if err != nil {
		return fmt.Errorf("geminicli docs: %w", err)
	}
	for _, c := range docChunks {
		emb, err := embedder.Embed(ctx, c.Content)
		if err != nil {
			log.Printf("embed geminicli %s: %v", c.ID, err)
			continue
		}
		if len(emb) != vectorstore.EmbeddingDim {
			continue
		}
		allChunks = append(allChunks, vectorstore.DocumentChunk{
			ID:        "geminicli_" + c.ID,
			Source:    c.Source,
			Title:     c.Title,
			Content:   c.Content,
			URL:       c.URL,
			Embedding: emb,
		})
	}
	log.Printf("Ingested %d Gemini CLI chunks (total %d)", len(docChunks), len(allChunks))

	// 3. CEE Gemini CLI commands repo (GitLab)
	gcc := sources.NewGeminiCommandsClient(cfg.GitLabBaseURL, cfg.GitLabProjectPath, cfg.GitLabRef, cfg.GitLabToken)
	geminiCmdChunks, err := gcc.FetchDocs(ctx)
	if err != nil {
		log.Printf("gemini-cli-commands repo: %v (set GITLAB_TOKEN for private repo)", err)
	} else {
		for _, c := range geminiCmdChunks {
			emb, err := embedder.Embed(ctx, c.Content)
			if err != nil {
				log.Printf("embed gemini_commands %s: %v", c.ID, err)
				continue
			}
			if len(emb) != vectorstore.EmbeddingDim {
				continue
			}
			allChunks = append(allChunks, vectorstore.DocumentChunk{
				ID:        c.ID,
				Source:    c.Source,
				Title:     c.Title,
				Content:   c.Content,
				URL:       c.URL,
				Embedding: emb,
			})
		}
		log.Printf("Ingested %d Gemini CLI commands repo chunks (total %d)", len(geminiCmdChunks), len(allChunks))
	}

	return store.InsertChunks(ctx, allChunks)
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// runHTTPServer starts the web UI and HTTP API. Mutually exclusive with MCP stdio mode.
func runHTTPServer(addr string, cfg *config.Config, store *vectorstore.Store, embedder *embedding.Client, retriever *mcp.Retriever, gemini *llm.Client) {
	if cfg.IngestInterval > 0 && cfg.GoogleAPIKey != "" {
		go runPeriodicIngest(cfg, store, embedder)
	}
	mux := http.NewServeMux()
	server.RegisterHTTP(mux, store, retriever, gemini)
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("web FS: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	handler := server.CORSAllowLocalhost(mux)
	log.Printf("HTTP server at http://%s (web UI and API)", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("HTTP server: %v", err)
	}
}
