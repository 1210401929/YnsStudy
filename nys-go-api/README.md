# NYS Go API

这是 `NYS_TOP` Java 多服务后端的 Go 单体版本。原来的 Eureka、Gateway、`pub_api`、`blog_api` 和 `ai_api` 已合并为一个进程，同时保留前端正在使用的接口路径：

- `/pub-api/**`
- `/blog-api/**`
- `/ai-api/**`
- `/uploadFile/**`

## 配置

所有运行参数统一放在 `config/config.yaml`，包括服务端口、MySQL、Redis、JWT、AES、QQ 登录、上传目录、短信、地图和 AI 配置。默认从该路径加载，也可以用 `NYS_CONFIG` 指定配置路径。

## 账号管理和站长找回

升级时请同时发布前端和 Go 服务。旧版通用密码已停用，请从服务器配置中移除旧字段。升级后原会话需要重新登录一次。操作日志沿用迁移 `007_add_admin_tables.sql` 的表。

- 站长账号由 `security.super_admin_code` 指定。后台「用户管理 → 操作」可验证站长本人密码后，以未封禁用户身份只读访问 15 分钟。当前标签页顶部可返回后台。临时身份不能发帖、修改账号或使用管理权限。
- 「重置密码」生成仅展示一次的随机密码，原密码和旧登录失效。请通过可信渠道交付并提醒用户尽快在「个人中心 → 修改密码」更换。关闭弹窗不会让该密码自动失效。
- 站长邮箱找回需要开启 `mail.enabled`、配置可用的 SMTP 和站长独占的 `mail.admin_email`。个人资料中的邮箱不参与找回。登录框点击「站长忘记密码？」，输入区分大小写的 16 位验证码及新密码。验证码有效期 10 分钟，每分钟最多发送一次，每小时全站最多 6 次。
- 新密码至少 12 个字符，最长 256 字节。修改密码后需要重新登录。

### 在服务器本地重置站长密码

在服务运行目录的交互式终端中执行下列命令。确保配置路径、数据库、Redis 和环境变量与实际运行的服务一致。如使用 `deploy/restart.sh`，留意其中单独设置的 `NYS_DATABASE_HOST` 和 `NYS_REDIS_HOST`。

```sh
./nys-go-api admin reset-password
```

Windows 下使用 `.\nys-go-api.exe admin reset-password`，源码目录可用 `go run . admin reset-password`。按提示输入两次新密码，终端不回显。命令只重置配置的站长账号，不启动 HTTP 服务或后台任务，无须邮箱验证码。不要把密码写入命令行。

Docker 部署时 `database.location` 必须保持为 `Asia/Shanghai`。Go 会把数据库时间解析、接口 JSON、RSS、SEO 和进程本地时间统一为北京时间，不依赖容器是否安装系统时区数据。

登录有效期由 `security.login_idle_seconds`（默认 7 天）和 `security.login_max_seconds`（默认 30 天）控制，不配置时使用默认值：
- 超过空闲有效期没有任何访问，登录失效；期间的访问在有效期过半后自动续期（新 Token 通过 `X-Refresh-Token` 响应头下发，前端自动替换，会话 Cookie 同步延长）。
- 从登录时刻算起不超过绝对上限，无论怎样续期，到期都必须重新登录。
- 修改密码或被封禁后，该账号在所有设备上的登录立即失效（作废记录保存在 Redis/缓存中）。
- 旧的 `jwt_expiration_seconds`、`session_expiration_seconds` 已不再使用，保留只为兼容旧配置文件。

### QQ 登录配置

在 QQ 互联创建并审核“网站应用”后，填写 `qq_oauth.app_id` 和 `qq_oauth.app_key`，确认 `redirect_uri` 与 QQ 互联后台登记的回调地址完全一致，再将 `qq_oauth.enabled` 改为 `true`。默认生产回调地址为：

```text
https://ynsstudy.cn/api/pub-api/login/qq/callback
```

`frontend_origin` 只填写来源（协议、域名和可选端口），不能包含页面路径。QQ 首次登录会自动创建一个本地用户，QQ OpenID 不会直接作为公开账号保存，而是转换成稳定的摘要账号。

### 邮件通知配置

评论、回复会发邮件给文章作者和被回复的人（匿名访客按评论时留的邮箱），站长还会收到全站的评论、新发表的公开文章、私密改公开的文章、社区帖子和社区评论，方便审核内容。使用 QQ 邮箱时，在 QQ 邮箱“设置 - 账号”里开启 SMTP 服务并生成授权码，然后在 `config/config.yaml` 增加：

