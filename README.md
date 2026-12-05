# NeoSkinGo

> 最后更新：2026-12-05

> 仓库：<https://github.com/KnightBlood/neoskin-go>
> CI：<https://github.com/KnightBlood/neoskin-go/actions/workflows/ci.yml>

Laravel Go（`go.laravel.com`）实现的 **NeoSkin** 后端（Minecraft 皮肤托管平台），迁移自 `blessing-skin-server-Laravel13`（6.0.11_patch）。

> **当前状态：迁移完成（2026-12-05 校准）。**
> 框架已从 Goravel 换成官方 `go.laravel.com v0.2.0`，Goravel/GORM 依赖与代码全部移除。
> 数据访问也已完全切到框架：17 张表由框架 migrations + schema builder 建立，
> 查询统一走 `models`（Eloquent 风格）与 `db.Table` 查询构造器，手写 SQL/DDL 与
> `go-mssqldb` 依赖已删除。
> 已实现认证/找回/邮箱验证、OAuth2、用户中心、皮肤库、管理端全部页面、安装向导、
> 在线更新与四库矩阵；CI 五个 job 全绿。
> 具体剩余项以 [PROGRESS.md](./PROGRESS.md)、[ACCEPTANCE.md](./ACCEPTANCE.md) 为准。

## 技术栈

- **语言**：Go 1.27（`go.mod`）
- **框架**：`go.laravel.com v0.2.0`（Laravel 风格：路由、中间件、会话、CSRF、校验、迁移、控制台）
- **数据访问**：框架 `go.laravel.com/db`（查询构造器 + `model` ORM）。
  表结构定义在 `database/migrations`，模型在 `models`，仓储（`internal/repo`）
  只负责把模型映射回 PHP 兼容的领域结构，不再包含任何 SQL 字符串
- **数据库**：SQLite / MySQL / MariaDB / PostgreSQL。
  SQL Server 目前不支持：`laravel-go` 尚无 sqlsrv 方言，`db/sqlsrv` 保留为占位驱动，
  `.env` 写成 sqlsrv 时会得到明确的「暂不支持」提示
- **认证**：Session + Cookie / OAuth2（Passport 兼容）
- **密码哈希**：框架 `hash`（bcrypt `$2y$`，校验兼容 `$2a$`/`$2b$`，与 PHP `password_hash()` 互认）
- **文件存储**：框架 `storage`（`textures` 盘，根目录 `NEOSKIN_STORAGE_ROOT/textures`）
- **缓存**：框架 `cache`（默认 `memory` store）
- **模板**：Go `html/template`（`internal/view`）
- **前端**：legacy `public/app`（webpack + yarn 1.x）+ NeoSkin 共享前端 `public/app-next`（React 19 / Vite 8，`FRONTEND_MODE=legacy|next`）
- **图像**：`image` + `golang.org/x/image` + WebP 编码（默认 WebP，`?png` 回退 PNG）

## 项目结构

```
NeoSkinGo/
├── main.go                   # laravel.Run(bootstrap.Options())
├── bootstrap/app.go          # 装配：路由、驱动、命令、中间件、DB URL 归一化
├── routes/web.go             # 全部 web 路由
├── artisan                   # 便捷包装：等价于 `go run . <cmd>`
├── app/
│   ├── console/install.go    # neoskin:install
│   ├── facades/              # 原调用的最小实现（配置/缓存/邮件），不依赖框架
│   └── http/
│       ├── controllers/      # 控制器（保持 PHP 控制器形状）
│       ├── httpctx/          # http.Context 适配层（输入、参数、会话、响应）
│       └── middleware/
├── internal/                 # auth / captcha / dbtest / i18n / mailer / minecraft /
│                             # model / oauth / php / plugin / repo / resources /
│                             # runtime / service / update / view
├── models/                   # 框架 ORM 模型（17 张表，ID + db 标签映射原列名）
├── db/sqlsrv/                # SQL Server 占位驱动（返回「暂不支持」）
├── database/migrations/      # schema builder 迁移（与 PHP 迁移逐列对齐）
├── resources/                # 视图模板与语言包
├── public/                   # 静态资源（app/、app-next/）
├── scripts/                  # 运维脚本
└── tests/                    # e2e / security / browser（Playwright）
```

## 快速开始

```sh
# 1. 安装依赖
go mod tidy

# 2. 配置（APP_KEY 必须是 32 个可打印字符；PHP 的 base64 key 需另行处理）
cp .env.example .env
# 编辑 .env 填写 DATABASE_URL 或 DB_* / APP_KEY
# 若需与 PHP 站点互通签名 URL / laravel_token，再设置 NEOSKIN_APP_KEY=<PHP 的 APP_KEY，含 base64: 前缀>

# 3. 建表（幂等，17 张表）
go run . neoskin:install

# 4. 启动服务
go run . serve
# 或
go build -o neoskin && ./neoskin serve
```

其他常用命令：

```bash
go run . migrate          # 应用迁移
go run . migrate:status   # 迁移状态
go run . route:list       # 列出路由（193 条，含框架内部路由）
go run . key:generate     # 生成 APP_KEY
```

