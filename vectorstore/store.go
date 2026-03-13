package vectorstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pgvector/pgvector-go"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
)

const (
	// EmbeddingDim is the dimension for text-embedding-004 (768).
	EmbeddingDim = 768
)

// DocumentChunk is a stored chunk with metadata.
type DocumentChunk struct {
	ID        string
	Source    string // e.g. "redhat_kcs", "geminicli_docs"
	Title     string
	Content   string
	URL       string
	Embedding []float32
}

// Store handles pgvector storage and similarity search.
type Store struct {
	pool *pgx.Conn
}

// NewStore creates a Store using the given database URL and ensures the schema exists.
func NewStore(ctx context.Context, databaseURL string) (*Store, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}

	// Create extension before RegisterTypes so the vector type exists in the DB.
	_, err = conn.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector")
	if err != nil && !isAlreadyExists(err) {
		conn.Close(ctx)
		return nil, fmt.Errorf("create extension vector: %w", err)
	}

	if err := pgxvec.RegisterTypes(ctx, conn); err != nil {
		conn.Close(ctx)
		return nil, fmt.Errorf("register pgvector types: %w", err)
	}

	s := &Store{pool: conn}
	if err := s.initSchema(ctx); err != nil {
		conn.Close(ctx)
		return nil, err
	}
	return s, nil
}

// initSchema creates the extension and chunks table if not present.
func (s *Store) initSchema(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector")
	if err != nil {
		// Ignore if extension already exists or DB doesn't support it (e.g. user must run manually)
		if !isAlreadyExists(err) {
			return fmt.Errorf("create extension vector: %w", err)
		}
	}

	_, err = s.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS document_chunks (
			id TEXT PRIMARY KEY,
			source TEXT NOT NULL,
			title TEXT NOT NULL,
			content TEXT NOT NULL,
			url TEXT,
			embedding vector(768)
		);
		CREATE INDEX IF NOT EXISTS idx_chunks_embedding ON document_chunks 
		USING ivfflat (embedding vector_cosine_ops) WITH (lists = 100);
	`)
	if err != nil {
		return fmt.Errorf("create table: %w", err)
	}
	return nil
}

func isAlreadyExists(err error) bool {
	if e, ok := err.(*pgconn.PgError); ok {
		return e.Code == "42710" || e.Code == "42P07" // duplicate_object or duplicate_table
	}
	return false
}

// InsertChunks inserts document chunks with embeddings.
func (s *Store) InsertChunks(ctx context.Context, chunks []DocumentChunk) error {
	for _, c := range chunks {
		if len(c.Embedding) != EmbeddingDim {
			return fmt.Errorf("chunk %q: embedding dimension %d != %d", c.ID, len(c.Embedding), EmbeddingDim)
		}
		vec := pgvector.NewVector(c.Embedding)
		_, err := s.pool.Exec(ctx,
			`INSERT INTO document_chunks (id, source, title, content, url, embedding)
			 VALUES ($1, $2, $3, $4, $5, $6)
			 ON CONFLICT (id) DO UPDATE SET source=$2, title=$3, content=$4, url=$5, embedding=$6`,
			c.ID, c.Source, c.Title, c.Content, c.URL, vec,
		)
		if err != nil {
			return fmt.Errorf("insert chunk %s: %w", c.ID, err)
		}
	}
	return nil
}

// SearchByText returns chunks matching the query via PostgreSQL full-text search (no embeddings).
// Used when GOOGLE_API_KEY is not set. Limit is max number of chunks to return.
func (s *Store) SearchByText(ctx context.Context, query string, limit int) ([]DocumentChunk, error) {
	if limit <= 0 {
		limit = 10
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	// Full-text search: title and content
	rows, err := s.pool.Query(ctx,
		`SELECT id, source, title, content, url
		 FROM document_chunks
		 WHERE to_tsvector('english', coalesce(title,'') || ' ' || coalesce(content,'')) @@ plainto_tsquery('english', $1)
		 LIMIT $2`,
		query, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("text search: %w", err)
	}
	defer rows.Close()

	var results []DocumentChunk
	for rows.Next() {
		var c DocumentChunk
		err := rows.Scan(&c.ID, &c.Source, &c.Title, &c.Content, &c.URL)
		if err != nil {
			return nil, err
		}
		results = append(results, c)
	}
	return results, rows.Err()
}

// Search returns the top-k chunks most similar to the query embedding.
func (s *Store) Search(ctx context.Context, queryEmbedding []float32, topK int) ([]DocumentChunk, error) {
	if len(queryEmbedding) != EmbeddingDim {
		return nil, fmt.Errorf("query embedding dimension %d != %d", len(queryEmbedding), EmbeddingDim)
	}
	vec := pgvector.NewVector(queryEmbedding)

	rows, err := s.pool.Query(ctx,
		`SELECT id, source, title, content, url,
		        1 - (embedding <=> $1) AS similarity
		  FROM document_chunks
		  ORDER BY embedding <=> $1
		  LIMIT $2`,
		vec, topK,
	)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()

	var results []DocumentChunk
	for rows.Next() {
		var c DocumentChunk
		var sim float64
		err := rows.Scan(&c.ID, &c.Source, &c.Title, &c.Content, &c.URL, &sim)
		if err != nil {
			return nil, err
		}
		results = append(results, c)
	}
	return results, rows.Err()
}

// SourceInfo describes a unique source in the knowledge base (for API listing).
type SourceInfo struct {
	Source     string `json:"source"`
	Title      string `json:"title"`
	URL        string `json:"url,omitempty"`
	ChunkCount int    `json:"chunk_count"`
}

// ListSources returns distinct sources with chunk counts for the web API.
func (s *Store) ListSources(ctx context.Context) ([]SourceInfo, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT source, title, COALESCE(url, ''), COUNT(*) AS cnt
		 FROM document_chunks
		 GROUP BY source, title, url
		 ORDER BY source, title`)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}
	defer rows.Close()

	var list []SourceInfo
	for rows.Next() {
		var info SourceInfo
		if err := rows.Scan(&info.Source, &info.Title, &info.URL, &info.ChunkCount); err != nil {
			return nil, err
		}
		list = append(list, info)
	}
	return list, rows.Err()
}

// Close closes the database connection.
func (s *Store) Close(ctx context.Context) error {
	return s.pool.Close(ctx)
}