```yaml
mail:
  enabled: true
  smtp_host: smtp.qq.com
  smtp_port: 465
  username: 你的QQ号@qq.com   # 发件邮箱
  password: 授权码            # 不是 QQ 密码
  from_name: YnsStudy
  admin_email: 你的QQ号@qq.com # 站长收通知的邮箱，可以和发件邮箱相同
```

执行 `deploy/migrations/005_add_mail_unsubscribe.sql` 创建退订名单表。邮件在后台排队发送，失败只写日志；非站长邮箱每天最多收 10 封（`daily_limit_per_address` 可调整），每封都带退订链接。退订链接默认指向 `external.domain_name` + `/api/pub-api/mail/getUnsubscribe`，接口地址不同时设置 `mail.api_base_url`。

### AI 自动发文章

先执行 `deploy/migrations/022_ai_article_publishing.sql`，再部署新版 Go API 和 Vue 前端。站长在「后台管理 → AI 自动发文」保存 DeepSeek 模型和 API Key；API Key 加密保存在数据库，更换服务端 JWT 密钥后需要重新填写。正在使用的编辑器 AI 接口仍读取原有 `ai` 配置。

站长和管理员在「发表 → AI 自动发文章」中各自配置一条任务。启用或从暂停恢复后，首篇文章在一个完整的间隔后公开发布。可在同一窗口检查下次执行时间、最近发布的文章或失败原因。生成失败后按原定间隔再执行；服务停机错过多轮时，恢复后执行一次到期任务，再继续原有节奏。

## SEO 部署

文章会持续新增，单纯 Vue CSR 或构建时 Prerender 无法保证新文章的首次 HTML 包含正文。因此将首页 `/`、`/oneBlog/:id`、`/archive`、`/sitemap.xml` 和 `/rss.xml` 交给 Go 动态输出：首页包含站点介绍和最新文章链接，文章页包含真实正文、上一篇/下一篇和同作者文章链接，`/archive`（及 `/archive/page/N`）是按发布时间分页的全部文章归档，其他页面继续由原 Vue + Nginx 提供。

作者主页 `/user/:编号` 也由 Go 输出首屏（名字、简介、文章列表和 ProfilePage 结构化数据），用于搜索作者名字时的落地页；站长（`security.super_admin_code` 对应的账号）的主页和首页标题、结构化数据还会带上 `seo.owner_name`、`seo.owner_alternate_names`、`seo.owner_same_as`，三项不填时默认为“余南松”“YuNanSong”和 GitHub 主页。

`security.whitelist` 需要包含 `/archive`、`/archive/**`、`/user/**` 和 `/indexnow.txt`，否则这些公开页面会被鉴权拦截。

### IndexNow（Bing 等搜索引擎）

在 `seo.indexnow_key` 填写 8-128 位字母、数字或连字符组成的密钥后，Go 会在 `/indexnow.txt` 公开该密钥，并在公开文章发布、修改、改为私密或删除时，后台推送文章地址和 `/archive` 到 `https://api.indexnow.org/indexnow`。推送失败只写日志，不影响发文。本地开发请保持为空，避免把测试数据推送给搜索引擎。Google 不支持 IndexNow，依靠 sitemap 发现新文章。

部署时需要完成以下三项：

1. 将 `seo.frontend_index_file` 改成服务器上 Vue `dist/index.html` 的真实绝对路径。
2. 把 `deploy/nginx-seo.conf.example` 中的 location 合并到网站现有 Nginx `server`，然后执行 `nginx -t` 并重载。
3. 部署或升级时依次执行尚未执行过的 `deploy/migrations/001_add_blog_update_time.sql`、`deploy/migrations/002_add_lulu_paging_indexes.sql`、`deploy/migrations/003_add_lulu_npc_world.sql`、`deploy/migrations/004_add_search_text.sql` 和 `deploy/migrations/005_add_mail_unsubscribe.sql`。它们分别增加文章更新时间字段、噜噜分页统计索引、噜妹 NPC 事件表与按 IP 长期记忆索引、搜索用的纯文本字段，以及邮件退订名单表。

部署后使用 `curl https://ynsstudy.cn/oneBlog/真实文章ID` 检查源代码，应能直接找到文章标题、正文、canonical 和 `application/ld+json`，无需等待 JavaScript。

## 首页缓存、文章摘要和评论分页

