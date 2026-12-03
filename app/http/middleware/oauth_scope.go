package middleware

import (
	"net/http"
	"strings"

	"go.laravel.com/web"

	"neoskin/internal/auth"
)

// OAuthScope 对应 Passport 的 CheckTokenForAnyScope：Bearer token 至少命中
// 一个 scope。通过 session 登录的请求不受限制（等价于 TransientToken 的 "*"）。
type OAuthScope struct {
	Any []string
}

// RequireScopes 构造 scope 校验中间件。
func RequireScopes(scopes ...string) OAuthScope {
	return OAuthScope{Any: scopes}
}

// Handle 校验 scope，未通过时返回 Passport 风格的 403。
func (m OAuthScope) Handle(r *web.Request, next web.Next) *web.Response {
	if !auth.HasAnyScope(r, m.Any...) {
		return web.JSON(map[string]any{
			"message": "Invalid scope(s) provided.",
		}).WithStatus(http.StatusForbidden)
	}

	return next(r)
}

// Signature 便于日志与排障。
func (m OAuthScope) Signature() string {
	return "neoskin.oauth.scope:" + strings.Join(m.Any, ",")
}
