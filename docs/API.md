# API 参考文档

默认监听地址：`http://127.0.0.1:18060`
MCP 端点（Streamable HTTP）：`http://127.0.0.1:18060/mcp`

启动时设置 `-token` 或 `AUTH_TOKEN` 后，所有 `/api/v1/*` 与 `/mcp` 请求均需携带 `Authorization: Bearer <token>`。

---

## 检索与批量读取接口

以下 4 个接口默认返回精简字段，均在 `-readonly` 模式下可用。参数校验失败返回 `400`，抓取或运行时错误返回 `500`。

### 1. 自动搜索并读取笔记：`POST /api/v1/research`

对应 MCP 工具：`research_topic`

执行多关键词搜索、去重评分后，自动读取前 N 篇笔记的正文和评论，并把其余候选放在 `other_candidates` 中返回。

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `keywords` | `string[]` | 是 | - | 关键词列表（1–6 个） |
| `filters` | `object` | 否 | `{}` | 筛选条件（`sort_by` / `note_type` / `publish_time` / `search_scope` / `location`） |
| `dual_recall` | `bool` | 否 | `true` | 是否同时按「综合」和「最新」排序搜索 |
| `max_per_query` | `int` | 否 | `20` | 单次搜索条数上限（最高 60） |
| `top_n` | `int` | 否 | `8` | 自动读取详情的笔记数（最高 15） |
| `load_all_comments` | `bool` | 否 | `true` | 是否滚动加载更多一级评论 |
| `max_comments_per_note` | `int` | 否 | `25` | 单篇笔记加载的一级评论上限（最高 500） |
| `click_more_replies` | `bool` | 否 | `true` | 是否展开楼中楼子回复（自动优先展开作者与高赞楼层） |
| `download_short_desc_images` | `bool` | 否 | `false` | 为短正文多图笔记（`short_desc_hint=true`）自动下载原图到本地 |
| `format` | `string` | 否 | `"json"` | 返回格式：`json` 或 `markdown` |
| `no_cache` | `bool` | 否 | `false` | 跳过内存缓存 |

返回字段（`format: "json"`）：
- `items`：已读取的笔记列表（含 `feed_id`、`detail`、`image_error`、`error`）
- `other_candidates`：未进入前 N 篇的其余去重候选
- `warnings` / `warning`：搜索或详情阶段的告警（遇到登录过期或验证拦截会停止继续抓取并返回已有结果）

---

### 2. 多关键词聚合搜索：`POST /api/v1/feeds/search/multi`

对应 MCP 工具：`search_feeds_multi`

先筛选候选，再决定读取哪几篇详情。

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `keywords` | `string[]` | 是 | - | 关键词列表（1–8 个） |
| `filters` | `object` | 否 | `{}` | 同单次搜索筛选条件 |
| `dual_recall` | `bool` | 否 | `false` | 开启后同时按综合与最新排序搜索 |
| `max_per_query` | `int` | 否 | `20` | 单次搜索条数上限（最高 60） |
| `limit` | `int` | 否 | `40` | 汇总返回条数上限（最高 960） |
| `compact` | `bool` | 否 | `true` | 是否返回精简字段（`false` 返回原始结构并附带评分与标签） |
| `no_cache` | `bool` | 否 | `false` | 跳过缓存 |

每条候选附带 `matched_keywords`（命中关键词）、`recall_sources`（来源排序）、`quality_flags`（如 `possible_promotion`、`unusual_engagement`、`empty_title`）和 `score`。当开启 `dual_recall` 时，若「最新」排序的候选数量充足，会在返回列表里为它们保留最多约 30% 的位置。

---

### 3. 批量读取笔记详情：`POST /api/v1/feeds/detail/batch`

对应 MCP 工具：`batch_get_feed_detail`

在同一次浏览器租约内顺序读取多篇笔记详情。

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `items` | `object[]` | 是 | - | 目标列表（1–20 条），每项含 `feed_id` 和 `xsec_token` |
| `load_all_comments` | `bool` | 否 | `false` | 是否滚动加载更多评论 |
| `comment_config` | `object` | 否 | 默认配置 | 可选 `click_more_replies`、`max_replies_threshold`、`max_comment_items`、`scroll_speed`、`prioritize_author_replies` |
| `filter_noise_comments` | `bool` | 否 | `true` | 过滤简短水评并返回 `filtered_noise_count` |
| `download_images` | `bool` | 否 | `false` | 是否下载该篇笔记原图 |
| `image_output_dir` | `string` | 否 | `downloads/images/<feed_id>` | 下载目录（限制在 `downloads/images/` 内） |
| `compact` | `bool` | 否 | `true` | 是否返回精简字段 |
| `no_cache` | `bool` | 否 | `false` | 跳过缓存 |

正文抓取成功但部分图片下载失败时，错误信息记录在 `image_error` 字段，不会覆盖笔记级的 `error`。

---

### 4. 下载笔记原图：`POST /api/v1/feeds/images/download`

对应 MCP 工具：`download_feed_images`

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `feed_id` | `string` | 是 | - | 笔记 ID（1–80 位字母、数字、下划线或连字符） |
| `image_urls` | `string[]` | 否 | - | 原图链接列表（与 `xsec_token` 二选一） |
| `xsec_token` | `string` | 否 | - | 未传 `image_urls` 时自动读取笔记详情提取图片链接 |
| `max_images` | `int` | 否 | `9` | 最多下载张数（最高 80） |
| `output_dir` | `string` | 否 | `downloads/images/<feed_id>` | 输出目录（限制在 `downloads/images/` 内） |

下载限制：仅允许 `*.xhscdn.com` 域名（含重定向）、通过 `os.OpenRoot` 防路径穿越、单文件最大 32 MiB、根据文件头识别图片后缀、先写 `.part` 临时文件再重命名，并按内容 SHA-256 去重。

---

## 基础接口

| 方法与路径 | 说明 | 补充选项 |
| --- | --- | --- |
| `GET /health` | 健康检查 | - |
| `GET /api/v1/login/status` | 检查登录态与当前账号 | 复用浏览器实例 |
| `GET /api/v1/login/qrcode` | 获取扫码登录二维码 | 扫码成功后重置浏览器实例与缓存 |
| `GET /api/v1/feeds/list` | 首页推荐流 | 支持 `?compact=true` |
| `GET/POST /api/v1/feeds/search` | 单关键词搜索 | 支持 `max_results`（默认 20，最高 80）、`compact`、`no_cache` |
| `POST /api/v1/feeds/detail` | 单篇笔记详情 | 支持 `compact`、`no_cache`、`filter_noise_comments`、`prioritize_author_replies` |
| `POST /api/v1/user/profile` | 指定用户主页 | 复用浏览器实例 |
| `GET /api/v1/user/me` | 当前账号主页 | 复用浏览器实例 |

### 写操作接口（仅非 `-readonly` 模式注册）

- `DELETE /api/v1/login/cookies`
- `POST /api/v1/publish`、`POST /api/v1/publish_video`
- `POST /api/v1/feeds/comment`、`POST /api/v1/feeds/comment/reply`
- `POST /api/v1/feeds/like`、`POST /api/v1/feeds/favorite`
- `GET /api/v1/notifications/unread`、`GET/POST /api/v1/notifications/list`、`POST /api/v1/notifications/reply`、`POST /api/v1/notifications/like`
