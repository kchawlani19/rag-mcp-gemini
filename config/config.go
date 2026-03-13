package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds RAG system configuration.
type Config struct {
	// Gemini API key (required for embedding and generation).
	GoogleAPIKey string
	// PostgreSQL connection string with pgvector (e.g. postgres://user:pass@localhost:5432/rag).
	DatabaseURL string
	// Red Hat search API base URL (optional override).
	RedHatSearchURL string
	// Number of document chunks to retrieve per query.
	TopK int
	// Embedding model name.
	EmbeddingModel string
	// Generation model name.
	GenerationModel string
	// IngestInterval: when running as MCP server, re-ingest documents every this duration. 0 = disabled.
	IngestInterval time.Duration
	// RedHatQuery is the search query for Red Hat KCS ingest (default "openshift rhel").
	RedHatQuery string
	// RedHatRows is the number of Red Hat results to ingest (default 20).
	RedHatRows int
	// GitLab base URL and project for gemini-cli-commands repo (CEE).
	GitLabBaseURL    string
	GitLabProjectPath string
	GitLabRef        string
	// GitLabToken is the GitLab private token for API access (required for private repos like cee.redhat.com).
	GitLabToken string
	// Google Custom Search: when set, use Google search results when Gemini/embedding is not available.
	GoogleCSEKey string // API key (Google Cloud, Custom Search API)
	GoogleCSEcx  string // Custom Search Engine ID (programmablesearchengine.google.com)
	// SearXURL: optional. When set (or default), use this SearX/SearXNG instance for web search when no Gemini/CSE key (no API key needed).
	SearXURL string
}

// Load reads configuration from environment.
func Load() *Config {
	c := &Config{
		GoogleAPIKey:    os.Getenv("GOOGLE_API_KEY"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		RedHatSearchURL: "https://access.redhat.com/hydra/rest/search/kcs",
		TopK:            5,
		EmbeddingModel:  "text-embedding-004",
		GenerationModel: "gemini-2.0-flash",
		RedHatQuery:       "openshift rhel",
		RedHatRows:        20,
		GitLabBaseURL:     "https://gitlab.cee.redhat.com",
		GitLabProjectPath: "cee-data-engineering/gemini-cli-commands",
		GitLabRef:         "main",
	}
	if c.DatabaseURL == "" {
		c.DatabaseURL = "postgres://localhost:5432/rag?sslmode=disable"
	}
	if v := os.Getenv("INGEST_INTERVAL"); v != "" {
		if v == "0" {
			c.IngestInterval = 0
		} else if d, err := time.ParseDuration(v); err == nil && d > 0 {
			c.IngestInterval = d
		} else {
			c.IngestInterval = 24 * time.Hour
		}
	} else {
		c.IngestInterval = 24 * time.Hour
	}
	if v := os.Getenv("REDHAT_QUERY"); v != "" {
		c.RedHatQuery = v
	}
	if v := os.Getenv("REDHAT_ROWS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			c.RedHatRows = n
		}
	}
	if v := os.Getenv("GITLAB_BASE_URL"); v != "" {
		c.GitLabBaseURL = v
	}
	if v := os.Getenv("GITLAB_PROJECT_PATH"); v != "" {
		c.GitLabProjectPath = v
	}
	if v := os.Getenv("GITLAB_REF"); v != "" {
		c.GitLabRef = v
	}
	if v := os.Getenv("GITLAB_TOKEN"); v != "" {
		c.GitLabToken = v
	}
	// Allow project-specific token for gemini-cli-commands
	if c.GitLabToken == "" {
		c.GitLabToken = os.Getenv("GEMINI_CLI_COMMANDS_TOKEN")
	}
	if v := os.Getenv("GOOGLE_CSE_KEY"); v != "" {
		c.GoogleCSEKey = v
	}
	if v := os.Getenv("GOOGLE_CSE_CX"); v != "" {
		c.GoogleCSEcx = v
	}
	if v := os.Getenv("SEARX_URL"); v != "" {
		c.SearXURL = v
	}
	return c
}
