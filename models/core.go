// Package models 是 NeoSkin 的 ORM 模型（laravel-go 的 model 层）。
//
// 约定：框架把名为 ID 的字段当作主键，列名用 `db` 标签映射回 PHP 的原列名
// （users.uid、players.pid、textures.tid）。可空列用指针，带数据库默认值的列
// 加 `db:",default"`，这样 Create 会省略该列、让数据库默认值生效。
//
// `user_closet` 没有主键，无法用 model 表示，改用查询构造器（见 internal/repo）。
package models

import "time"

// User 对应 `users` 表。
type User struct {
	ID                int64     `json:"uid" db:"uid"`
	Email             string    `json:"email"`
	Nickname          string    `json:"nickname"`
	Locale            *string   `json:"locale"`
	Score             int64     `json:"score"`
	Avatar            int64     `json:"avatar" db:",default"`
	Password          string    `json:"password"`
	IP                string    `json:"ip"`
	IsDarkMode        bool      `json:"is_dark_mode" db:",default"`
	Permission        int64     `json:"permission" db:",default"`
	LastSignAt        time.Time `json:"last_sign_at"`
	RegisterAt        time.Time `json:"register_at"`
	Verified          bool      `json:"verified" db:",default"`
	VerificationToken string    `json:"verification_token" db:",default"`
	RememberToken     *string   `json:"remember_token"`
}

// TableName 覆盖默认表名（默认会推导成 users，这里显式声明便于阅读）。
func (User) TableName() string { return "users" }

// Player 对应 `players` 表（一个用户可绑定多个角色）。
type Player struct {
	ID           int64     `json:"pid" db:"pid"`
	UID          int64     `json:"uid"`
	Name         string    `json:"name"`
	TidCape      int64     `json:"tid_cape" db:",default"`
	LastModified time.Time `json:"last_modified"`
	TidSkin      int64     `json:"tid_skin" db:",default"`
}

// TableName 覆盖默认表名。
func (Player) TableName() string { return "players" }

// Texture 对应 `textures` 表。
//
// `type` 是 Go 关键字之外的普通列名，`public` 是 PostgreSQL 保留字；
// 查询构造器会给标识符加引号，因此都可以直接用。
type Texture struct {
	ID       int64  `json:"tid" db:"tid"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Hash     string `json:"hash"`
	Size     int64  `json:"size"`
	Uploader int64  `json:"uploader"`
	// Public 在 PHP 侧是 `tinyInteger`（0 私有 / 1 公开 / 2 私密分享）。
	// PostgreSQL 的 `tinyInteger` 落成 int2，绑 bool 会报
	// `unable to encode true into binary format for int2`，所以按整数读。
	Public   int64     `json:"public"`
	UploadAt time.Time `json:"upload_at"`
	Likes    int64     `json:"likes" db:",default"`
}

// TableName 覆盖默认表名。
func (Texture) TableName() string { return "textures" }

// Option 对应 `options` 表（站点配置）。
type Option struct {
	ID          int64  `json:"id"`
	OptionName  string `json:"option_name"`
	OptionValue string `json:"option_value"`
}

// TableName 覆盖默认表名。
func (Option) TableName() string { return "options" }
