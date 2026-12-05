package repo

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"

	models "neoskin/models"
)

// OAuthClient 是 oauth_clients 表的一行。
type OAuthClient struct {
	ID                   int
	UserID               *int
	Name                 string
	Secret               string
	Provider             string
	Redirect             string
	PersonalAccessClient bool
	PasswordClient       bool
	Revoked              bool
	CreatedAt            string
	UpdatedAt            string
}

// OAuthAuthCode 是 oauth_auth_codes 表的一行。
type OAuthAuthCode struct {
	ID        string
	UserID    int
	ClientID  int
	Scopes    []string
	Revoked   bool
	ExpiresAt string
}

// OAuthAccessToken 是 oauth_access_tokens 表的一行。
type OAuthAccessToken struct {
	ID        string
	UserID    *int
	ClientID  int
	Name      string
	Scopes    []string
	Revoked   bool
	CreatedAt string
	UpdatedAt string
	ExpiresAt string
}

// OAuthRefreshToken 是 oauth_refresh_tokens 表的一行。
type OAuthRefreshToken struct {
	ID            string
	AccessTokenID string
	Revoked       bool
	ExpiresAt     string
}

// OAuthRepository 是 OAuth2（Passport 兼容）五张表的访问层。
type OAuthRepository struct{ base }

// NewOAuthRepository 构造请求级仓储。
func NewOAuthRepository(ctx context.Context) *OAuthRepository {
	return &OAuthRepository{base{ctx: ctx}}
}

// mapOAuthClient 把框架模型转换为领域结构。
func mapOAuthClient(row models.OAuthClient) OAuthClient {
	client := OAuthClient{
		ID:                   int(row.ID),
		Name:                 row.Name,
		Secret:               nullable(row.Secret),
		Provider:             nullable(row.Provider),
		Redirect:             row.Redirect,
		PersonalAccessClient: row.PersonalAccessClient,
		PasswordClient:       row.PasswordClient,
		Revoked:              row.Revoked,
		CreatedAt:            timeTextPtr(row.CreatedAt),
		UpdatedAt:            timeTextPtr(row.UpdatedAt),
	}
	if row.UserID != nil {
		value := int(*row.UserID)
		client.UserID = &value
	}

	return client
}

// mapOAuthToken 把框架模型转换为领域结构。
func mapOAuthToken(row models.OAuthAccessToken) OAuthAccessToken {
	token := OAuthAccessToken{
		ID:        row.ID,
		ClientID:  int(row.ClientID),
		Name:      nullable(row.Name),
		Scopes:    parseStringArray(nullable(row.Scopes)),
		Revoked:   row.Revoked,
		CreatedAt: timeTextPtr(row.CreatedAt),
		UpdatedAt: timeTextPtr(row.UpdatedAt),
		ExpiresAt: timeTextPtr(row.ExpiresAt),
	}
	if row.UserID != nil {
		value := int(*row.UserID)
		token.UserID = &value
	}

	return token
}

// ClientsForUser 返回用户的 OAuth 客户端。
func (r *OAuthRepository) ClientsForUser(uid int) ([]OAuthClient, error) {
	rows, err := db.Table("oauth_clients").
		WhereEq("user_id", uid).
		OrderBy("id").
		Get[models.OAuthClient](r.ctx)
	if err != nil {
		return nil, err
	}

	result := make([]OAuthClient, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapOAuthClient(row))
	}

	return result, nil
}

