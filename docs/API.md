# API 参考文档

默认监听地址：`http://127.0.0.1:18060`
MCP 端点（Streamable HTTP）：`http://127.0.0.1:18060/mcp`

当启动时设置了 `-token` 或 `AUTH_TOKEN`，所有 `/api/v1/*` 与 `/mcp` 请求均需携带 `Authorization: Bearer <token>`。

---

## 调研与检索接口（推荐）

以下 4 个接口默认返回无损精简结构，均在 `-readonly` 模式下可用。参数校验失败返回 `400`，抓取/运行时错误返回 `500`。

### 1. 一键主题调研：`POST /api/v1/research`

对应 MCP 工具：`research_topic`

自动完成多关键词双路召回、去重评分、Top N 笔记批量深读（含评论展开、作者回复优先与水评过滤），并保留其余候选列表。

**请求参数：**

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `keywords` | `string[]` | 是 | - | 关键词列表（1–6 个） |
| `filters` | `object` | 否 | `{}` | 筛选条件（`sort_by` / `note_type` / `publish_time` / `search_scope` / `location`） |
| `dual_recall` | `bool` | 否 | `true` | 是否同时执行「综合」与「最新」双路召回 |
| `max_per_query` | `int` | 否 | `20` | 单次查询翻页上限（最高 80） |
| `top_n` | `int` | 否 | `8` | 自动深读的精选笔记数（最高 15） |
| `load_all_comments` | `bool` | 否 | `true` | 是否滚动加载更多一级评论 |
| `max_comments_per_note` | `int` | 否 | `25` | 单篇笔记加载的一级评论上限（最高 500） |
| `click_more_replies` | `bool` | 否 | `true` | 是否展开楼中楼子回复（自动开启作者追评与高赞优先） |
| `download_short_desc_images` | `bool` | 否 | `false` | 为短正文多图笔记（`short_desc_hint=true`）自动下载原图到本地 |
| `format` | `string` | 否 | `"json"` | 返回格式：`json` 或 `markdown` |
| `no_cache` | `bool` | 否 | `false` | 跳过内存缓存强制实时抓取 |

**返回结构（`format: "json"`）：**
- `items`：已深读的笔记数组（包含 `feed_id`、`detail`、`image_error`、`error`）
- `other_candidates`：未进入 Top N 但值得备选的其他去重笔记列表
- `warnings` / `warning`：召回阶段或深读阶段的告警（如触发风控/登录拦截会立刻短路并返回已有结果）

---

### 2. 多关键词聚合搜索：`POST /api/v1/feeds/search/multi`

对应 MCP 工具：`search_feeds_multi`

先广撒网筛候选，再自主决定深读哪几篇。

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `keywords` | `string[]` | 是 | - | 关键词列表（1–8 个） |
| `filters` | `object` | 否 | `{}` | 同单次搜索筛选条件 |
| `dual_recall` | `bool` | 否 | `false` | 开启后同时检索综合与最新排序 |
| `max_per_query` | `int` | 否 | `20` | 单次查询条数上限（最高 80） |
| `limit` | `int` | 否 | `40` | 汇总返回条数上限（最高 120） |
| `compact` | `bool` | 否 | `true` | 返回精简结构（`false` 返回原始对象并附加评分与召回标签） |
| `no_cache` | `bool` | 否 | `false` | 跳过缓存 |

每条候选结果包含 `matched_keywords`（命中词）、`recall_sources`（召回来源）、`quality_flags`（如 `possible_promotion`、`unusual_engagement`、`empty_title`）与 `score`。

---

### 3. 批量读取笔记详情：`POST /api/v1/feeds/detail/batch`

对应 MCP 工具：`batch_get_feed_detail`

在单个浏览器会话租约内顺序读取多篇笔记，避免反复冷启动浏览器。

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `items` | `object[]` | 是 | - | 目标列表（1–20 条），每项含 `feed_id` 与 `xsec_token` |
| `load_all_comments` | `bool` | 否 | `false` | 是否滚动加载更多评论 |
| `comment_config` | `object` | 否 | 默认配置 | 可配置 `click_more_replies`、`max_replies_threshold`、`max_comment_items`、`scroll_speed`、`prioritize_author_replies` |
| `filter_noise_comments` | `bool` | 否 | `true` | 保守过滤纯水评并返回 `filtered_noise_count` |
| `download_images` | `bool` | 否 | `false` | 是否下载该篇笔记原图 |
| `image_output_dir` | `string` | 否 | `downloads/images/<feed_id>` | 工作区内的相对落盘目录 |
| `compact` | `bool` | 否 | `true` | 返回精简结构 |
| `no_cache` | `bool` | 否 | `false` | 跳过缓存 |

注：正文抓取成功但部分图片下载失败时，错误信息写入 `image_error`，不会覆写笔记级 `error`。

---

### 4. 安全按需下载原图：`POST /api/v1/feeds/images/download`

对应 MCP 工具：`download_feed_images`

用于查看短正文多图笔记中的表格、公告、截图文字。

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `feed_id` | `string` | 是 | - | 笔记 ID |
| `image_urls` | `string[]` | 否 | - | 图片直链列表（与 `xsec_token` 二选一） |
| `xsec_token` | `string` | 否 | - | 未传 `image_urls` 时自动读取笔记详情提取图片链接 |
| `max_images` | `int` | 否 | `9` | 最大下载张数（最高 20） |
| `output_dir` | `string` | 否 | `downloads/images/<feed_id>` | 仅允许工作区内的安全相对路径 |

安全约束：仅允许 `*.xhscdn.com` 域名（含重定向）、通过 `os.OpenRoot` 防路径穿越与符号链接逃逸、单文件上限 32 MiB、按真实文件头确定后缀、`.part` 原子写入、SHA-256 去重。

---

## 基础接口（兼容原有能力并增强）

| 方法与路径 | 说明 | 新增增强 |
| --- | --- | --- |
| `GET /health` | 服务健康检查 | - |
| `GET /api/v1/login/status` | 检查登录态与当前账号信息 | 复用浏览器池 |
| `GET /api/v1/login/qrcode` | 获取扫码登录二维码 | 扫码完成后自动刷新读会话与缓存 |
| `GET /api/v1/feeds/list` | 首页推荐列表 | 支持 `?compact=true` |
| `GET/POST /api/v1/feeds/search` | 单关键词搜索 | 支持 `max_results`（最高 80）、`compact`、`no_cache` |
| `POST /api/v1/feeds/detail` | 单篇笔记详情 | 支持 `compact`、`no_cache`、`filter_noise_comments`、`prioritize_author_replies` |
| `POST /api/v1/user/profile` | 指定用户主页 | 复用浏览器池 |
| `GET /api/v1/user/me` | 当前账号主页 | 复用浏览器池 |

### 写操作接口（仅非 `-readonly` 模式注册）

- `DELETE /api/v1/login/cookies`
- `POST /api/v1/publish`、`POST /api/v1/publish_video`
- `POST /api/v1/feeds/comment`、`POST /api/v1/feeds/comment/reply`
- `POST /api/v1/feeds/like`、`POST /api/v1/feeds/favorite`
- `GET /api/v1/notifications/unread`、`GET/POST /api/v1/notifications/list`、`POST /api/v1/notifications/reply`、`POST /api/v1/notifications/like`
