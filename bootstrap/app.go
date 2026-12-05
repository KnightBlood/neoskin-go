package bootstrap

import (
	"context"
	"fmt"
	"html/template"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/mail"
	"go.laravel.com/middleware"

	"neoskin/app/console"
	"neoskin/database/migrations"
	"neoskin/db/sqlsrv"
	"neoskin/internal/i18n"
	"neoskin/internal/mailer"
	"neoskin/internal/runtime"
	"neoskin/internal/view"
	"neoskin/routes"
)

// Options 装配 laravel-go 应用。
func Options() laravel.Options {
	// Laravel 从 DATABASE_URL 的 scheme 选择驱动，而 NeoSkin 的历史配置是
	// DB_CONNECTION + DB_*。这里在框架读取环境之前完成归一化，使两套写法都能用：
	// 显式设置 DATABASE_URL 时原样保留，否则由 DB_* 合成。
	ensureDatabaseURL()

	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web,
			Health: "/__neoskin/health",
		},
		// 页面模板：resources/views（每个 {{template "x"}} 引用对应同名文件）。
		Views: os.DirFS(filepath.Join("resources", "views")),
		// 自定义模板函数：t 按请求 locale 翻译（翻译器由控制器渲染时放入上下文）。
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return template.FuncMap{
				"t": func(key string, params ...string) string {
					return i18n.TranslatorFrom(ctx).Trans(key, view.Pairs(params))
				},
				"nonce": func() string { return "" },
			}
		},
		Drivers: []db.Driver{
			sqlite.Driver,
			mysql.Driver,
			postgres.Driver,
			// MSSQL 预留位：上游补齐 SQL Server 方言前，该驱动只会返回
			// 明确的「暂不支持」错误。见 db/sqlsrv。
			sqlsrv.Driver,
		},
		Commands: []laravel.Command{
			console.InstallCommand{},
		},
		// 建表走框架的 migrate 机制：schema builder + migrations 记录表。
		Migrations: migrations.All,
		// SMTP 邮件 transport（MAIL_MAILER 可覆盖，未设置时默认 smtp）。
		Mailers:   map[string]mail.Transport{"smtp": mailer.SMTP{}},
		Configure: configure,
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// 与 PHP 一致：api 组不校验 CSRF（第三方用 Bearer token 调用）。
			m.Replace(middleware.ValidateCSRFToken{Except: []string{"api", "api/*"}})
		},
	}
}

func configure(cfg *config.Config, env *config.Env) {
	// 应用自身的设置从环境变量读，保持与既有 .env 兼容。
	cfg.App.Name = env.String("APP_NAME", "NeoSkin")
	cfg.Server.Port = env.Int("SERVER_PORT", env.Int("APP_PORT", 8099))

	// 邮件：默认 smtp transport，发件人沿用 .env 的 MAIL_FROM_*。
	cfg.Mail.Mailer = env.String("MAIL_MAILER", "smtp")
	cfg.Mail.FromAddress = env.String("MAIL_FROM_ADDRESS", "hello@example.com")
	cfg.Mail.FromName = env.String("MAIL_FROM_NAME", "NeoSkin")

	// .env 里的 DB_CONNECTION 是 Laravel 风格的驱动名，laravel-go 会把它
	// 当成命名连接去查找。驱动已经由 DATABASE_URL 的 scheme 决定，这里把
	// 误读的默认连接名清空，回到框架内嵌的默认连接。
	if isDriverName(cfg.Database.Default) {
		cfg.Database.Default = ""
	}

	// 纹理盘：对应 PHP 的 `Storage::disk('textures')`，根目录仍是
	// NEOSKIN_STORAGE_ROOT/textures，文件名就是 SHA-256 hash。
	if cfg.Filesystems.Disks == nil {
		cfg.Filesystems.Disks = map[string]config.Disk{}
	}
	cfg.Filesystems.Disks["textures"] = config.LocalDisk{
		Root: filepath.Join(runtime.StorageRoot(), "textures"),
	}
}

// ensureDatabaseURL 把 DB_CONNECTION / DB_* 合成为 DATABASE_URL。
//
// 注意 DB_CONNECTION 在 laravel-go 里的语义与 Laravel 不同：Laravel 用它选
// 驱动（sqlite/mysql/pgsql），laravel-go 用它选 config.Database.Connections
// 里的命名连接，而驱动由 DATABASE_URL 的 scheme 决定。所以合成完 URL 后必须
// 清掉这个变量，否则框架会去找一个名为 "sqlite" 的连接并报配置错误。
func ensureDatabaseURL() {
	if strings.TrimSpace(os.Getenv("DATABASE_URL")) != "" {
		if isDriverName(os.Getenv("DB_CONNECTION")) {
			_ = os.Unsetenv("DB_CONNECTION")
		}

		return
	}

	connection := strings.ToLower(envOr("DB_CONNECTION", "sqlite"))

	if isDriverName(connection) {
		_ = os.Unsetenv("DB_CONNECTION")
	}

	host := envOr("DB_HOST", "127.0.0.1")
	port := os.Getenv("DB_PORT")
	database := envOr("DB_DATABASE", "blessing_skin")
	username := envOr("DB_USERNAME", "root")
	password := os.Getenv("DB_PASSWORD")

	switch connection {
	case "sqlite", "sqlite3":
		path := database
		if path == "" || path == "blessing_skin" {
			path = "database/database.sqlite"
		}
		_ = os.Setenv("DATABASE_URL", "sqlite:"+path)

	case "mysql", "mariadb":
		_ = os.Setenv("DATABASE_URL", buildURL(connection, username, password, host, port, "3306", database))

	case "pgsql", "postgres", "postgresql":
		_ = os.Setenv("DATABASE_URL", buildURL("postgres", username, password, host, port, "5432", database))

	case "sqlsrv", "sqlserver", "mssql":
		// 仍然合成 sqlsrv:// URL，让 db/sqlsrv 的占位驱动给出「暂不支持」
		// 的明确提示，而不是让框架报「未知 scheme」。
		_ = os.Setenv("DATABASE_URL", buildURL("sqlsrv", username, password, host, port, "1433", database))
	}
}

func buildURL(scheme, username, password, host, port, defaultPort, database string) string {
	if port == "" {
		port = defaultPort
	}

	u := &url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(host, port),
		Path:   "/" + database,
	}
	if username != "" {
		u.User = url.UserPassword(username, password)
	}

	return u.String()
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}

// isDriverName 判断 DB_CONNECTION 的值是不是历史写法里的驱动名，而不是
// laravel-go 语义下的命名连接。
func isDriverName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "sqlite", "sqlite3", "mysql", "mariadb", "pgsql", "postgres", "postgresql",
		"sqlsrv", "sqlserver", "mssql":
		return true
	}

	return false
}

// String 便于在日志里输出装配结果。
func String() string {
	return fmt.Sprintf("neoskin (laravel-go) port=%s", envOr("SERVER_PORT", "8099"))
}