// FindClient 按 id 查客户端。
func (r *OAuthRepository) FindClient(id int) (*OAuthClient, error) {
	row, err := db.Table("oauth_clients").WhereEq("id", id).First[models.OAuthClient](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	client := mapOAuthClient(row)

	return &client, nil
}

// CreateClient 新建客户端，返回自增 id。
func (r *OAuthRepository) CreateClient(uid int, name, secret, redirect string) (int, error) {
	stamp := now()
	id, err := db.Table("oauth_clients").InsertGetID(r.ctx, db.Values{
		"user_id":                uid,
		"name":                   name,
		"secret":                 secret,
		"redirect":               redirect,
		"personal_access_client": false,
		"password_client":        false,
		"revoked":                false,
		"created_at":             stamp,
		"updated_at":             stamp,
	})
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

// UpdateClient 修改客户端名称与回调地址。
func (r *OAuthRepository) UpdateClient(id int, name, redirect string) error {
	_, err := db.Table("oauth_clients").WhereEq("id", id).Update(r.ctx, db.Values{
		"name":       name,
		"redirect":   redirect,
		"updated_at": now(),
	})

	return err
}

// DeleteClient 删除客户端。
func (r *OAuthRepository) DeleteClient(id int) error {
	_, err := db.Table("oauth_clients").WhereEq("id", id).Delete(r.ctx)

	return err
}

// InsertAuthCode 写入授权码。
func (r *OAuthRepository) InsertAuthCode(code OAuthAuthCode) error {
	scopes, _ := json.Marshal(code.Scopes)

	return db.Table("oauth_auth_codes").Insert(r.ctx, db.Values{
		"id":         code.ID,
		"user_id":    code.UserID,
		"client_id":  code.ClientID,
		"scopes":     string(scopes),
		"revoked":    false,
		"expires_at": parseTime(code.ExpiresAt),
	})
}

// FindAuthCode 按 id 查授权码。
func (r *OAuthRepository) FindAuthCode(id string) (*OAuthAuthCode, error) {
	row, err := db.Table("oauth_auth_codes").WhereEq("id", id).First[models.OAuthAuthCode](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	code := OAuthAuthCode{
		ID:        row.ID,
		UserID:    int(row.UserID),
		ClientID:  int(row.ClientID),
		Scopes:    parseStringArray(nullable(row.Scopes)),
		Revoked:   row.Revoked,
		ExpiresAt: timeTextPtr(row.ExpiresAt),
	}

	return &code, nil
}

// RevokeAuthCode 撤销授权码。
func (r *OAuthRepository) RevokeAuthCode(id string) error {
	_, err := db.Table("oauth_auth_codes").WhereEq("id", id).Update(r.ctx, db.Values{"revoked": true})

	return err
}

// InsertAccessToken 写入访问令牌。
func (r *OAuthRepository) InsertAccessToken(token OAuthAccessToken) error {
	scopes, _ := json.Marshal(token.Scopes)

	return db.Table("oauth_access_tokens").Insert(r.ctx, db.Values{
		"id":         token.ID,
		"user_id":    token.UserID,
		"client_id":  token.ClientID,
		"name":       optional(token.Name),
		"scopes":     string(scopes),
		"revoked":    false,
		"created_at": parseTime(token.CreatedAt),
		"updated_at": parseTime(token.UpdatedAt),
		"expires_at": parseTime(token.ExpiresAt),
	})
}

// TokensForUser 返回用户的全部访问令牌（按创建时间倒序）。
func (r *OAuthRepository) TokensForUser(uid int) ([]OAuthAccessToken, error) {
	rows, err := db.Table("oauth_access_tokens").
		WhereEq("user_id", uid).
		OrderByDesc("created_at").
		Get[models.OAuthAccessToken](r.ctx)
	if err != nil {
		return nil, err
	}

	result := make([]OAuthAccessToken, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapOAuthToken(row))
	}

	return result, nil
}

// ActiveTokensForUser 对应 Passport 的 forUser()：未撤销、未过期且客户端有效。
func (r *OAuthRepository) ActiveTokensForUser(uid int) ([]OAuthAccessToken, error) {
	rows, err := db.Table("oauth_access_tokens as t").
		Join("oauth_clients as c", "c.id", "=", "t.client_id").
		WhereEq("t.user_id", uid).
		WhereEq("t.revoked", false).
		WhereEq("c.revoked", false).
		OrderByDesc("t.created_at").
		Select("t.id", "t.user_id", "t.client_id", "t.name", "t.scopes", "t.revoked",
			"t.created_at", "t.updated_at", "t.expires_at").
		Get[models.OAuthAccessToken](r.ctx)
	if err != nil {
		return nil, err
	}

	stamp := phpNow()
	active := make([]OAuthAccessToken, 0, len(rows))
	for _, row := range rows {
		token := mapOAuthToken(row)
		if token.ExpiresAt > stamp {
			active = append(active, token)
		}
	}

	return active, nil
}

// FindTokenForUser 对应 Passport 的 findForUser()：只返回有效 token。
func (r *OAuthRepository) FindTokenForUser(id string, uid int) (*OAuthAccessToken, error) {
	row, err := db.Table("oauth_access_tokens").
		WhereEq("id", id).
		WhereEq("user_id", uid).
		WhereEq("revoked", false).
		First[models.OAuthAccessToken](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	token := mapOAuthToken(row)
	if token.ExpiresAt <= phpNow() {
		return nil, nil
	}

	return &token, nil
}

// RevokeToken 撤销访问令牌。
func (r *OAuthRepository) RevokeToken(id string) error {
	_, err := db.Table("oauth_access_tokens").WhereEq("id", id).Update(r.ctx, db.Values{"revoked": true})

	return err
}

// InsertRefreshToken 写入刷新令牌。
func (r *OAuthRepository) InsertRefreshToken(token OAuthRefreshToken) error {
	return db.Table("oauth_refresh_tokens").Insert(r.ctx, db.Values{
		"id":              token.ID,
		"access_token_id": token.AccessTokenID,
		"revoked":         false,
		"expires_at":      parseTime(token.ExpiresAt),
	})
}

// FindRefreshToken 按 id 查刷新令牌。
func (r *OAuthRepository) FindRefreshToken(id string) (*OAuthRefreshToken, error) {
	row, err := db.Table("oauth_refresh_tokens").WhereEq("id", id).First[models.OAuthRefreshToken](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	token := OAuthRefreshToken{
		ID:            row.ID,
		AccessTokenID: row.AccessTokenID,
		Revoked:       row.Revoked,
		ExpiresAt:     timeTextPtr(row.ExpiresAt),
	}

	return &token, nil
}

// RevokeRefreshToken 撤销刷新令牌。
func (r *OAuthRepository) RevokeRefreshToken(id string) error {
	_, err := db.Table("oauth_refresh_tokens").WhereEq("id", id).Update(r.ctx, db.Values{"revoked": true})

	return err
}

// Scopes 返回全部 OAuth2 scope（name → description）。
func (r *OAuthRepository) Scopes() map[string]string {
	result := map[string]string{}

	rows, err := db.Table("scopes").Select("name", "description").Get[models.Scope](r.ctx)
	if err != nil {
		return result
	}
	for _, row := range rows {
		result[row.Name] = row.Description
	}

	return result
}

// FindAccessToken 按 id 查访问令牌。
func (r *OAuthRepository) FindAccessToken(id string) (*OAuthAccessToken, error) {
	row, err := db.Table("oauth_access_tokens").WhereEq("id", id).First[models.OAuthAccessToken](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	token := mapOAuthToken(row)

	return &token, nil
}

// FindPersonalClient 返回有效的个人访问客户端。
func (r *OAuthRepository) FindPersonalClient() (*OAuthClient, error) {
	row, err := db.Table("oauth_clients").
		WhereEq("personal_access_client", true).
		WhereEq("revoked", false).
		OrderBy("id").
		First[models.OAuthClient](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	client := mapOAuthClient(row)

	return &client, nil
}

// RevokeRefreshTokensForAccessToken 撤销某个 access token 关联的 refresh token。
func (r *OAuthRepository) RevokeRefreshTokensForAccessToken(accessTokenID string) error {
	_, err := db.Table("oauth_refresh_tokens").
		WhereEq("access_token_id", accessTokenID).
		Update(r.ctx, db.Values{"revoked": true})

	return err
}

// parseStringArray 解析 scopes JSON。
func parseStringArray(raw string) []string {
	var result []string
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &result)
	}

	return result
}

// phpNow 返回 PHP 风格的当前时间串，用于与数据库里的字面值比较。
func phpNow() string {
	return timeText(now())
}
