// HTTP API and handlers for the web UI (NotebookLM-style).
package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"rag-mcp-gemini/llm"
	"rag-mcp-gemini/mcp"
	"rag-mcp-gemini/vectorstore"
)

// AskRequest is the JSON body for POST /api/ask.
type AskRequest struct {
	Question string `json:"question"`
}

// AskResponse is the JSON response for POST /api/ask.
type AskResponse struct {
	Answer         string       `json:"answer"`
	ContextExcerpt string       `json:"context_excerpt,omitempty"`
	Sources        []RAGSource  `json:"sources,omitempty"`
	Error          string       `json:"error,omitempty"`
}

// RegisterHTTP registers the API routes on mux. Static files (/) should be registered by the caller.
func RegisterHTTP(mux *http.ServeMux, store *vectorstore.Store, retriever *mcp.Retriever, gemini *llm.Client) {
	api := &httpAPI{store: store, retriever: retriever, gemini: gemini}
	mux.HandleFunc("/api/sources", api.sources)
	mux.HandleFunc("/api/ask", api.ask)
}

type httpAPI struct {
	store     *vectorstore.Store
	retriever *mcp.Retriever
	gemini    *llm.Client
}

func (h *httpAPI) sources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	list, err := h.store.ListSources(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if list == nil {
		list = []vectorstore.SourceInfo{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}

func (h *httpAPI) ask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req AskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondJSON(w, http.StatusBadRequest, AskResponse{Error: "invalid JSON"})
		return
	}
	question := strings.TrimSpace(req.Question)
	if question == "" {
		respondJSON(w, http.StatusBadRequest, AskResponse{Error: "question is required"})
		return
	}

	out, err := RunRAG(r.Context(), h.retriever, h.gemini, question)
	if err != nil {
		respondJSON(w, http.StatusInternalServerError, AskResponse{Error: err.Error()})
		return
	}
	respondJSON(w, http.StatusOK, AskResponse{
		Answer:         out.Answer,
		ContextExcerpt:  out.ContextExcerpt,
		Sources:         out.Sources,
	})
}

func respondJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// CORSAllowLocalhost wraps a handler to set CORS headers for localhost/origin.
func CORSAllowLocalhost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (strings.Contains(origin, "localhost") || strings.Contains(origin, "127.0.0.1")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
