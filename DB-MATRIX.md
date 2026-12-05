# NeoSkinGo 数据库矩阵（本机 + CI）

> 最后更新：2026-12-04
> 结论：四个方言（SQLite / MySQL / MariaDB / PostgreSQL）在本机与 CI 全部通过；
> SQL Server 暂不支持（laravel-go 尚无 sqlsrv 方言，`db/sqlsrv` 仅占位）。
> 业务数据层已完全走框架（migrations + 查询构造器/模型），不再有自研方言分支。

> 跨语言共享手册（坑位/症状/新端口步骤）见工作区根目录
> `..\DATABASE-MATRIX-PLAYBOOK.md`（不随仓库提交）。本文件是 Go 端的自包含版本。

## 1. 本机数据库

`D:\WORKspace\NeoSkin\tools` 下有免安装二进制，数据在 `tools\data\`：

```powershell
..\tools\scripts\db.cmd init all
..\tools\scripts\db.cmd start all
..\tools\scripts\db.cmd status
```

| `DB_CONNECTION` | 版本 | 端口 | 账号 | 库 |
| --- | --- | --- | --- | --- |
| `mysql` | MySQL 26.10 | 3307 | blessing / 123456 | `blessing_skin` |
| `mariadb` | MariaDB 13.0.2 | 3308 | blessing / 123456 | `blessing_skin` |
| `pgsql` | PostgreSQL 18.6 | 5433 | postgres / 123456 | `blessing_skin` |
| `sqlite` | 文件 | — | — | 临时文件 / `:memory:` |

SQL Server 不在支持范围：laravel-go 没有 sqlsrv 方言，`.env` 配 sqlsrv 会得到
明确的「暂不支持」提示；等上游补齐方言后再恢复该行。

## 2. 矩阵测试契约

Go 端实现：`internal/repo/matrix_test.go` 的 `TestRepositoriesMatrix`（`internal/dbtest.OpenFromEnv`），环境变量门控：

```go
func TestRepositoriesMatrix(t *testing.T) {
    dbc := os.Getenv("DB_CONNECTION")
    if dbc != "mysql" && dbc != "mariadb" && dbc != "pgsql" {
        t.Skip("DB_CONNECTION 不是真实数据库（本机默认跳过）")
    }
    // 1) Fresh 后由框架迁移建 17 张表
    // 2) 插入/查询/删除用户
    // 3) 插入/查询/删除纹理（public 小整数 + upload_at 时间戳 + 自增主键）
    // 4) 整行 JSON 的 register_at 必须是 Y-m-d H:i:s
}
```

要求：

- 迁移必须幂等；重复跑不报错。
- 唯一键用随机值，`defer` 清理，避免污染共享库。
- 外部数据（`conformance/data`、示例插件产物）缺失时 **Skip 不要 Fail**；
  不要把 `/tmp/...` 之类本机调试路径写进测试。
- 发布产物（`go build` 的二进制）再做一次 HTTP 冒烟：
  `/skinlib/list?filter=skin&page=1`、`/auth/login`、`/api` 应为 200。

## 3. Go 数据层易错点

- **`InsertGetID` 在 PostgreSQL 上固定拼 `RETURNING "id"`**：本项目的自增主键是 `uid` / `pid` / `tid`，直接用会报 `column "id" does not exist`（CI 的 pgsql 作业就是这样挂的）。仓储统一走 `repo.insertID(ctx, 表, 主键列, values)`：PG 分支用 `Select(列).InsertReturning[int64]`，其余方言走驱动的 `LastInsertId`。
- **`tinyInteger` 列不能用 `bool` 绑定**：`textures.public` 是 PHP 的 `tinyInteger`，PostgreSQL 落成 `int2`，模型绑 `bool` 会报 `unable to encode true into binary format for int2 (OID 21)`。`models.Texture.Public` 因此按 `int64` 读写，仓储用 `publicFlag()` 转 0/1、`row.Public != 0` 还原布尔语义；`users.verified` / `is_dark_mode` / `oauth*.revoked` 在迁移里是真正的 `boolean`，绑 `bool` 没问题。

- **不要用自动迁移改结构**：源项目有 17 张表的精确列类型/默认值/索引。表结构只在
  `database/migrations` 里用 schema builder 声明，列类型逐列对齐 PHP 迁移结果；
  已有库（PHP/旧版 Go 安装器建的）由 `schema.HasTable` 幂等跳过。
- **PostgreSQL 类型严格**：时间列必须绑定 `time.Time`（框架按 UTC 归一化），
  不能绑字符串；读取后由 `internal/repo` 统一格式化为 `Y-m-d H:i:s`。
- **时间语义**：框架按 UTC 读写时间列，而 PHP 库里存的是 Asia/Shanghai 的墙上时间。
  因此仓储用「墙上时间 ↔ UTC 字面值」互转（`parseTime` / `timeText`），
  既不偏移 8 小时，也与 PHP 写入的字节保持一致。
- **`boolean` 与 `tinyInteger` 不同**：`users.verified` 是 `boolean`，
  `textures.public` 是 `tinyInteger`；框架扫描时都会正确转成 Go `bool`
  （0/1 → false/true），但迁移里必须保持各自类型。
- **整型宽度**：`INT` / `SERIAL` / `AUTO_INCREMENT` 可能是 int32，`COUNT(*)` 是 int64；
  模型统一用 `int64`，领域结构再转 `int`。
- **MySQL DSN**：由框架的 `db/mysql` 驱动生成（`parseTime=true&loc=UTC`、
  会话 `time_zone='+00:00'`），不要自行拼 DSN。
- **SQLite 会掩盖问题**：重复打开连接、布尔/时间戳字符串写入都能过；
  必须用真实库再跑一遍。

## 4. 本机运行

```powershell
# MySQL
$env:DB_CONNECTION='mysql'; $env:DB_HOST='127.0.0.1'; $env:DB_PORT='3307'
$env:DB_DATABASE='blessing_skin'; $env:DB_USERNAME='blessing'; $env:DB_PASSWORD='123456'
go test ./internal/repo -run TestRepositoriesMatrix -v

