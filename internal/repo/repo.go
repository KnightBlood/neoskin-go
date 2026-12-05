package repo

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/db"

	"neoskin/internal/model"
	"neoskin/internal/php"
	models "neoskin/models"
)

// base 是所有仓储的公共部分：请求（或命令）上下文。
//
// 仓储是「请求级」对象：每个 handler / 命令在处理开始时构造一次，随后方法
// 统一在同一个 ctx 上执行。这样框架的 db 包能从 ctx 里取到应用连接、事务和
// 读副本，仓储方法本身不必再透传 ctx。
type base struct {
	ctx context.Context
}

// Context 返回构造仓储时传入的上下文，供需要转交给其他仓储的代码使用
// （例如 auth 用同一个请求上下文构造 OAuthRepository）。
func (b base) Context() context.Context { return b.ctx }

// insertID 写入一行并返回自增主键。
//
// 不能直接用框架的 InsertGetID：它在 PostgreSQL 分支固定拼 `RETURNING "id"`，
// 而本项目的自增主键有 uid / pid / tid / id 四种（PHP 侧表结构定死），
// 主键不叫 id 时那条语句会报 `column "id" does not exist`。
//
// 因此按方言分路：PostgreSQL 用 InsertReturning 指定主键列（它走 RETURNING），
// MySQL / MariaDB / SQLite 用 InsertGetID（走驱动层的 LastInsertId，与列名无关）。
// 这条差异在 DB-MATRIX.md 的「已知差异」里有记录。
func insertID(ctx context.Context, table, column string, values db.Values) (int, error) {
	if db.From(ctx).Dialect() == db.Postgres {
		id, err := db.Table(table).Select(column).InsertReturning[int64](ctx, values)
		if err != nil {
			return 0, err
		}

		return int(id), nil
	}

	id, err := db.Table(table).InsertGetID(ctx, values)
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

// timeText 把框架读出的时间格式化成 PHP 的 `Y-m-d H:i:s`。
//
// 框架把时间列统一按 UTC 读写：数据库里存的字面值就是 PHP 写入的本地时间
// （Asia/Shanghai 的墙上时间）。因此这里按 UTC 取「同一个字面值」，不能再
// 换算时区，否则与 PHP 数据相差 8 小时。
func timeText(value time.Time) string {
	if value.IsZero() {
		return ""
	}

	return value.UTC().Format("2006-01-02 15:04:05")
}

// timeTextPtr 处理可空时间列。
func timeTextPtr(value *time.Time) string {
	if value == nil {
		return ""
	}

	return timeText(*value)
}

// parseTime 把 PHP 风格的时间串（`Y-m-d H:i:s`）解析为 time.Time。
//
// 与 timeText 对称：按 UTC 解析，让框架写库时保留字面值。
func parseTime(value string) time.Time {
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.UTC)
	if err != nil {
		return time.Time{}
	}

	return parsed
}

// now 返回与 PHP date('Y-m-d H:i:s') 相同的墙上时间，供写入时间列使用。
func now() time.Time {
	return parseTime(php.Now())
}

// parseTimePtr 空串表示 NULL。
func parseTimePtr(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed := parseTime(value)

	return &parsed
}

// nullable 把可空字符串列读成普通字符串（NULL → ""）。
func nullable(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

// optional 把普通字符串写成可空列（"" → NULL）。
func optional(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}

// mapUser 把框架模型转换为领域模型（PHP 兼容的字符串时间）。
func mapUser(row models.User) *model.User {
	return &model.User{
		UID:           int(row.ID),
		Email:         row.Email,
		Nickname:      row.Nickname,
		Password:      row.Password,
		Permission:    int(row.Permission),
		Avatar:        int(row.Avatar),
		Score:         int(row.Score),
		Verified:      row.Verified,
		DarkMode:      row.IsDarkMode,
		Locale:        nullable(row.Locale),
		IP:            row.IP,
		RegisterAt:    timeText(row.RegisterAt),
		LastSignAt:    timeText(row.LastSignAt),
		Verification:  row.VerificationToken,
		RememberToken: nullable(row.RememberToken),
	}
}

// mapPlayer 把框架模型转换为领域模型。
func mapPlayer(row models.Player) model.Player {
	return model.Player{
		PID:          int(row.ID),
		UID:          int(row.UID),
		Name:         row.Name,
		TidSkin:      int(row.TidSkin),
		TidCape:      int(row.TidCape),
		LastModified: timeText(row.LastModified),
	}
}

// mapTexture 把框架模型转换为领域模型。
func mapTexture(row models.Texture) model.Texture {
	return model.Texture{
		Tid:      int(row.ID),
		Name:     row.Name,
		Type:     row.Type,
		Hash:     row.Hash,
		Size:     int(row.Size),
		Uploader: int(row.Uploader),
		Public:   row.Public != 0,
		UploadAt: timeText(row.UploadAt),
		Likes:    int(row.Likes),
	}
}

// like 生成 LIKE 的包含匹配模式，转义 % 与 _ 以匹配 PHP 的字符串搜索语义。
func like(keyword string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

	return "%" + replacer.Replace(keyword) + "%"
}
