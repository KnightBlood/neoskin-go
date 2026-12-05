// OAuth2（Passport 兼容）相关的五张表。
package models

import "time"

// OAuthAuthCode 对应 `oauth_auth_codes` 表。
type OAuthAuthCode struct {
	ID        string     `json:"id"`
	UserID    int64      `json:"user_id"`
	ClientID  int64      `json:"client_id"`
	Scopes    *string    `json:"scopes"`
	Revoked   bool       `json:"revoked"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// TableName 覆盖默认表名。
func (OAuthAuthCode) TableName() string { return "oauth_auth_codes" }

// OAuthAccessToken 对应 `oauth_access_tokens` 表。
type OAuthAccessToken struct {
	ID        string     `json:"id"`
	UserID    *int64     `json:"user_id"`
	ClientID  int64      `json:"client_id"`
	Name      *string    `json:"name"`
	Scopes    *string    `json:"scopes"`
	Revoked   bool       `json:"revoked"`
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// TableName 覆盖默认表名。
func (OAuthAccessToken) TableName() string { return "oauth_access_tokens" }

// OAuthRefreshToken 对应 `oauth_refresh_tokens` 表。
type OAuthRefreshToken struct {
	ID            string     `json:"id"`
	AccessTokenID string     `json:"access_token_id"`
	Revoked       bool       `json:"revoked"`
	ExpiresAt     *time.Time `json:"expires_at"`
}

// TableName 覆盖默认表名。
func (OAuthRefreshToken) TableName() string { return "oauth_refresh_tokens" }

// OAuthClient 对应 `oauth_clients` 表。
type OAuthClient struct {
	ID                   int64      `json:"id"`
	UserID               *int64     `json:"user_id"`
	Name                 string     `json:"name"`
	Secret               *string    `json:"secret"`
	Provider             *string    `json:"provider"`
	Redirect             string     `json:"redirect"`
	PersonalAccessClient bool       `json:"personal_access_client"`
	PasswordClient       bool       `json:"password_client"`
	Revoked              bool       `json:"revoked"`
	CreatedAt            *time.Time `json:"created_at"`
	UpdatedAt            *time.Time `json:"updated_at"`
}

// TableName 覆盖默认表名。
func (OAuthClient) TableName() string { return "oauth_clients" }

// OAuthPersonalAccessClient 对应 `oauth_personal_access_clients` 表。
type OAuthPersonalAccessClient struct {
	ID        int64      `json:"id"`
	ClientID  int64      `json:"client_id"`
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// TableName 覆盖默认表名。
func (OAuthPersonalAccessClient) TableName() string { return "oauth_personal_access_clients" }

// Job 对应 `jobs` 表（队列）。
//
// created_at / available_at / reserved_at 是 Unix 秒（整数），不是时间类型，
// 因此框架不会自动维护时间戳，写入时由调用方提供。
type Job struct {
	ID          int64  `json:"id"`
	Queue       string `json:"queue"`
	Payload     string `json:"payload"`
	Attempts    int64  `json:"attempts"`
	ReservedAt  *int64 `json:"reserved_at"`
	AvailableAt int64  `json:"available_at"`
	CreatedAt   int64  `json:"created_at"`
}

// TableName 覆盖默认表名。
func (Job) TableName() string { return "jobs" }