# MariaDB 3308 / PostgreSQL 5433（postgres）同理
# PostgreSQL 5433（postgres / 123456）同理
```

`DATABASE_URL` 优先级高于 `DB_*`（与 PHP/Java/.NET 一致）。

## 5. CI

Go 仓库的 `.github/workflows/ci.yml` 已包含 `db-matrix` job：

- 镜像：`mysql:8` / `mariadb:11` / `postgres:16`；
- 矩阵 job 起服务容器后跑 `go test ./internal/repo -run TestRepositoriesMatrix`；
- 测试通过 `internal/dbtest.OpenFromEnv` 由 `DB_*` 合成 `DATABASE_URL`，
  先 `Fresh` 迁移再断言，不依赖任何手写 DDL。

## 6. 已知差异

- `DB_PREFIX`：源 Laravel 支持表前缀；Go 实现如果要支持，需在**所有**查询层统一加，
  不能只用于建表（Java/.NET 目前也有此限制，属于已知偏差）。
- SQL Server 暂不支持，见第 1 节。

## 7. 本机实测（2026-11-01）

`TestRepositoriesMatrix` 已在以下四个库通过（Fresh → 框架迁移 16 表 + migrations →
用户/纹理 CRUD → 时间戳/布尔回读）：

| 驱动 | 端口 | 结果 |
| --- | --- | --- |
| MySQL 26.10 | 3307 | PASS |
| MariaDB 13.0.2 | 3308 | PASS |
| PostgreSQL 18.6 | 5433 | PASS |

实现说明：

- 建表走框架 migrations（`neoskin:install` / `go run . migrate`），列类型、默认值、
  索引全部由 schema builder 按方言生成，业务代码里不再出现 SQL 字符串。
- `textures.public` 在 PostgreSQL 是保留字；查询构造器会按方言给标识符加引号，
  业务层直接写列名即可。参数占位符由框架统一处理（`?` → `$N` / `@pN`）。
- SQL Server 不在矩阵内：框架尚无 sqlsrv 方言，`db/sqlsrv` 只返回「暂不支持」。
- `app.timezone` 设为 `Asia/Shanghai`，与 PHP 一致。
- `APP_KEY`：框架要求 32 个可打印字符；PHP 的 `base64:` 是二进制密钥，
  **不能**直接塞进框架的 env 校验。PHP 兼容用自研 Laravel encrypter +
  `NEOSKIN_APP_KEY` 处理，框架自己的 key 只用于框架内部。
- CI 的 `db-matrix` job 起 MySQL 8.4 / MariaDB 11.8 / PostgreSQL 18 三个真库，
  跑 `go test ./internal/repo -run TestRepositoriesMatrix`（`sqlsrv` 条目待 CI 配置
  一并清理，测试会自动跳过）。