> `./artisan <cmd>`、`artisan.bat`、`artisan.ps1` 是 `go run . <cmd>` 的包装，
> 保留只是为了手感；laravel-go 的 CLI 没有 `artisan` 前缀。

健康检查：`GET /__neoskin/health` → `ok`。

已接通的端点：

- `GET /` — 首页（HTML，含 `window.blessing` / CSRF meta / 导航与版权）
- `GET /lang/{locale}.js` — 前端语言包（`blessing.i18n`）
- `GET /{player}.json` / `GET /csl/{player}.json` — Minecraft 皮肤/披风 JSON
- `GET /textures/{hash}` / `GET /csl/textures/{hash}` — 原始纹理
- `GET /avatar/{tid}`、`/avatar/hash/{hash}`、`/avatar/player/{name}`、`/avatar/user/{uid}`
  — 头像（`?size=`、`?3d`；无纹理时返回默认头像）
- `GET /preview/{tid}`、`/preview/hash/{hash}` — 皮肤正反面 / 披风预览（`?height=`）
- `GET /auth/login` — 登录页（HTML，前端 JS 渲染表单）
- `POST /auth/login` — 登录（JSON/form）
- `POST /auth/logout` — 登出
- `GET /auth/register` — 注册页（HTML）
- `POST /auth/register` — 注册（邮箱/密码/角色名/验证码，自动登录）
- `GET /auth/captcha` — JPEG 验证码
- `GET /api/user` — 当前登录用户
- `GET /user` — 用户仪表盘（HTML：侧边栏/公告/积分说明）
- `GET /user/profile` / `POST /user/profile` — 资料（昵称/密码/邮箱/删号）
- `POST /user/profile/avatar` — 设置头像
- `GET /user/score-info` — 积分/使用量
- `POST /user/sign` — 签到
- `PUT /user/dark-mode` — 切换深色模式
- `GET /api/players` / `POST /api/players`
- `DELETE /api/players/{pid}` / `PUT /api/players/{pid}/name`
- `PUT|DELETE /api/players/{pid}/textures`
- `/user/player` 下的同组路由
- `GET /api/closet` / `POST /api/closet`
- `PUT|DELETE /api/closet/{tid}`、`/user/closet/{tid}`
- `GET /user/closet/ids` — 衣柜纹理 ID 列表
- `GET /skinlib` — 皮肤库浏览页（HTML 壳，前端调用 `/skinlib/list`）
- `GET /skinlib/list` — 皮肤库分页（含隐私过滤）
- `GET /skinlib/info/{tid}` / `GET /texture/{tid}`
- `GET /skinlib/show/{tid}` — 皮肤库详情页（预览器 + 侧栏 + extra）
- `PUT|DELETE /texture/{tid}[/name|/privacy|/type]` — 改名/隐私/类型/删除
- `POST /texture` — 上传（multipart：`file` / `name` / `type` / `public`）
- `POST /skinlib/report` — 举报纹理
- `GET /user/reports` — 我的举报页（HTML 表格，分页）
- `GET /admin/reports[/list]` / `GET /api/admin/reports` — 管理端举报列表
- `PUT /admin/reports/{id}` / `PUT /api/admin/reports/{id}` — 审核（delete/ban/reject）
- `GET /admin/users/list` / `GET /api/admin/users` — 用户列表
- `PUT /admin/users/{uid}/{email|nickname|password|permission|score|verification}`
- `DELETE /admin/users/{uid}`（及 `/api/admin/*` 同组）
- `GET /admin/players/list` / `GET /api/admin/players`
- `PUT /admin/players/{pid}/{name|owner|textures}`、`DELETE /admin/players/{pid}`
- `/api/admin/players/*` 同组
- `GET|POST /admin/options` / `customize` / `score` / `resource` — 站点配置读取/保存
- `GET /admin/i18n/list`、`POST /admin/i18n`、`PUT|DELETE /admin/i18n/{id}` — 翻译管理
- `GET|POST /admin/communications`、`preview`、`import`、`PUT /{id}`、`POST /{id}/withdraw`
- `GET /user/inbox`、`GET /user/inbox/{id}` — 站内信列表/详情页（HTML，自动已读）
- `POST /user/notifications/{id}` — 标记已读（JSON）
- `GET /api/user/notifications` / `POST /api/user/notifications/{id}`
- `POST /admin/notifications/send` / `POST /api/admin/notifications` — 发送站内信
- `GET /admin` — 仪表盘统计（users/players/textures/storage）
- `GET /admin/chart` — 最近 31 天注册/上传曲线
- `GET /admin/status` — 运行状态（版本/环境/数据库）
- `GET /admin/plugins/data` / `manage` — 插件清单/启用/禁用/删除
- `GET /admin/plugins/readme/{name}`、`config/{name}`、`upload`、`wget`
- `GET /admin/plugins/market/list`、`POST /admin/plugins/market/download`
- `GET /oauth/scopes`、`GET|POST /oauth/clients`、`PUT|DELETE /oauth/clients/{id}`
- `GET|POST|DELETE /oauth/authorize`、`POST /oauth/token`
- `GET /oauth/tokens`、`DELETE /oauth/tokens/{id}`、`POST /oauth/token/refresh`
- `GET|POST /oauth/personal-access-tokens`、`DELETE /oauth/personal-access-tokens/{id}`
- `GET|POST|DELETE /admin/closet/{user}`、`/api/admin/closet/{user}`
- `GET /auth/forgot` / `POST /auth/forgot` — 找回密码（签名 URL 邮件）
- `GET|POST /auth/reset/{uid}` — 重置密码（Laravel 签名校验）
- `GET|POST /auth/verify/{user}` — 邮箱验证
- `GET|POST /auth/bind` — 绑定邮箱
- `POST /user/email-verification` — 重发验证邮件
- `GET|POST /setup`、`ANY /setup/database`、`GET /setup/info`、`POST /setup/finish`
- `GET /admin/update`、`POST /admin/update/{download|upload|install}`
- `GET /api` — 站点信息（blessing_skin/spec/copyright/site_name）
- `GET /raw/{tid}` — 原始纹理下载（受 `allow_downloading_texture` 控制）
- `GET /.well-known/change-password` — 重定向到 `/user/profile`
- `GET /_ignition/health-check`、`POST /_ignition/{execute-solution|update-config}`

