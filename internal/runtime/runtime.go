package runtime

import (
	"database/sql"
	"os"
	"strings"
	"sync"

	"github.com/joho/godotenv"

	"neoskin/internal/db"
)

var (
	once    sync.Once
	conn    *sql.DB
	dialect *db.Dialect
	err     error
)

// Connection 懒加载应用的 *sql.DB（原生 SQL 连接，与框架的查询构建器互不影响）。
//
// NeoSkin 的 17 张表与方言分支（含 SQL Server）都在 internal/db 里实现，因此
// 连接保持自建：laravel-go 之上只替换 HTTP 层，数据层零改动，MSSQL 的预留
// 也仍然可用。
func Connection() (*sql.DB, *db.Dialect, error) {
	once.Do(func() {
		conn, dialect, err = db.OpenFromEnv(env)
	})

	return conn, dialect, err
}

// env 先读进程环境，再回退到项目根目录的 .env。
//
// laravel-go 只把 .env 读进 config.Env，不注入 os 环境，而这里没有 request
// 上下文可用，所以自行读取一份。
//
// 注意 `bootstrap.ensureDatabaseURL` 在合成 `DATABASE_URL` 后会删掉
// `DB_CONNECTION`（避免框架把它当成命名连接），所以这里对 `DB_CONNECTION`
// 特判：从 `DATABASE_URL` 的 scheme 还原驱动名。
func env(key string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	if key == "DB_CONNECTION" {
		if connection := connectionFromURL(os.Getenv("DATABASE_URL")); connection != "" {
			return connection
		}
	}

	return dotenv()[key]
}

// connectionFromURL 把 `DATABASE_URL` 的 scheme 映射回 `DB_CONNECTION` 的取值。
func connectionFromURL(url string) string {
	scheme, _, ok := strings.Cut(url, ":")
	if !ok {
		return ""
	}

	switch strings.ToLower(scheme) {
	case "sqlite", "sqlite3":
		return "sqlite"
	case "mysql":
		return "mysql"
	case "mariadb":
		return "mariadb"
	case "postgres", "postgresql", "pgsql":
		return "pgsql"
	case "sqlsrv", "sqlserver", "mssql":
		return "sqlsrv"
	}

	return ""
}

var (
	dotenvOnce   sync.Once
	dotenvValues map[string]string
)

func dotenv() map[string]string {
	dotenvOnce.Do(func() {
		dotenvValues = map[string]string{}
		if loaded, err := godotenv.Read(".env"); err == nil {
			dotenvValues = loaded
		}
	})

	return dotenvValues
}

// StorageRoot 返回纹理/上传的存储根目录（NEOSKIN_STORAGE_ROOT，默认 storage）。
func StorageRoot() string {
	if root := env("NEOSKIN_STORAGE_ROOT"); root != "" {
		return root
	}

	return "storage"
}

// Reset 仅测试用：关闭并清空连接。
func Reset() error {
	if conn != nil {
		_ = conn.Close()
	}
	conn, dialect, err = nil, nil, nil
	once = sync.Once{}
	dotenvOnce = sync.Once{}
	dotenvValues = nil

	return nil
}
