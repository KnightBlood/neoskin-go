// Package dbtest 为测试提供基于框架数据层的临时数据库。
//
// 建表统一走 database/migrations（与生产完全一致），不再依赖任何手写 DDL；
// 返回的 context 已绑定好连接，可直接传给 repo / service / model。
package dbtest

import (
	"context"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laraveldb "go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"neoskin/database/migrations"
)

// Open 创建临时 SQLite 库、执行全部迁移，并返回绑定连接的上下文。
func Open(t testing.TB) context.Context {
	t.Helper()

	conn, err := laraveldb.Open(laraveldb.Config{
		URL:      "sqlite:" + filepath.Join(t.TempDir(), "neoskin.sqlite"),
		BasePath: ".",
	}, sqlite.Driver, mysql.Driver, postgres.Driver)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := conn.Context(context.Background())
	if _, err := (laraveldb.Migrator{DB: conn, Migrations: migrations.All}).Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	return ctx
}

// OpenFromEnv 连接 CI 提供的真实数据库（mysql/mariadb/postgres），
// 删除全部表后重新迁移，保证每次运行的起点一致。
func OpenFromEnv(t testing.TB) (context.Context, string) {
	t.Helper()

	rawURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if rawURL == "" {
		rawURL = urlFromEnv()
	}
	if rawURL == "" {
		t.Skip("DATABASE_URL / DB_CONNECTION 未配置真实数据库")
	}

	conn, err := laraveldb.Open(laraveldb.Config{URL: rawURL, BasePath: "."}, sqlite.Driver, mysql.Driver, postgres.Driver)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := conn.Context(context.Background())
	if _, err := (laraveldb.Migrator{DB: conn, Migrations: migrations.All}).Fresh(ctx); err != nil {
		t.Fatalf("fresh migrate: %v", err)
	}

	return ctx, conn.Dialect().String()
}

// urlFromEnv 把 CI 的 DB_* 变量拼成 DATABASE_URL（与 bootstrap 的归一化一致）。
func urlFromEnv() string {
	connection := strings.ToLower(strings.TrimSpace(os.Getenv("DB_CONNECTION")))
	host := envOr("DB_HOST", "127.0.0.1")
	database := envOr("DB_DATABASE", "blessingskin")
	username := os.Getenv("DB_USERNAME")
	password := os.Getenv("DB_PASSWORD")

	var scheme, defaultPort string
	switch connection {
	case "mysql":
		scheme, defaultPort = "mysql", "3306"
	case "mariadb":
		scheme, defaultPort = "mariadb", "3306"
	case "pgsql", "postgres", "postgresql":
		scheme, defaultPort = "postgres", "5432"
	default:
		return ""
	}

	port := envOr("DB_PORT", defaultPort)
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
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}

	return fallback
}

// Truncate 是时间辅助：测试里写入固定时间戳时使用。
func Truncate(t time.Time) time.Time { return t.Truncate(time.Second) }
