# xhs-research-mcp

[![CI](https://github.com/Zinghxy/xhs-research-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/Zinghxy/xhs-research-mcp/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zinghxy/xhs-research-mcp)](https://github.com/Zinghxy/xhs-research-mcp/releases)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](./LICENSE)

[中文](./README.md) | **English**

A local Xiaohongshu (RedNote) search and note-reading server built on [xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp), exposing both MCP (Streamable HTTP) and HTTP APIs.

## Features

- **Paginated & Multi-Keyword Search**: Single-keyword search scrolls up to 80 items; multi-keyword search queries both general (`综合`) and latest (`最新`) sort orders (up to 60 items per query), deduplicates posts, and reserves up to ~30% of slots for latest-sort matches when available.
- **Combined Search & Detail Workflow**: `POST /api/v1/research` (`research_topic`) runs multi-keyword search, ranks candidates, fetches details and comments for top N posts, and returns the remaining candidates in one call.
- **Compact Responses**: Strips redundant frontend metadata while keeping full note bodies, image URLs, and key engagement/comment fields, avoiding `nickname`/`nickName` key collisions in strict JSON parsers such as PowerShell. Raw output remains available via `raw: true` / `compact: false`.
- **Comment Cleanup**: Prioritizes expanding author replies and high-like threads (including `万`-scale counts), puts author replies first, and filters short filler comments by default (`filter_noise_comments: false` to disable).
- **Local Image Download**: Downloads original images from `*.xhscdn.com` (including redirects) into `downloads/images/` with a 32 MiB per-file limit, path traversal checks (`os.OpenRoot`), and SHA-256 deduplication.
- **Reused Browser Instance & TTL Cache**: Serially reuses a single browser instance across requests (auto-closed after 10 minutes idle, recreated on failure), caches search results for 15m and details for 30m (`no_cache: true` to bypass), and stops batch loops on login or verification blocks.
- **Read-Only Mode**: `-readonly` or `XHS_READONLY=true` omits all publish, comment, like, favorite, notification-write, and cookie-deletion routes/tools, registering only 11 read and login tools.

## Quick Start

Download a prebuilt archive from [Releases](https://github.com/Zinghxy/xhs-research-mcp/releases) (includes `xhs-research-mcp` and `xhs-login` for Windows, macOS, and Linux), run via [docker-compose.yml](./docker-compose.yml), or build from source (Go 1.27+):

```bash
git clone https://github.com/Zinghxy/xhs-research-mcp.git
cd xhs-research-mcp
go build -ldflags "-s -w -X main.version=v1.0.1" -o xhs-research-mcp .

# Start in read-only mode
./xhs-research-mcp -readonly -port "127.0.0.1:18060"
```

Check health and login status:

```bash
curl -s http://127.0.0.1:18060/health
curl -s http://127.0.0.1:18060/api/v1/login/status
```

If not logged in, call `GET /api/v1/login/qrcode` and scan with the Xiaohongshu app (or run `xhs-login` on a desktop machine). Cookies are saved locally to `cookies.json`.

### MCP Client Setup

Endpoint: `http://127.0.0.1:18060/mcp` (Streamable HTTP).

```json
{
  "mcpServers": {
    "xhs-research": {
      "url": "http://127.0.0.1:18060/mcp"
    }
  }
}
```

Claude Code CLI:

```bash
claude mcp add --transport http xhs-research http://127.0.0.1:18060/mcp
```

### Example Request

```bash
curl -s -X POST http://127.0.0.1:18060/api/v1/research \
  -H "Content-Type: application/json" \
  -d '{
    "keywords": ["tokyo ramen", "tokyo ramen avoid"],
    "top_n": 5,
    "load_all_comments": true,
    "click_more_replies": true
  }'
```

Full HTTP and MCP parameter reference: [docs/API.md](./docs/API.md).

## Testing

```bash
go test -short ./...
go vet ./...
go test -race -short ./...                              # Linux / macOS
go test -race -ldflags=-linkmode=external -short ./...  # Windows
```

## License

Modified from [xpzouying/xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp) and licensed under the [Apache License 2.0](./LICENSE). For personal research and study only.
