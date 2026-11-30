# xhs-research-mcp

[![CI](https://github.com/Zinghxy/xhs-research-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/Zinghxy/xhs-research-mcp/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zinghxy/xhs-research-mcp)](https://github.com/Zinghxy/xhs-research-mcp/releases)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](./LICENSE)

**中文** | [English](./README_EN.md)

面向信息检索与深度调研场景的小红书 MCP / HTTP 本地服务。基于 Go + Headless Browser 实现，在完整保留原有 MCP 能力的基础上，重点针对**搜索召回率、评论信噪比、上下文体积、浏览器稳定性与只读安全隔离**做了系统重构。

---

## 为什么做这个项目

在实际用 AI Agent 检索小红书做攻略、避雷、选型或资料查证时，直接调用传统抓取脚本通常会遇到几个典型问题：

- **召回太浅**：单次搜索只抓第一屏约 20 条，容易漏掉长尾真实反馈和近期最新动态。
- **上下文浪费严重**：原始接口返回大量前端布局与埋点字段，单次调研极易打爆模型上下文；且原始 JSON 中 `nickname` 与 `nickName` 并存，Windows PowerShell 解析会直接报重复键错误。
- **评论有效信息被淹没**：评论区大量“蹲 / 求 / 111 / dd”水评占位，而作者追评补充和高赞楼中楼往往没有展开。
- **单次请求冷启动慢**：每次搜索或读详情都重新拉起浏览器，批量调研耗时高、停机容易留僵尸进程。
- **只读调研存在误写风险**：单纯做检索时，如果把发帖、评论、点赞、删除 Cookie 等写接口暴露给 Agent，很容易因误调用触发风控或数据丢失。
- **短文多图笔记难以核验**：很多关键信息（报价表、公告截图、流程图）都在图片里，直接读外链常受防盗链限制。

`xhs-research-mcp` 就是围绕这些问题设计的本地调研引擎。

---

## 核心特性

| 维度 | 传统单次抓取 | xhs-research-mcp |
| --- | --- | --- |
| 搜索召回 | 单关键词、仅首屏 ~20 条 | 滚动翻页（单次最高 80 条）+ 多关键词聚合 + 综合/最新双路召回（保留约 30% 最新帖配额） |
| 一键调研 | 手写多轮搜索 + 逐篇拉详情 | `/api/v1/research` 与 `research_topic` 一次完成召回、去重打分、批量深读与候选留存 |
| 输出结构 | 冗余字段多、`nickname`/`nickName` 冲突 | 默认无损精简结构（完整保留正文与图片链接），PowerShell 直接可解析，同时保留原始模式开关 |
| 评论抓取 | 易被水评刷屏、漏掉作者回复 | 优先展开作者追评与高赞楼层（支持万赞识别），作者回复置顶，保守过滤纯水评 |
| 图片核验 | 仅返回 CDN 外链 | 按需下载原图到本地工作区；严格校验 `xhscdn.com`（含重定向）、`os.OpenRoot` 防路径穿越、32 MiB 限制与 SHA-256 去重 |
| 运行性能 | 每次请求新建浏览器 | 常驻浏览器池 + 可重入租约 + 健康检查 + 10 分钟空闲自动回收 + 15m/30m 内存 TTL 缓存 |
| 账号安全 | 读写工具全部暴露 | 支持 `-readonly` / `XHS_READONLY=true`，在路由和 MCP 注册层彻底屏蔽所有写操作与删 Cookie 接口 |

---

## 整体架构

```text
  MCP Client / HTTP Client (curl, PowerShell, Agent)
                         │
                         ▼
         HTTP Router & MCP Server (Streamable HTTP)
               ├── -readonly / XHS_READONLY 写操作隔离
               ├── Legacy API (search / detail / list / profile)
               └── Research Engine
                     ├── Multi-Search (分页 + 多词 + 双路召回 + 广告/异常标记)
                     ├── Batch Detail (批量深读 + 作者追评优先 + 水评过滤)
                     ├── Compact Formatter (无损精简 / Markdown 输出)
                     └── Safe Image Downloader (xhscdn 白名单 + OpenRoot + SHA256 去重)
                         │
                         ▼
         Browser Pool (Lease + 健康检查 + 节流) + TTL Cache
```

---

## 快速开始

### 1. 获取程序

**方式 A：直接下载预编译包（推荐，无需安装 Go）**

前往 [GitHub Releases](https://github.com/Zinghxy/xhs-research-mcp/releases) 下载对应平台的可执行文件（支持 Windows amd64、macOS arm64/amd64、Linux amd64/arm64）。首次启动会自动下载并校验匹配的内置 Chromium，无需手动安装 Chrome。

**方式 B：从源码编译（需要 Go `1.27+`）**

```bash
git clone https://github.com/Zinghxy/xhs-research-mcp.git
cd xhs-research-mcp

# Linux / macOS
go build -ldflags "-s -w -X main.version=v1.0.0" -o xhs-research-mcp .

# Windows (PowerShell)
go build -ldflags "-s -w -X main.version=v1.0.0" -o xhs-research-mcp.exe .
```

### 2. 启动服务（推荐只读模式）

日常用于检索和调研时，强烈建议加上 `-readonly` 仅开放 11 个只读与登录工具：

```bash
# Linux / macOS
./xhs-research-mcp -readonly -port "127.0.0.1:18060"

# Windows (PowerShell)
.\xhs-research-mcp.exe -readonly -port "127.0.0.1:18060"
```

### 3. 登录状态检查与扫码登录

```bash
# 健康检查
curl -s http://127.0.0.1:18060/health

# 检查登录状态
curl -s http://127.0.0.1:18060/api/v1/login/status
```

若 `data.is_logged_in` 为 `false`，调用 `GET /api/v1/login/qrcode` 获取二维码 Base64，使用小红书 App 扫码登录；会话会自动保存到本地 `cookies.json`。

> 注意：不要在其他浏览器同时登录同一个小红书账号，也不要把 `cookies.json` 提交到任何代码仓库。

---

## 使用方式

### 方式一：接入 MCP 客户端

服务提供标准 Streamable HTTP MCP 端点：`http://127.0.0.1:18060/mcp`。

```json
{
  "mcpServers": {
    "xhs-research": {
      "url": "http://127.0.0.1:18060/mcp"
    }
  }
}
```

在 `-readonly` 模式下注册以下 **11 个只读工具**（完整模式共 22 个工具）：

| 工具名 | 说明 |
| --- | --- |
| `research_topic` | 一键主题调研：多关键词双路召回 + 精选 Top N 笔记深读 + 评论展开 + 可选短文原图落盘 |
| `search_feeds_multi` | 多关键词聚合搜索，支持综合/最新双路召回、跨词重合加权与去重 |
| `batch_get_feed_detail` | 批量读取指定笔记正文与评论，支持复用会话与按需下载原图 |
| `download_feed_images` | 安全下载指定笔记的高清原图到本地目录，便于多模态视觉核验 |
| `search_feeds` | 单关键词搜索（支持滚动翻页 `max_results`、`no_cache`、默认精简） |
| `get_feed_detail` | 单篇笔记详情（支持作者追评优先、水评过滤、默认精简） |
| `list_feeds` | 首页推荐流（默认精简） |
| `user_profile` / `get_my_profile` | 获取指定用户或当前账号主页 |
| `check_login_status` / `get_login_qrcode` | 登录状态检查与二维码获取 |

### 方式二：直接调用 HTTP API

**一键主题调研（curl）：**

```bash
curl -s -X POST http://127.0.0.1:18060/api/v1/research \
  -H "Content-Type: application/json" \
  -d '{
    "keywords": ["深圳 机械键盘 体验店", "深圳 机械键盘 避雷"],
    "top_n": 6,
    "load_all_comments": true,
    "click_more_replies": true,
    "download_short_desc_images": true
  }'
```

**Windows PowerShell（UTF-8 请求体，精简响应可直接解析）：**

```powershell
$base = 'http://127.0.0.1:18060'
$body = @{
  keywords = @('深圳 机械键盘 体验店', '深圳 机械键盘 避雷')
  top_n    = 6
  download_short_desc_images = $true
}
$json = $body | ConvertTo-Json -Depth 6
$res = Invoke-RestMethod "$base/api/v1/research" -Method Post `
  -ContentType 'application/json; charset=utf-8' `
  -Body ([Text.Encoding]::UTF8.GetBytes($json))
$res.data.items | Select-Object feed_id, @{n='title';e={$_.detail.title}}
```

完整接口参数与返回结构见 [docs/API.md](./docs/API.md)。

---

## 启动参数与环境变量

| 参数 / 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `-port` | `:18060` | 监听地址与端口，建议本地绑定 `127.0.0.1:18060` |
| `-headless` | `true` | 是否以无头模式运行浏览器 |
| `-readonly` / `XHS_READONLY` | `false` | 只读模式，彻底禁用发布、评论、点赞、收藏、通知写操作与删 Cookie |
| `-token` / `AUTH_TOKEN` | 空 | 可选 HTTP / MCP Bearer 鉴权 Token |
| `COOKIES_PATH` | `./cookies.json` | 自定义会话 Cookie 文件路径 |
| `XHS_MIN_DELAY_MS` | `800` | 浏览器池相邻请求最小随机间隔（毫秒） |
| `XHS_MAX_DELAY_MS` | `1500` | 浏览器池相邻请求最大随机间隔（毫秒） |
| `XHS_PROXY` | 空 | 可选代理地址（支持 HTTP / SOCKS5） |

---

## 开发与测试

```bash
# 运行全部无网络单元测试
go test -short ./...

# 静态检查
go vet ./...

# Linux / macOS 竞态测试
go test -race -short ./...

# Windows 竞态测试（避免默认链接器退出码异常）
go test -race -ldflags=-linkmode=external -short ./...
```

---

## 安全与使用说明

- **下载安全**：`download_feed_images` 仅允许从 `*.xhscdn.com` 拉取图片（包括所有 HTTP 重定向目标），通过 `os.OpenRoot` 限制写入路径在工作区安全目录内，校验真实文件头并限制单文件最大 32 MiB。
- **风控保护**：批量调研与详情抓取一旦检测到平台登录过期或风控验证，会立刻熔断短路并返回已抓取的部分结果和告警，不会继续高频重试。
- **合规声明**：本项目仅供个人学习、信息检索与技术研究使用，请合理控制请求频率并遵守目标平台服务条款。

---

## 致谢与协议

本项目基于 [xpzouying/xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp)（Apache License 2.0）进行二次开发与深度重构，在保留底层浏览器驱动、指纹一致性和基础操作能力之上，新增了浏览器会话池、TTL 缓存、翻页与多词双路召回、无损精简输出、评论清洗与作者回复优先、一键调研编排、安全原图下载及只读隔离模式。

遵循 [Apache License 2.0](./LICENSE) 开源协议。
