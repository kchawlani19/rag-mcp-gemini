# RAG System with MCP and Gemini (Go)

A **Retrieval-Augmented Generation (RAG)** system in Go that runs as an **MCP server** for [Cursor](https://cursor.com) and [Claude Desktop](https://claude.ai/download), plus a CLI for ingest and one-off queries.

- **Stores** embedded document chunks in **Pgvector** (PostgreSQL with the pgvector extension).
- **Implements MCP-style logic**: on each user query, the system embeds the query, searches the vector database for relevant chunks, and combines those results into context.
- **Generates** context-aware answers using **Gemini** (Google AI), given the user question and the retrieved context.
- **MCP server**: Exposes a `rag_query` tool over stdio so Cursor and Claude Desktop can ask the knowledge base directly.

## Data sources

- **Red Hat KCS / search API** – Fetches official Red Hat docs and KCS (Knowledge Center Solutions) for RHEL and OpenShift from:
  `https://access.redhat.com/hydra/rest/search/kcs`
- **Gemini CLI docs** – Curated content from:
  - [Gemini CLI documentation](https://geminicli.com/docs/)
  - [Getting started (Google Doc)](https://docs.google.com/document/d/1cPijkmfvBgaRv8ioj329svJZL4ulyXXjo_hoeehdaB4/edit?tab=t.0#heading=h.q2tkw97lzsgy)
  - [Gemini CLI on SupportShell – asciinema demo](https://asciinema.org/a/uEummImEqJDU6KDrPNb38PFdT)
- **CEE Gemini CLI commands (GitLab)** – Fetches docs and scripts from [gitlab.cee.redhat.com/cee-data-engineering/gemini-cli-commands](https://gitlab.cee.redhat.com/cee-data-engineering/gemini-cli-commands) via GitLab API for better insights (`.md`, `.mdx`, `.sh`, etc.). **Requires `GITLAB_TOKEN`** for private repo access.

## Prerequisites

- **Go 1.24+** (required by the MCP SDK)
- **PostgreSQL** with the [pgvector](https://github.com/pgvector/pgvector) extension
- **Google AI API key** (Gemini) for embeddings and generation

## Setup

### 1. PostgreSQL with pgvector

Using Podman (use `docker.io/` prefix on Fedora so the image pulls from Docker Hub):

```bash
podman run -d --name rag-pg \
  -e POSTGRES_USER=rag -e POSTGRES_PASSWORD=rag -e POSTGRES_DB=rag \
  -p 5432:5432 \
  docker.io/pgvector/pgvector:pg16
```

Or install pgvector on an existing Postgres instance (see [pgvector installation](https://github.com/pgvector/pgvector#installation)).

### 2. Gemini API key (for full RAG)

The app uses **Gemini** for (1) embedding text and queries and (2) generating answers from the retrieved context. Set a key to enable this:

1. Get a key: open **[Google AI Studio](https://aistudio.google.com/apikey)** → sign in → **Create API key**.
2. Export it in your shell before running the app:

```bash
export GOOGLE_API_KEY="your-gemini-api-key"
export DATABASE_URL="postgres://rag:rag@localhost:5432/rag?sslmode=disable"
```

With `GOOGLE_API_KEY` set, the app uses Gemini to embed your question, search the vector DB, and generate the answer. Without it, the app falls back to web search (SearX/DuckDuckGo) and returns raw snippets (no LLM).

### 3. Other environment variables (optional)

- `DATABASE_URL` – default: `postgres://localhost:5432/rag?sslmode=disable`
- `INGEST_INTERVAL` – when running the MCP server, re-fetch and re-ingest documents automatically every this duration (e.g. `24h`, `1h`). Default: `24h`. Set to `0` to disable auto ingest.
- `REDHAT_QUERY` – Red Hat KCS search query for ingest (default: `openshift rhel`).
- `REDHAT_ROWS` – number of Red Hat results to ingest (default: `20`).
- `GITLAB_TOKEN` – GitLab private token for the CEE gemini-cli-commands repo (required for [cee-data-engineering/gemini-cli-commands](https://gitlab.cee.redhat.com/cee-data-engineering/gemini-cli-commands)). Alternatively `GEMINI_CLI_COMMANDS_TOKEN`.
- `GITLAB_BASE_URL`, `GITLAB_PROJECT_PATH`, `GITLAB_REF` – Override GitLab API base URL, project path, and branch (default: `main`).
- Red Hat search base URL is built-in; override in code if needed.
- **`GOOGLE_CSE_KEY`** and **`GOOGLE_CSE_CX`** – When set, the app uses [Google Custom Search](https://developers.google.com/custom-search/v1/overview) to fetch live Google results when the Gemini API key is missing or embedding fails. Free tier: 100 queries/day.
- **`SEARX_URL`** – When no Gemini and no Google CSE key are set, the app uses a [SearX/SearXNG](https://docs.searxng.org/) instance for web search (no API key). Set `SEARX_URL` to use your own instance.

### 4. Build

```bash
cd rag-mcp-gemini
go mod tidy
go build -o rag-mcp-gemini .
```

## Run modes

- **Default (no flags)** – Starts the **MCP server** on stdio. Cursor or Claude Desktop can connect and use the `rag_query` tool. **Documents are re-ingested automatically** on startup and then every `INGEST_INTERVAL` (default 24h) so the knowledge base stays up to date without running `-ingest` manually.
- **`-http=:8080`** – Starts the **HTTP server** for the web UI and API (see [Web UI (NotebookLM-style)](#web-ui-notebooklm-style)). Mutually exclusive with default MCP mode. When used, the same automatic ingest runs in the background if `GOOGLE_API_KEY` is set.
- **`-ingest`** – Populates (or refreshes) the vector DB from Red Hat KCS and Gemini CLI docs, then exits. Use for one-off ingest or when you don’t run the MCP server.
- **`-query "..."`** – Runs the RAG pipeline once in the terminal and prints the answer, then exits.

## Usage

### MCP server (default)

Run the server so an MCP client (Cursor, Claude Desktop) can connect:

```bash
export GOOGLE_API_KEY="..."
export DATABASE_URL="postgres://rag:rag@localhost:5432/rag?sslmode=disable"
./rag-mcp-gemini
```

The process reads/writes JSON-RPC over stdin/stdout. Configure your client to run this binary (see below).

**Automatic ingest:** When the server starts, it runs an initial ingest (Red Hat KCS + Gemini CLI docs), then re-ingests every `INGEST_INTERVAL` (default `24h`). Set `INGEST_INTERVAL=0` to disable. No need to run `-ingest` manually when using the server.

**Exposed tool**

| Tool        | Description |
|------------|-------------|
| `rag_query` | Answer a question using the RAG knowledge base (Red Hat KCS, Gemini CLI). Input: `question` (string). Returns the generated answer plus optional context excerpt and sources (title, URL, source). |

### Ingest documents (manual or automatic)

When you run the **MCP server** (default), documents are **ingested automatically** on startup and then every 24 hours (or `INGEST_INTERVAL`). You do not need to run `-ingest` manually.

To **manually** populate or refresh the vector store (e.g. when not running the server, or for a one-off refresh):

```bash
./rag-mcp-gemini -ingest
```

Options:

- `-redhat-q` – Red Hat search query (default: `openshift rhel`)
- `-redhat-rows` – Number of Red Hat results to ingest (default: `20`)

Example for more OpenShift-focused content:

```bash
./rag-mcp-gemini -ingest -redhat-q="openshift issue" -redhat-rows=30
```

### Ask a question (RAG)

Run the full pipeline: embed query → search vector DB → build context → call Gemini:

```bash
./rag-mcp-gemini -query "How do I install Gemini CLI?"
./rag-mcp-gemini -query "What are common RHEL issues with VirtualBox?"
```

The program prints the retrieved context (excerpt) and the model’s answer.

---

## Web UI (NotebookLM-style)

A browser-based UI lets you see the knowledge base sources and ask questions with cited answers, similar to NotebookLM.

### Start the HTTP server

Set `GOOGLE_API_KEY` and `DATABASE_URL` (same as for MCP/CLI). Run at least one ingest (e.g. `./rag-mcp-gemini -ingest`) so the vector DB has data, or start the HTTP server with automatic ingest enabled (default: runs on startup and every 24h).

```bash
export GOOGLE_API_KEY="your-gemini-api-key"
export DATABASE_URL="postgres://rag:rag@localhost:5432/rag?sslmode=disable"
./rag-mcp-gemini -http=:8080
```

Open **http://localhost:8080** in your browser.

### What you get

- **Left sidebar** – “Knowledge base” list from **GET /api/sources**: unique sources (name, title, URL, chunk count) in the vector store.
- **Main area** – Chat-style Q&A: type a question, click **Ask**. The answer is shown with **Sources** (citation cards: title, URL, source) below, like NotebookLM.

### HTTP API

- **GET /api/sources** – Returns JSON list of unique sources: `[{ "source", "title", "url", "chunk_count" }, ...]`.
- **POST /api/ask** – Body: `{"question": "..."}`. Runs the same RAG pipeline as the MCP tool (retrieve → Gemini with context). Response: `{"answer": "...", "context_excerpt": "...", "sources": [{"title", "url", "source"}]}` or `{"error": "..."}` on failure.

CORS is enabled for `localhost` and `127.0.0.1` so the embedded UI works when opened from the same host. The web UI is served from the binary (embedded `web/`); no separate frontend build is required.

---

## Using with Cursor

1. Build the binary: `go build -o rag-mcp-gemini .`
2. In Cursor, open **Settings → MCP** (or **Cursor Settings → Features → MCP**).
3. Add a new MCP server. Example (adjust paths and ensure `GOOGLE_API_KEY` and `DATABASE_URL` are set in the environment Cursor uses):

**Option A – Cursor MCP config (e.g. `~/.cursor/mcp.json` or in-project `.cursor/mcp.json`):**

```json
{
  "mcpServers": {
    "rag-mcp-gemini": {
      "command": "/absolute/path/to/rag-mcp-gemini",
      "args": []
    }
  }
}
```

**Option B – If Cursor uses env from a script**, you can point to a wrapper:

```json
{
  "mcpServers": {
    "rag-mcp-gemini": {
      "command": "bash",
      "args": ["-c", "export GOOGLE_API_KEY='$GOOGLE_API_KEY' DATABASE_URL='$DATABASE_URL'; /path/to/rag-mcp-gemini"]
    }
  }
}
```

4. Restart Cursor (or reload MCP). The **rag_query** tool should appear. Ask things like: *“Use the rag_query tool to answer: How do I install Gemini CLI?”*

---

## Using with Claude Desktop

1. Build the binary: `go build -o rag-mcp-gemini .`
2. Edit Claude Desktop’s MCP config:
   - **macOS:** `~/Library/Application Support/Claude/claude_desktop_config.json`
   - **Windows:** `%APPDATA%\Claude\claude_desktop_config.json`
3. Add the server (use the full path to your binary and ensure env vars are set for the Claude Desktop process, or use a wrapper script):

```json
{
  "mcpServers": {
    "rag-mcp-gemini": {
      "command": "/absolute/path/to/rag-mcp-gemini",
      "args": []
    }
  }
}
```

4. Restart Claude Desktop. Use the **rag_query** tool (e.g. “Use rag_query to answer: What are common RHEL issues with VirtualBox?”).

---

## Architecture

- **`config`** – Loads `GOOGLE_API_KEY`, `DATABASE_URL`, and options (e.g. `TopK`).
- **`embedding`** – Calls the Gemini embedding API (REST) to turn text into vectors (e.g. `text-embedding-004`).
- **`vectorstore`** – Pgvector store: schema (e.g. `document_chunks` with `vector(768)`), insert, and similarity search (cosine).
- **`sources`** – Fetchers:
  - **Red Hat** – KCS/search API; maps each doc to a chunk (title + abstract/snippet).
  - **Gemini CLI** – Static snippets + optional live fetch of geminicli.com/docs.
  - **Gemini CLI commands (GitLab)** – CEE repo [cee-data-engineering/gemini-cli-commands](https://gitlab.cee.redhat.com/cee-data-engineering/gemini-cli-commands) via GitLab API; one chunk per file (`.md`, `.mdx`, `.sh`, etc.).
- **`mcp`** – MCP-style retrieval: embed user query → search vector DB → build a single context string from top‑k chunks.
- **`llm`** – Gemini generateContent (REST): sends system prompt + retrieved context + user question, returns the model reply.
- **`server`** – MCP server (stdio): registers the `rag_query` tool and runs the RAG pipeline (retriever + LLM) when the tool is invoked. Same package provides the HTTP API (`/api/sources`, `/api/ask`) and serves the embedded web UI when running with `-http`.

End-to-end flow:

1. **Ingest**: Fetch docs from Red Hat, Gemini CLI, and CEE gemini-cli-commands GitLab repo → split into chunks → embed with Gemini → insert into Pgvector.
2. **Query**: User question → embed → vector search → build context → Gemini generate with context + question → return answer.

## Embedding model

The code uses **`text-embedding-004`** with dimension **768**. If you switch to another model (e.g. `text-embedding-005`), ensure `vectorstore.EmbeddingDim` and the table definition match the model’s output size.

## License

Use and modify as needed for your project.
