// 核心表结构，逐列对齐 PHP `blessing-skin-server` 6.0.11 的迁移结果。
//
// 每个 createXxx 先检查表是否存在：存量库（PHP / 旧版 Go 安装器建的）里
// 这些表已经存在，直接跳过，只把迁移记录写入 migrations 表。
package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCoreTables(ctx context.Context) error {
	creators := []func(context.Context) error{
		createUsers,
		createPlayers,
		createTextures,
		createOptions,
		createUserCloset,
		createReports,
		createNotifications,
		createJobs,
		createLanguageLines,
		createScopes,
		createOAuthAuthCodes,
		createOAuthAccessTokens,
		createOAuthRefreshTokens,
		createOAuthClients,
		createOAuthPersonalAccessClients,
		createCommunications,
	}

	for _, create := range creators {
		if err := create(ctx); err != nil {
			return err
		}
	}

	return nil
}

// exists 判断表是否已经存在（存量库跳过建表）。
func exists(ctx context.Context, table string) (bool, error) {
	return schema.HasTable(ctx, table)
}

func createUsers(ctx context.Context) error {
	present, err := exists(ctx, "users")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.Increments("uid")
		table.String("email").Length(100)
		table.String("nickname").Length(50).Default("")
		table.String("locale").Length(255).Nullable()
		table.Integer("score")
		table.Integer("avatar").Default(0)
		table.String("password").Length(255)
		table.String("ip").Length(45)
		table.Boolean("is_dark_mode").Default(false)
		table.Integer("permission").Default(0)
		table.DateTime("last_sign_at")
		table.DateTime("register_at")
		table.Boolean("verified").Default(false)
		table.String("verification_token").Length(255).Default("")
		table.String("remember_token").Length(100).Nullable()
	})
}

func createPlayers(ctx context.Context) error {
	present, err := exists(ctx, "players")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "players", func(table *schema.Blueprint) {
		table.Increments("pid")
		table.Integer("uid")
		table.String("name").Length(50)
		table.Integer("tid_cape").Default(0)
		table.DateTime("last_modified")
		table.Integer("tid_skin").Default(-1)
	})
}

func createTextures(ctx context.Context) error {
	present, err := exists(ctx, "textures")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "textures", func(table *schema.Blueprint) {
		table.Increments("tid")
		table.String("name").Length(50)
		table.String("type").Length(10)
		table.String("hash").Length(64)
		table.Integer("size")
		table.Integer("uploader")
		table.TinyInteger("public")
		table.DateTime("upload_at")
		table.Integer("likes").Unsigned().Default(0)
	})
}

func createOptions(ctx context.Context) error {
	present, err := exists(ctx, "options")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "options", func(table *schema.Blueprint) {
		table.Increments("id")
		table.String("option_name").Length(50)
		table.LongText("option_value")
	})
}

func createUserCloset(ctx context.Context) error {
	present, err := exists(ctx, "user_closet")
	if err != nil || present {
		return err
	}

	// 关联表没有主键，与 PHP 的 `$table->integer(...)` 两张列一致。
	return schema.Create(ctx, "user_closet", func(table *schema.Blueprint) {
		table.Integer("user_uid")
		table.Integer("texture_tid")
		table.Text("item_name").Nullable()
	})
}

func createReports(ctx context.Context) error {
	present, err := exists(ctx, "reports")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "reports", func(table *schema.Blueprint) {
		table.Increments("id")
		table.Integer("tid")
		table.Integer("uploader")
		table.Integer("reporter")
		table.LongText("reason")
		table.Integer("status")
		table.DateTime("report_at")
	})
}

func createNotifications(ctx context.Context) error {
	present, err := exists(ctx, "notifications")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "notifications", func(table *schema.Blueprint) {
		table.String("id").Length(36).Primary()
		table.String("type").Length(255)
		table.String("notifiable_type").Length(255)
		table.BigInteger("notifiable_id").Unsigned()
		table.Text("data")
		table.Timestamp("read_at").Nullable()
		table.Timestamp("created_at").Nullable()
		table.Timestamp("updated_at").Nullable()
		table.Index("notifiable_type", "notifiable_id")
	})
}

func createJobs(ctx context.Context) error {
	present, err := exists(ctx, "jobs")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "jobs", func(table *schema.Blueprint) {
		table.BigIncrements("id")
		table.String("queue").Length(255)
		table.LongText("payload")
		table.TinyInteger("attempts").Unsigned()
		table.Integer("reserved_at").Unsigned().Nullable()
		table.Integer("available_at").Unsigned()
		table.Integer("created_at").Unsigned()
		table.Index("queue")
	})
}