## 数据库矩阵

本机用 `..\tools\scripts\db.cmd start all` 启动 MySQL 3307 / MariaDB 3308 /
PostgreSQL 5433 / WiltonDB 1433，设置对应 `DB_*` 后运行矩阵测试。
命令与跨库坑位见 [DB-MATRIX.md](./DB-MATRIX.md)；跨语言版见工作区根目录
`../DATABASE-MATRIX-PLAYBOOK.md`（不随仓库提交）。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [README.md](README.md) | 项目入口、快速开始 |
| [AGENTS.md](AGENTS.md) | agent 行为约束、技术栈锁定、验证清单 |
| [PROGRESS.md](PROGRESS.md) | 进度快照与变更记录 |
| [ACCEPTANCE.md](ACCEPTANCE.md) | 验收清单 |
| [DEPLOYMENT.md](DEPLOYMENT.md) | 构建、配置、部署与升级 |
| [DB-MATRIX.md](DB-MATRIX.md) | 数据库矩阵与跨库坑位 |
| [MIGRATION.md](MIGRATION.md) | 最初的迁移计划（**历史存档**） |
| [PORT-NOTES.md](PORT-NOTES.md) | 偏差、决策与踩坑（**历史存档**） |

## 测试与 CI

```bash
go build ./... && go vet ./... && go test ./... -count=1
go test ./tests/e2e -run TestHTTPEndToEnd -v          # 端到端（自动起进程 + 建库）
go test ./tests/e2e -run TestSecurityFlows -v         # CSRF / 会话轮换 / 越权
NEOSKIN_BROWSER_E2E=1 go test ./tests/browser -v      # Playwright（需 public/app 与 npm install）
```

CI（`.github/workflows/ci.yml`）五个 job：

| job | 内容 |
| --- | --- |
| `Build & test` | `go build` / `go vet` / `go test ./...`；失败时把 `go-test.log` 现场写成 annotation |
| `Platform (os / arch)` | 6 个组合：ubuntu x64/arm64、windows x64/arm64、macos x64/arm64 |
| `Race detector & coverage` | `go test -race -covermode=atomic`，上传 `coverage.out` |
| `Browser E2E (Playwright)` | `tests/browser`，复用 legacy 前端产物 |
| `DB matrix` | MySQL 8.4 / MariaDB 11.8 / PostgreSQL 18 / SQL Server 2025 真库跑 `TestMatrix` 与 `TestRepositoriesMatrix` |

## 支持平台

| 平台 | 架构 | CI |
| --- | --- | --- |
| Linux | x86_64 / aarch64 | `platform` 矩阵：`go build` + `go test` |
| Windows | x86_64 / arm64 | 同上 |
| macOS | x86_64 / arm64 | 同上 |

Go 可直接交叉编译，例如：

```bash
GOOS=linux   GOARCH=arm64 go build ./...
GOOS=windows GOARCH=arm64 go build ./...
GOOS=darwin  GOARCH=arm64 go build ./...
```

## 硬约束

1. HTTP 接口零变更（路径/参数/响应结构）
2. 数据完全兼容（17 张表 + 存量数据 + bcrypt 密码）
3. 插件 API 契约保持
4. patch 定制功能保留

## 许可证

与源项目一致。

## 发布

推送 `v*` tag 后，`.github/workflows/release.yml` 在
Linux / Windows / macOS 的 x64 与 arm64 runner 上构建并发布：

```bash
git tag v6.0.11
git push origin v6.0.11
```

Release 产物：`neoskin-go_<version>_<platform>.zip`，包含二进制、
`public/{app,app-next}`、`resources`、`.env.example` 与部署文档。
