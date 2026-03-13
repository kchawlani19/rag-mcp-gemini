# RAG-MCP-Gemini – Pure Steps (Start to Finish)

Ye file **ek hi flow** me sab steps deti hai: PostgreSQL → build → run → Cursor me use.

---

## Step 1: Prerequisites check

Terminal me ye confirm karo:

```bash
go version    # Go 1.24+ hona chahiye
podman --version   # ya docker --version
```

Agar Go nahi hai: `sudo dnf install golang` (Fedora). Podman usually Fedora pe already hota hai.

---

## Step 2: PostgreSQL + pgvector start karo (Podman)

Pehle purana container hatao (agar pehle run kiya tha):

```bash
podman rm -f rag-pg 2>/dev/null
```

Phir Postgres + pgvector start karo (Fedora pe **docker.io/** zaroori hai):

```bash
podman run -d --name rag-pg \
  -e POSTGRES_USER=rag -e POSTGRES_PASSWORD=rag -e POSTGRES_DB=rag \
  -p 5432:5432 \
  docker.io/pgvector/pgvector:pg16
```

Verify: container chal raha ho:

```bash
podman ps
```

`rag-pg` dikhna chahiye, status Up.

---

## Step 3: Project directory me jao aur env set karo

```bash
cd /home/kchawlan/Downloads/rag-mcp-gemini
```

Database URL set karo (ye **zaroori** hai):

```bash
export DATABASE_URL="postgres://rag:rag@localhost:5432/rag?sslmode=disable"
```

Gemini key **optional** hai. Bina key ke server chal jayega, lekin ingest aur rag_query kaam nahi karenge. Jab use karna ho:

```bash
export GOOGLE_API_KEY="your-gemini-api-key"
```

---

## Step 4: Build karo

```bash
go mod tidy
go build -o rag-mcp-gemini .
```

Koi error nahi aana chahiye. Binary `./rag-mcp-gemini` ban jayega.

---

## Step 5: (Optional) Pehli baar data bharo – ingest

**Sirf tab chalao jab `GOOGLE_API_KEY` set ho.** Nahi to skip karo.

```bash
./rag-mcp-gemini -ingest
```

Ye Red Hat KCS aur Gemini CLI docs fetch karke vector DB me daal deta hai. Complete hone ke baad exit ho jayega.

---

## Step 6: MCP server run karo (terminal me test)

Same terminal me (jahan `DATABASE_URL` set hai):

```bash
./rag-mcp-gemini
```

Koi error nahi aana chahiye; process chal rahi rahegi (stdio pe listen). Ye Cursor/Claude ke liye MCP server hai. Test ke liye 5–10 sec chalao, phir **Ctrl+C** se band karo.

---

## Step 7: Cursor me MCP add karo

1. Cursor kholo → **Settings** (Ctrl+,) → **MCP** (ya **Features → MCP**).
2. MCP config file kholo (e.g. `~/.cursor/mcp.json` ya in-project `.cursor/mcp.json`).
3. Andar **sirf ye** block add karo (path apna ho to change karo):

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

Agar Cursor ko env vars nahi milte (DATABASE_URL), to **wrapper** use karo:

```json
{
  "mcpServers": {
    "rag-mcp-gemini": {
      "command": "bash",
      "args": [
        "-c",
        "export DATABASE_URL='postgres://rag:rag@localhost:5432/rag?sslmode=disable'; /home/kchawlan/Downloads/rag-mcp-gemini/rag-mcp-gemini"
      ]
    }
  }
}
```

Gemini use karna ho to wrapper me ye bhi add karo: `export GOOGLE_API_KEY='your-key';` (DATABASE_URL ke saath).

4. Config save karo. Cursor **restart** karo (ya MCP reload).

---

## Step 8: Cursor me use karo

1. Koi project/chat kholo.
2. **rag_query** tool Cursor ke tools me dikhna chahiye.
3. Chat me likho, jaise:  
   **"Use the rag_query tool to answer: How do I install Gemini CLI?"**  
   ya  
   **"rag_query se poocho: What are common RHEL issues with VirtualBox?"**

Agar **GOOGLE_API_KEY** set nahi hai to rag_query run hote waqt error dega (expected). Key set karke server restart karoge to answer aayega.

---

## Web UI (browser)

```bash
export DATABASE_URL="postgres://rag:rag@localhost:5432/rag?sslmode=disable"
# Optional: export GOOGLE_API_KEY="..." for ask to work
./rag-mcp-gemini -http=:8080
```

Phir browser me kholo: **http://localhost:8080**. Left sidebar me sources, beech me question type karke Ask → answer + cited sources.

---

## Quick reference – daily use

| Kaam | Command |
|------|--------|
| Postgres start (agar band ho) | `podman start rag-pg` |
| Postgres stop | `podman stop rag-pg` |
| App run (same terminal, env ke saath) | `cd /home/kchawlan/Downloads/rag-mcp-gemini` then `export DATABASE_URL="postgres://rag:rag@localhost:5432/rag?sslmode=disable"` then `./rag-mcp-gemini` |
| **Web UI** | `./rag-mcp-gemini -http=:8080` then open http://localhost:8080 |
| Sirf ingest refresh | `./rag-mcp-gemini -ingest` |
| Terminal se ek question | `./rag-mcp-gemini -query "How do I install Gemini CLI?"` |

---

## Agar error aaye

- **Connection refused / could not connect**  
  → `podman ps` se check karo `rag-pg` chal raha hai. Start karo: `podman start rag-pg`. Port 5432 koi aur use to nahi kar raha check karo.

- **GOOGLE_API_KEY not set**  
  → Ye warning hai; app chalegi. Ingest/rag_query ke liye key set karo.

- **manifest unknown / Repo not found** (image pull)  
  → Image hamesha **docker.io/pgvector/pgvector:pg16** use karo (Step 2 me diya hai).

- **rag_query tool nahi dikh raha**  
  → Cursor restart karo. MCP config me path sahi hai confirm karo. Binary run ho raha hai (Step 4) confirm karo.

Iske baad bhi koi step fail ho to exact error message bata dena.
