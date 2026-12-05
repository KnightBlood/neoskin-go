// 内容类模型：举报、通知、站内公告、语言包覆盖、OAuth scope。
package models

import "time"

// Report 对应 `reports` 表（纹理举报）。
type Report struct {
	ID       int64     `json:"id"`
	Tid      int64     `json:"tid"`
	Uploader int64     `json:"uploader"`
	Reporter int64     `json:"reporter"`
	Reason   string    `json:"reason"`
	Status   int64     `json:"status"`
	ReportAt time.Time `json:"report_at"`
}

// TableName 覆盖默认表名。
func (Report) TableName() string { return "reports" }

// Notification 对应 `notifications` 表（Laravel 通知）。
//
// 主键是 36 位 UUID 字符串；`data` 是 JSON 文本，保留字符串类型交给上层解析。
type Notification struct {
	ID             string     `json:"id"`
	Type           string     `json:"type"`
	NotifiableType string     `json:"notifiable_type"`
	NotifiableID   int64      `json:"notifiable_id"`
	Data           string     `json:"data"`
	ReadAt         *time.Time `json:"read_at"`
	CreatedAt      *time.Time `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
}

// TableName 覆盖默认表名。
func (Notification) TableName() string { return "notifications" }

// Communication 对应 `communications` 表（站点公告/通信）。
type Communication struct {
	ID            int64      `json:"id"`
	AuthorID      *int64     `json:"author_id"`
	LegacyKey     *string    `json:"legacy_key"`
	DeliveryToken *string    `json:"delivery_token"`
	Title         string     `json:"title"`
	Kind          string     `json:"kind" db:",default"`
	Status        string     `json:"status" db:",default"`
	Locale        string     `json:"locale" db:",default"`
	Editor        string     `json:"editor" db:",default"`
	Source        *string    `json:"source"`
	Blocks        *string    `json:"blocks"`
	Audience      *string    `json:"audience"`
	PublishedAt   *time.Time `json:"published_at"`
	CreatedAt     *time.Time `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at"`
}

// TableName 覆盖默认表名。
func (Communication) TableName() string { return "communications" }

// LanguageLine 对应 `language_lines` 表（后台翻译覆盖）。
//
// `group` 与 `key` 是 MySQL 保留字，查询构造器会按方言加引号。
type LanguageLine struct {
	ID        int64      `json:"id"`
	Group     string     `json:"group"`
	Key       string     `json:"key"`
	Text      string     `json:"text"`
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// TableName 覆盖默认表名。
func (LanguageLine) TableName() string { return "language_lines" }

// Scope 对应 `scopes` 表（OAuth2 scope）。
type Scope struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// TableName 覆盖默认表名。
func (Scope) TableName() string { return "scopes" }