1. 在目标 MySQL 库执行 [025_blog_list_summary.sql](deploy/migrations/025_blog_list_summary.sql)，再启动新版 Go 服务。脚本可重复执行，新增 `LIST_EXCERPT` 和 `LIST_FIRST_IMAGE` 两列。大表建议在业务低峰执行。
2. Go 启动后每批处理 25 篇旧文章。未执行迁移或摘要尚未补齐时，文章列表仍可按原方式计算。若先启动服务再执行迁移，请重启 Go 服务让它重新检测字段。手动发布、编辑和 AI 发布会同时写入摘要和封面，搜索仍按命中位置截取正文。
3. 发布前端。评论接口兼容旧客户端，默认显示前五个楼层及全部回复，点击展开后每批追加 25 个楼层。总数包括楼中楼。

可用以下只读查询检查补齐进度。

```sql
SELECT COUNT(*) AS remaining FROM blogInfo
WHERE LIST_EXCERPT IS NULL OR LIST_FIRST_IMAGE IS NULL;
```

首页复用现有 Redis 配置，关闭 Redis 时使用进程内缓存。封面、最新文章和未筛选的第一屏 8 篇文章缓存 1 分钟，首页侧栏缓存 3 分钟。搜索、标签筛选、文章详情和私人账号数据不进入这些缓存。文章公开状态、文章内容、系列、资源和个人资料变更后将刷新缓存版本。阅读、互动和下载等榜单数字按缓存周期更新。多实例应连接同一个 Redis 数据库，不同站点或测试环境请使用不同数据库。

## 文章详情与 HTTP/2

公开正文、标签、公开系列目录和相关文章缓存 1 分钟，与首页共用失效版本。每次读取仍查询数据库确认可见性。私密正文和作者专属目录不进入共享缓存。直达文章页时，浏览器向 `getBlog` 提交首屏正文版本，只有服务端确认内容一致才省略正文。旧客户端和站内跳转仍能获取完整内容。

阅读量每秒按文章合并写入。正常停止服务时会尝试写完剩余计数，强制结束进程可能损失尚未写入的阅读量。管理员代登录和单独抓取 SEO 页面不计数。新版评论区每楼首批显示最多 10 条回复，接近楼层末尾时继续加载。

本轮无需新增 SQL 迁移。建议先部署 Go 再部署前端。项目 `deploy/nginx.conf` 的两个 HTTPS 站点使用 `http2 on;`，需要 Nginx 1.25.1 或更高版本并启用 HTTP/2 模块。将配置合并到服务器时保留实际证书、站点目录和 include 路径。先检查模块和配置，再平滑重载。

```sh
nginx -V 2>&1 | grep -- --with-http_v2_module
nginx -t && nginx -s reload
# 使用支持 HTTP/2 的 curl，确认响应首行显示 HTTP/2
curl -sSI --http2 https://ynsstudy.cn/
curl -sSI --http2 https://www.ynsstudy.cn/
```

## 启动

```powershell
go run .
```

服务默认监听 `8889`，与现有 Vue 开发代理保持一致。健康检查地址为 `GET /health`。

## 目录
 
```text
config/                 集中配置
internal/cache/         Redis 与测试用内存缓存
internal/config/        配置加载和校验
internal/controller/    路由、参数绑定及特殊响应
internal/database/      MySQL 连接池
internal/middleware/    CORS、JWT 鉴权、AES 传输加密
internal/model/         API 返回值和公共模型
internal/repository/    通用数据库访问
internal/security/      AES、JWT、密码散列
internal/service/       各业务领域逻辑
internal/session/       Redis 会话
```

## 兼容说明

- 普通业务响应继续使用 `{isError, errMsg, result}`。
- 原网关的白名单、JWT、内部调用密钥和 AES 请求/响应加密已迁移为 Gin 中间件。
- Redis 继续负责会话、短信验证码和评论限流；将 `redis.enabled` 设为 `false` 时会使用进程内缓存，适合本地临时调试。
- 旧系统的 `/pub-api/sql/**`（直接执行 SQL）和 `/pub-api/upload/deleteFileByUrl(s)`（按地址删除文件）已移除：前端没有使用，而任何登录用户都能借此读写整个数据库或删除他人文件。新增业务在 service/repository 中使用参数化 SQL。
- 写操作的权限在后端校验（`internal/service/permission.go`），规则与前端一致：作者本人可以管理自己的内容；管理员（`userInfo.ROLE = 'admin'`）可以管理除超级管理员以外的内容；超级管理员（`security.super_admin_code`，默认 `yulei`，需与前端 `vue-config.js` 的 `adminUserCode` 一致）可以管理全部内容，并独占后台管理（用户管理、公告、文件一致性检查、社区置顶）。作者、发送者等身份字段一律取自当前登录用户，不信任请求体。
