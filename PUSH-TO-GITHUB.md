# Push this project to GitHub

## 1. Create a new repo on GitHub

1. Go to **https://github.com/new**
2. Repository name: e.g. **rag-mcp-gemini**
3. Choose **Public** (or Private)
4. Do **not** check "Add a README" (you already have one)
5. Click **Create repository**

## 2. Add remote and push

From your project folder, run (replace `YOUR_USERNAME` with your GitHub username):

```bash
cd /home/kchawlan/Downloads/rag-mcp-gemini

git remote add origin https://github.com/YOUR_USERNAME/rag-mcp-gemini.git
git push -u origin main
```

If your branch is still named `master`:

```bash
git push -u origin master
```

## 3. If you use SSH

```bash
git remote add origin git@github.com:YOUR_USERNAME/rag-mcp-gemini.git
git push -u origin main
```

---

Git will ask for your GitHub username and password. For HTTPS, use a **Personal Access Token** instead of your account password (Settings → Developer settings → Personal access tokens).
