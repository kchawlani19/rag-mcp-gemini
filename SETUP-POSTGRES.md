# RAG-MCP-Gemini – PostgreSQL Setup (Step by Step)

Ye guide tumhare **rag-mcp-gemini** MCP project ke liye PostgreSQL + pgvector ka setup batati hai. Tumne jo basic postgres commands share kiye, unhi ke hisaab se steps likhe hain.

---

## Option A: System PostgreSQL use karke (jo tum already use kar rahe ho)

Agar tumhare system pe PostgreSQL already hai (`sudo -i -u postgres psql` se login ho jata hai), to ye steps follow karo.

### 1. Postgres prompt pe jao

```bash
sudo -i -u postgres psql
```

### 2. Naya user `rag` banao (password: `rag`)

```sql
CREATE USER rag WITH PASSWORD 'rag';
```

### 3. Database `rag` banao aur us user ko owner banao

```sql
CREATE DATABASE rag OWNER rag;
```

### 4. pgvector extension install karo

**Fedora / RHEL:**

```bash
# Postgres ke baahar, normal terminal me
sudo dnf install pgvector
```

Ya source se: [pgvector installation](https://github.com/pgvector/pgvector#installation).

**Important:** pgvector **extension** PostgreSQL ke andar enable karna padega (step 6). Pehle system pe library/package install karo.

### 5. `rag` database se connect karo

Postgres prompt pe:

```sql
\c rag
```

### 6. pgvector extension enable karo

```sql
CREATE EXTENSION IF NOT EXISTS vector;
```

Agar error aaye "extension vector does not exist", matlab pgvector package/library install nahi hai (step 4 dobara check karo).

### 7. Verify

```sql
\dt
\du
\l
```

`rag` database dikhna chahiye, `rag` user dikhna chahiye. Table abhi empty ho sakta hai; MCP app pehli run pe `document_chunks` table khud bana lega.

### 8. Connection string set karo

Tumhara app ye URL use karta hai (user `rag`, password `rag`, database `rag`):

```bash
export DATABASE_URL="postgres://rag:rag@localhost:5432/rag?sslmode=disable"
```

### 9. Gemini API key (optional for now)

Bina key ke bhi app start ho jayegi; lekin **ingest**, **-query** aur **rag_query** tab tak kaam nahi karenge jab tak key set nahi karoge.

```bash
# Optional – jab use karna ho to set karo
export GOOGLE_API_KEY="your-gemini-api-key"
```

### 10. Build aur run

```bash
cd /home/kchawlan/Downloads/rag-mcp-gemini
go mod tidy
go build -o rag-mcp-gemini .

# Pehli baar ingest (optional; server bhi ingest kar sakta hai)
./rag-mcp-gemini -ingest

# MCP server (Cursor/Claude ke liye)
./rag-mcp-gemini
```

---

## Option B: Docker/Podman se PostgreSQL + pgvector (sab kuch ek image me)

Agar system Postgres pe pgvector install karna mushkil ho, to ready-made image use karo:

```bash
# Podman (Fedora pe Docker Hub se pull karne ke liye docker.io/ zaroori hai)
podman run -d --name rag-pg \
  -e POSTGRES_USER=rag -e POSTGRES_PASSWORD=rag -e POSTGRES_DB=rag \
  -p 5432:5432 \
  docker.io/pgvector/pgvector:pg16
```

Ya Docker:

```bash
docker run -d --name rag-pg \
  -e POSTGRES_USER=rag -e POSTGRES_PASSWORD=rag -e POSTGRES_DB=rag \
  -p 5432:5432 \
  docker.io/pgvector/pgvector:pg16
```

Phir same env aur run:

```bash
export DATABASE_URL="postgres://rag:rag@localhost:5432/rag?sslmode=disable"
export GOOGLE_API_KEY="your-gemini-api-key"
./rag-mcp-gemini -ingest
./rag-mcp-gemini
```

---

## Quick reference – tumhare diye hue commands

| Kaam              | Command |
|-------------------|--------|
| Postgres prompt   | `sudo -i -u postgres psql` |
| List databases    | `\l` |
| Connect DB        | `\c rag` |
| List tables       | `\dt` |
| List users        | `\du` |
| Create user       | `CREATE USER rag WITH PASSWORD 'rag';` |
| Change password   | `ALTER USER rag WITH PASSWORD 'new_password';` |
| Create database   | `CREATE DATABASE rag OWNER rag;` |
| Enable pgvector   | `\c rag` then `CREATE EXTENSION IF NOT EXISTS vector;` |

---

## Cursor me MCP add karna

1. Binary build karo: `go build -o rag-mcp-gemini .`
2. Cursor → **Settings → MCP**
3. Config me add karo (path apna daalna):

```json
{
  "mcpServers": {
    "rag-mcp-gemini": {
      "command": "/home/kchawlan/Downloads/rag-mcp-gemini/rag-mcp-gemini",
      "args": []
    }
  }
}
```

4. Cursor ko **DATABASE_URL** chahiye (Gemini key optional). Agar Cursor env nahi dikhata to wrapper use karo:

```json
{
  "mcpServers": {
    "rag-mcp-gemini": {
      "command": "bash",
      "args": ["-c", "export GOOGLE_API_KEY='$GOOGLE_API_KEY' DATABASE_URL='$DATABASE_URL'; /home/kchawlan/Downloads/rag-mcp-gemini/rag-mcp-gemini"]
    }
  }
}
```

5. Cursor restart karo; **rag_query** tool dikhna chahiye.

---

Agar kisi step pe error aaye (jaise pgvector not found, connection refused), to exact error message bata dena, us hisaab se fix bata sakta hoon.