func createLanguageLines(ctx context.Context) error {
	present, err := exists(ctx, "language_lines")
	if err != nil || present {
		return err
	}

	// `group` / `key` 是 MySQL 保留字，schema builder 会按方言加引号。
	return schema.Create(ctx, "language_lines", func(table *schema.Blueprint) {
		table.Increments("id")
		table.String("group").Length(255)
		table.String("key").Length(255)
		table.Text("text")
		table.Timestamp("created_at").Nullable()
		table.Timestamp("updated_at").Nullable()
		table.Index("group")
	})
}

func createScopes(ctx context.Context) error {
	present, err := exists(ctx, "scopes")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "scopes", func(table *schema.Blueprint) {
		table.Increments("id")
		table.String("name").Length(255)
		table.String("description").Length(255)
		table.Unique("name")
	})
}

func createOAuthAuthCodes(ctx context.Context) error {
	present, err := exists(ctx, "oauth_auth_codes")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "oauth_auth_codes", func(table *schema.Blueprint) {
		table.String("id").Length(100).Primary()
		table.BigInteger("user_id").Unsigned()
		table.BigInteger("client_id").Unsigned()
		table.Text("scopes").Nullable()
		table.Boolean("revoked")
		table.DateTime("expires_at").Nullable()
		table.Index("user_id")
	})
}

func createOAuthAccessTokens(ctx context.Context) error {
	present, err := exists(ctx, "oauth_access_tokens")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "oauth_access_tokens", func(table *schema.Blueprint) {
		table.String("id").Length(100).Primary()
		table.BigInteger("user_id").Unsigned().Nullable()
		table.BigInteger("client_id").Unsigned()
		table.String("name").Length(255).Nullable()
		table.Text("scopes").Nullable()
		table.Boolean("revoked")
		table.Timestamp("created_at").Nullable()
		table.Timestamp("updated_at").Nullable()
		table.DateTime("expires_at").Nullable()
		table.Index("user_id")
	})
}

func createOAuthRefreshTokens(ctx context.Context) error {
	present, err := exists(ctx, "oauth_refresh_tokens")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "oauth_refresh_tokens", func(table *schema.Blueprint) {
		table.String("id").Length(100).Primary()
		table.String("access_token_id").Length(100)
		table.Boolean("revoked")
		table.DateTime("expires_at").Nullable()
		table.Index("access_token_id")
	})
}

func createOAuthClients(ctx context.Context) error {
	present, err := exists(ctx, "oauth_clients")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "oauth_clients", func(table *schema.Blueprint) {
		table.BigIncrements("id")
		table.BigInteger("user_id").Unsigned().Nullable()
		table.String("name").Length(255)
		table.String("secret").Length(100).Nullable()
		table.String("provider").Length(255).Nullable()
		table.Text("redirect")
		table.Boolean("personal_access_client")
		table.Boolean("password_client")
		table.Boolean("revoked")
		table.Timestamp("created_at").Nullable()
		table.Timestamp("updated_at").Nullable()
		table.Index("user_id")
	})
}

func createOAuthPersonalAccessClients(ctx context.Context) error {
	present, err := exists(ctx, "oauth_personal_access_clients")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "oauth_personal_access_clients", func(table *schema.Blueprint) {
		table.BigIncrements("id")
		table.BigInteger("client_id").Unsigned()
		table.Timestamp("created_at").Nullable()
		table.Timestamp("updated_at").Nullable()
	})
}

func createCommunications(ctx context.Context) error {
	present, err := exists(ctx, "communications")
	if err != nil || present {
		return err
	}

	return schema.Create(ctx, "communications", func(table *schema.Blueprint) {
		table.BigIncrements("id")
		table.Integer("author_id").Unsigned().Nullable()
		table.String("legacy_key").Length(100).Nullable()
		table.String("delivery_token").Length(32).Nullable()
		table.String("title").Length(100)
		table.String("kind").Length(16).Default("announcement")
		table.String("status").Length(16).Default("draft")
		table.String("locale").Length(20).Default("")
		table.String("editor").Length(16).Default("blocks")
		table.LongText("source").Nullable()
		table.LongText("blocks").Nullable()
		table.Text("audience").Nullable()
		table.Timestamp("published_at").Nullable()
		table.Timestamp("created_at").Nullable()
		table.Timestamp("updated_at").Nullable()
		table.Unique("legacy_key")
		table.Index("status")
	})
}
