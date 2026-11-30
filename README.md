# xhs-research-mcp

[![CI](https://github.com/Zinghxy/xhs-research-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/Zinghxy/xhs-research-mcp/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zinghxy/xhs-research-mcp)](https://github.com/Zinghxy/xhs-research-mcp/releases)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](./LICENSE)

**中文** | [English](./README_EN.md)

基于 [xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp) 二次开发的小红书检索工具，支持多关键词搜索、批量读取笔记和评论、下载原图，提供 MCP（Streamable HTTP）和 HTTP 接口。

## 功能概览

- **搜索翻页与多关键词聚合**：单次搜索支持滚动翻页（最高 80 条）；多关键词接口支持同时按「综合」和「最新」排序搜索（单次查询上限 60 条），自动去重并按匹配度与互动量排序，在候选足够时为「最新」结果预留一部分配额（最多约 30%）。
- **自动搜索并读取笔记**：`/api/v1/research`（MCP 工具 `research_topic`）把多词搜索、筛选和批量读正文/评论合并为一次请求，返回精选笔记详情和其余候选列表。
- **精简返回字段**：默认只保留正文、图片链接和主要互动/评论字段，去掉前端冗余数据，同时避免原始响应里 `nickname` 与 `nickName` 导致的 PowerShell 重复键报错；需要完整原始结构时可传 `raw: true` 或 `compact: false`。
- **评论整理**：展开二级回复时优先展开作者回复和高赞评论（含「万」赞计数），将作者回复排在前面，并默认过滤「蹲」「求」「111」等简短水评（可用 `filter_noise_comments: false` 关闭）。
- **下载原图到本地**：提供独立的图片下载接口，仅允许 `*.xhscdn.com` 域名（含重定向），单文件限制 32 MiB，目录限定在 `downloads/images/` 内，并按内容 SHA-256 去重，方便查看短正文笔记里的截图或表格。
- **串行复用浏览器与内存缓存**：多个请求串行复用同一个常驻浏览器实例（空闲 10 分钟自动关闭，异常自动重建），内置搜索 15 分钟 / 详情 30 分钟内存缓存；遇到登录过期或验证拦截时停止继续抓取并返回已有结果。
- **只读模式**：传入 `-readonly` 或设置 `XHS_READONLY=true` 后，不注册发布、评论、点赞、收藏、通知写操作及删除 Cookie 接口，仅开放 11 个只读和登录工具。

## 安装与运行

### 方式一：下载预编译包（推荐）

从 [Releases](https://github.com/Zinghxy/xhs-research-mcp/releases) 下载对应系统的压缩包（Windows amd64、macOS arm64/amd64、Linux amd64/arm64），内含主程序 `xhs-research-mcp` 与扫码登录工具 `xhs-login`。首次运行会自动下载匹配的内置 Chromium。

```bash
# Linux / macOS（推荐日常检索使用只读模式）
./xhs-research-mcp -readonly -port "127.0.0.1:18060"

# Windows PowerShell
.\xhs-research-mcp.exe -readonly -port "127.0.0.1:18060"
```

### 方式二：Docker Compose

仓库内置了 [docker-compose.yml](./docker-compose.yml)，镜像托管在 GHCR（默认启用 `XHS_READONLY=true`）：

```bash
mkdir -p data downloads
docker compose up -d
```

### 方式三：从源码编译（需要 Go 1.27+）

```bash
git clone https://github.com/Zinghxy/xhs-research-mcp.git
cd xhs-research-mcp
go build -ldflags "-s -w -X main.version=v1.0.1" -o xhs-research-mcp .
```

### 登录账号

启动服务后检查登录态：

```bash
curl -s http://127.0.0.1:18060/health
curl -s http://127.0.0.1:18060/api/v1/login/status
```

未登录时可任选一种方式完成扫码（会话保存在本地 `cookies.json`）：
- 调用 `GET /api/v1/login/qrcode` 获取 Base64 二维码，用小红书 App 扫码；
- 或直接运行压缩包里的 `xhs-login`（需桌面图形环境）。

> 请勿把 `cookies.json` 提交到代码仓库，也尽量避免在其他浏览器同时登录同一账号。

## 接入 MCP 客户端

MCP 端点地址：`http://127.0.0.1:18060/mcp`（Streamable HTTP）。

<details>
<summary><b>Cursor</b>（<code>.cursor/mcp.json</code>）</summary>

```json
{
  "mcpServers": {
    "xhs-research": {
      "url": "http://127.0.0.1:18060/mcp"
    }
  }
}
```

</details>

<details>
<summary><b>VS Code</b>（<code>.vscode/mcp.json</code>）</summary>

```json
{
  "servers": {
    "xhs-research": {
      "type": "http",
      "url": "http://127.0.0.1:18060/mcp"
    }
  }
}
```

</details>

<details>
<summary><b>Claude Code</b>（命令行一键添加）</summary>

```bash
claude mcp add --transport http xhs-research http://127.0.0.1:18060/mcp
```

</details>

<details>
<summary><b>Cherry Studio / 其他支持 Streamable HTTP 的客户端</b></summary>

1. 打开「设置 → MCP 服务器 → 添加服务器」；
2. 类型选择 **Streamable HTTP**；
3. URL 填写 `http://127.0.0.1:18060/mcp` 并保存启用。

</details>

`-readonly` 模式下注册以下 **11 个工具**（非只读模式包含全部 22 个读写工具）：

| 工具名 | 说明 |
| --- | --- |
| `research_topic` | 多关键词搜索并自动读取前 N 篇笔记正文与评论 |
| `search_feeds_multi` | 多关键词聚合搜索，支持综合/最新排序与去重 |
| `batch_get_feed_detail` | 批量读取指定笔记详情和评论，可选下载原图 |
| `download_feed_images` | 下载指定笔记的原图到 `downloads/images/` |
| `search_feeds` | 单关键词搜索（支持 `max_results` 翻页与 `no_cache`） |
| `get_feed_detail` | 读取单篇笔记详情与评论 |
| `list_feeds` | 获取首页推荐列表 |
| `user_profile` / `get_my_profile` | 获取用户主页或当前账号主页 |
| `check_login_status` / `get_login_qrcode` | 检查登录态与获取扫码二维码 |

## HTTP 接口示例

### 自动搜索并读取笔记

```bash
curl -s -X POST http://127.0.0.1:18060/api/v1/research \
  -H "Content-Type: application/json" \
  -d '{
    "keywords": ["深圳 机械键盘 体验店", "深圳 机械键盘 避雷"],
    "top_n": 5,
    "load_all_comments": true,
    "click_more_replies": true,
    "download_short_desc_images": true
  }'
```

Windows PowerShell（中文 JSON 需传 UTF-8 字节）：

```powershell
$base = 'http://127.0.0.1:18060'
$body = @{
  keywords = @('深圳 机械键盘 体验店', '深圳 机械键盘 避雷')
  top_n    = 5
}
$json = $body | ConvertTo-Json -Depth 6
$res = Invoke-RestMethod "$base/api/v1/research" -Method Post `
  -ContentType 'application/json; charset=utf-8' `
  -Body ([Text.Encoding]::UTF8.GetBytes($json))
$res.data.items | Select-Object feed_id, @{n='title';e={$_.detail.title}}
```

精简返回结构示例（节选）：

```json
{
  "success": true,
  "data": {
    "items": [
      {
        "feed_id": "66f1a2b3000000001e00abcd",
        "detail": {
          "title": "深圳三家机械键盘实体店实测对比",
          "desc": "周末把南山和福田三家店都逛了一遍...",
          "author": "示例作者",
          "likes": 342,
          "collects": 518,
          "comments_count": 46,
          "image_count": 6,
          "images": ["https://sns-webpic-qc.xhscdn.com/..."],
          "short_desc_hint": false,
          "filtered_noise_count": 9,
          "comments": [
            {
              "author": "示例作者",
              "is_author": true,
              "content": "补充一下，周日下午去人比较多，建议上午去试轴。",
              "likes": 28
            }
          ]
        }
      }
    ],
    "other_candidates": [
      {
        "id": "66f1c4d5000000001a00ef01",
        "title": "外设店试轴踩坑记录",
        "matched_keywords": ["深圳 机械键盘 避雷"],
        "recall_sources": ["综合", "最新"],
        "score": 8.74
      }
    ]
  }
}
```

完整接口参数与字段说明见 [docs/API.md](./docs/API.md)。

## 启动参数与环境变量

| 参数 / 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `-port` | `:18060` | 监听地址和端口 |
| `-headless` | `true` | 无头模式运行浏览器 |
| `-readonly` / `XHS_READONLY` | `false` | 只读模式，不注册写操作与删 Cookie 接口 |
| `-token` / `AUTH_TOKEN` | 空 | 可选 Bearer Token 鉴权 |
| `COOKIES_PATH` | `./cookies.json` | 会话 Cookie 文件路径 |
| `XHS_MIN_DELAY_MS` | `800` | 相邻请求最小间隔（毫秒） |
| `XHS_MAX_DELAY_MS` | `1500` | 相邻请求最大间隔（毫秒） |
| `XHS_PROXY` | 空 | 代理地址（HTTP / SOCKS5） |

## 测试与开发

```bash
go test -short ./...
go vet ./...
go test -race -short ./...                                  # Linux / macOS
go test -race -ldflags=-linkmode=external -short ./...      # Windows
```

## 说明与开源协议

本项目基于 [xpzouying/xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp)（Apache License 2.0）修改，遵循 [Apache License 2.0](./LICENSE) 协议。仅用于个人学习与信息检索，请控制请求频率并遵守平台相关规定。
