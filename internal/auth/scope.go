package auth

import (
	"go.laravel.com/web"

	"neoskin/internal/oauth"
	"neoskin/internal/php"
	"neoskin/internal/repo"
	"neoskin/internal/runtime"
)

// BearerToken 解析并校验 Authorization: Bearer <JWT>。
// 返回 nil 表示请求没有携带 Bearer token 或 token 无效。
func BearerToken(r *web.Request, users *repo.UserRepository) (*repo.OAuthAccessToken, error) {
	raw := r.BearerToken()
	if raw == "" {
		return nil, nil
	}

	keys, err := oauth.RuntimeKeys()
	if err != nil {
		return nil, nil
	}
	claims := oauth.VerifyRS256(raw, keys)
	if claims == nil {
		return nil, nil
	}
	jti, _ := claims["jti"].(string)
	if jti == "" {
		return nil, nil
	}

	repository := repo.NewOAuthRepository(users.DB, users.Dialect)
	token, err := repository.FindAccessToken(jti)
	if err != nil {
		return nil, err
	}
	if token == nil || token.Revoked || token.ExpiresAt <= php.Now() {
		return nil, nil
	}

	return token, nil
}

// Authenticate 中间件解析 Bearer token 并把 scope 写入请求上下文，
// 供 OAuthScope 中间件判断。使用 session 登录时不写入 scope（等价于
// Passport 的 transient token，拥有全部权限）。
type Authenticate struct{}

func (Authenticate) Handle(r *web.Request, next web.Next) *web.Response {
	conn, dialect, err := runtime.Connection()
	if err != nil {
		return web.Fail(err)
	}

	users := repo.NewUserRepository(conn, dialect)
	token, err := BearerToken(r, users)
	if err != nil {
		return web.Fail(err)
	}
	if token != nil {
		r = WithScopes(r, token.Scopes)
	}

	return next(r)
}

// HasAnyScope 判断当前请求是否满足 scope。
// Passport 的 session 登录（transient token）拥有全部权限，因此无 Bearer token 时直接通过。
func HasAnyScope(r *web.Request, required ...string) bool {
	if len(required) == 0 {
		return true
	}
	granted := CurrentTokenScopes(r)
	if granted == nil {
		return true
	}
	for _, scope := range granted {
		if scope == "*" {
			return true
		}
	}
	for _, want := range required {
		for _, scope := range granted {
			if scope == want {
				return true
			}
		}
	}

	return false
}
