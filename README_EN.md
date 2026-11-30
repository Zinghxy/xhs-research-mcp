# xhs-research-mcp

[![CI](https://github.com/Zinghxy/xhs-research-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/Zinghxy/xhs-research-mcp/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zinghxy/xhs-research-mcp)](https://github.com/Zinghxy/xhs-research-mcp/releases)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](./LICENSE)

[中文](./README.md) | **English**

A local Xiaohongshu (RedNote) MCP & HTTP server built in Go, engineered for high-recall research, lossless context compression, comment signal extraction, and read-only account safety.

---

## Highlights

- **One-Call Topic Research (`research_topic` / `POST /api/v1/research`)**: Multi-keyword dual recall (`综合` general + `最新` latest), cross-query deduplication, ~30% guaranteed fresh-post quota, promotion/anomaly flagging, and batch note + comment extraction in a single call.
- **Paginated Multi-Keyword Search**: Scrolls beyond the initial 20-item viewport (up to 80 items per query) across up to 8 keywords with overlap-weighted ranking.
- **Lossless Compact Output**: Preserves full note bodies and image URLs while removing redundant UI/tracking payload bloat; eliminates `nickname`/`nickName` key collisions in strict JSON parsers (e.g., Windows PowerShell).
- **Author-First Comment Strategy**: Prioritizes expanding author replies and high-like threads (including `万`-scale Chinese counts), floats author comments to the top, and conservatively filters low-signal filler comments.
- **Safe On-Demand Image Download**: Downloads original high-res note images locally for visual inspection, protected by strict `xhscdn.com` SSRF allowlisting (including redirects), `os.OpenRoot` path-traversal defense, 32 MiB cap, magic-byte sniffing, atomic `.part` writes, and SHA-256 deduplication.
- **Persistent Browser Pool & TTL Cache**: Reentrant lease lock, health checks, panic auto-recovery, 10-minute idle shutdown, configurable request pacing, and 15m/30m in-memory caching.
- **Read-Only Isolation (`-readonly` / `XHS_READONLY=true`)**: Disables all publish, comment, like, favorite, notification-write, and cookie-deletion endpoints at registration time, exposing only 11 read/login/research MCP tools.

---

## Quick Start

Download a prebuilt binary from [GitHub Releases](https://github.com/Zinghxy/xhs-research-mcp/releases) (Windows, macOS, Linux), or build from source (Go 1.27+):

```bash
git clone https://github.com/Zinghxy/xhs-research-mcp.git
cd xhs-research-mcp
go build -ldflags "-s -w -X main.version=v1.0.0" -o xhs-research-mcp .

# Start in recommended read-only mode
./xhs-research-mcp -readonly -port "127.0.0.1:18060"
```

Check health and login status:

```bash
curl -s http://127.0.0.1:18060/health
curl -s http://127.0.0.1:18060/api/v1/login/status
```

If not logged in, call `GET /api/v1/login/qrcode` and scan with the Xiaohongshu app. Session cookies are stored locally in `cookies.json`.

### MCP Configuration (Streamable HTTP)

```json
{
  "mcpServers": {
    "xhs-research": {
      "url": "http://127.0.0.1:18060/mcp"
    }
  }
}
```

### Example Research Request

```bash
curl -s -X POST http://127.0.0.1:18060/api/v1/research \
  -H "Content-Type: application/json" \
  -d '{
    "keywords": ["tokyo ramen hidden gems", "tokyo ramen avoid"],
    "top_n": 6,
    "load_all_comments": true,
    "click_more_replies": true,
    "download_short_desc_images": true
  }'
```

See [docs/API.md](./docs/API.md) for full HTTP endpoint and MCP parameter documentation.

---

## Testing

```bash
go test -short ./...
go vet ./...
go test -race -short ./...
```

On Windows, run race tests with `-ldflags=-linkmode=external`:

```powershell
go test -race -ldflags=-linkmode=external -short ./...
```

---

## Acknowledgements & License

Derived from [xpzouying/xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp) (Apache License 2.0), extended with a persistent browser session pool, TTL caching, paginated dual-recall research workflows, lossless compact serialization, author-prioritized comment extraction, safe local image downloads, and read-only mode.

Licensed under the [Apache License 2.0](./LICENSE). For personal research and educational use only.
