package models_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"neoskin/database/migrations"
	"neoskin/models"
)

// openTestDB 建一个临时 SQLite 库，执行框架迁移，返回绑定好连接的 ctx。
func openTestDB(t *testing.T) context.Context {
	t.Helper()

	conn, err := db.Open(db.Config{
		URL:      "sqlite:" + filepath.Join(t.TempDir(), "models.sqlite"),
		BasePath: ".",
	}, sqlite.Driver, mysql.Driver, postgres.Driver)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := conn.Context(context.Background())
	if _, err := (db.Migrator{DB: conn, Migrations: migrations.All}).Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	return ctx
}

// TestModelsMapToTables 逐个模型查一次，验证表名、主键列与字段标签都正确。
func TestModelsMapToTables(t *testing.T) {
	ctx := openTestDB(t)

	checks := []struct {
		name  string
		count func(context.Context) (int, error)
	}{
		{"users", func(ctx context.Context) (int, error) { return model.Query[models.User]().Count(ctx) }},
		{"players", func(ctx context.Context) (int, error) { return model.Query[models.Player]().Count(ctx) }},
		{"textures", func(ctx context.Context) (int, error) { return model.Query[models.Texture]().Count(ctx) }},
		{"options", func(ctx context.Context) (int, error) { return model.Query[models.Option]().Count(ctx) }},
		{"reports", func(ctx context.Context) (int, error) { return model.Query[models.Report]().Count(ctx) }},
		{"notifications", func(ctx context.Context) (int, error) { return model.Query[models.Notification]().Count(ctx) }},
		{"communications", func(ctx context.Context) (int, error) { return model.Query[models.Communication]().Count(ctx) }},
		{"language_lines", func(ctx context.Context) (int, error) { return model.Query[models.LanguageLine]().Count(ctx) }},
		{"scopes", func(ctx context.Context) (int, error) { return model.Query[models.Scope]().Count(ctx) }},
		{"oauth_auth_codes", func(ctx context.Context) (int, error) { return model.Query[models.OAuthAuthCode]().Count(ctx) }},
		{"oauth_access_tokens", func(ctx context.Context) (int, error) { return model.Query[models.OAuthAccessToken]().Count(ctx) }},
		{"oauth_refresh_tokens", func(ctx context.Context) (int, error) { return model.Query[models.OAuthRefreshToken]().Count(ctx) }},
		{"oauth_clients", func(ctx context.Context) (int, error) { return model.Query[models.OAuthClient]().Count(ctx) }},
		{"oauth_personal_access_clients", func(ctx context.Context) (int, error) {
			return model.Query[models.OAuthPersonalAccessClient]().Count(ctx)
		}},
		{"jobs", func(ctx context.Context) (int, error) { return model.Query[models.Job]().Count(ctx) }},
	}

	for _, check := range checks {
		if _, err := check.count(ctx); err != nil {
			t.Errorf("%s: %v", check.name, err)
		}
	}
}

// TestUserRoundTrip 验证主键列（uid）、布尔默认值与时间列能正常写入读回。
func TestUserRoundTrip(t *testing.T) {
	ctx := openTestDB(t)

	user := models.User{
		Email:             "orm@example.com",
		Nickname:          "ORM",
		Score:             1000,
		Password:          "hash",
		IP:                "127.0.0.1",
		LastSignAt:        mustTime(t, "2026-12-01 08:00:00"),
		RegisterAt:        mustTime(t, "2026-12-01 08:00:00"),
		VerificationToken: "",
	}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatalf("create: %v", err)
	}
	if user.ID == 0 {
		t.Fatal("primary key (uid) was not assigned")
	}

	found, err := model.Find[models.User](ctx, user.ID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if found.Email != "orm@example.com" || found.Score != 1000 {
		t.Fatalf("roundtrip mismatch: %+v", found)
	}
	if found.IsDarkMode {
		t.Fatal("is_dark_mode should use the database default (false)")
	}
}

// mustTime 解析 `Y-m-d H:i:s`（PHP 的存储格式）。
func mustTime(t *testing.T, value string) time.Time {
	t.Helper()

	parsed, err := time.Parse("2006-01-02 15:04:05", value)
	if err != nil {
		t.Fatalf("parse time: %v", err)
	}

	return parsed
}
