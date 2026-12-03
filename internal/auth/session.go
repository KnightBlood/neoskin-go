package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/web"

	"neoskin/internal/laravel"
	"neoskin/internal/model"
	"neoskin/internal/repo"
)

// SessionKey 与 Laravel SessionGuard 一致：login_web_ + sha1("Illuminate\Auth\SessionGuard")。
const SessionKey = "login_web_59ba36addc2b2f9401580f014c7f58ea4e30989d"

// passwordHashKey 对应 Laravel 的 session('password_hash_'.$this->name)。
const passwordHashKey = "password_hash_59ba36addc2b2f9401580f014c7f58ea4e30989d"

// RememberCookieName 与 Laravel SessionGuard::getRecallerName 一致：
// remember_web_ + 同一 sha1 后缀。
const RememberCookieName = "remember_web_59ba36addc2b2f9401580f014c7f58ea4e30989d"

// rememberDuration 对应 Laravel cookie `forever`（config("auth.reminders.expire")
// 默认 2628000 分钟，即 5 年）。
const rememberDuration = 2628000 * time.Minute

// passwordMACFallbackKey 对应 Laravel SessionGuard::hashPasswordForCookie 的
// `$this->hashKey ?? 'base-key-for-password-hash-mac'` 兜底（APP_KEY 缺失时）。
const passwordMACFallbackKey = "base-key-for-password-hash-mac"

// ErrNoSession 表示请求没有会话（例如落在无 session 中间件的路由上）。
var ErrNoSession = errors.New("session is not available")

// CurrentUID 从会话读取登录用户 ID，未登录返回 0。
func CurrentUID(r *web.Request) int {
	session := r.Session()
	if session == nil {
		return 0
	}

	switch typed := session.Get(SessionKey).(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case string:
		var uid int
		_, _ = fmt.Sscan(typed, &uid)
		return uid
	}

	return 0
}

// CurrentUser 解析当前用户：会话 → Bearer token → remember cookie。
//
// 返回的第二个值是该请求应继续使用的副本：Bearer token 命中时它带着 scope，
// 调用方必须用返回值替换 r 再继续处理，否则 scope 传不下去。
func CurrentUser(r *web.Request, users *repo.UserRepository) (*model.User, *web.Request, error) {
	uid := CurrentUID(r)

	if uid <= 0 {
		token, err := BearerToken(r, users)
		if err != nil {
			return nil, r, err
		}
		if token != nil && token.UserID != nil {
			uid = *token.UserID
			r = WithScopes(r, token.Scopes)
		}
	}

	if uid <= 0 {
		// Laravel SessionGuard::user()：session 未命中时回退 remember
		// cookie（Auth::login($user, $keep) 下发的长效 cookie）。
		user := recallUser(r, users)
		if user != nil {
			uid = user.UID
			if session := r.Session(); session != nil {
				session.Put(SessionKey, uid)
			}
		}
	}

	if uid <= 0 {
		return nil, r, nil
	}

	user, err := users.FindByID(uid)

	return user, r, err
}

// recallUser 对应 Laravel SessionGuard::userFromRecaller：解析 remember
// cookie（id|token|password-mac），数据库中 remember_token 与密码 HMAC 同时
// 匹配才通过（密码修改后旧 cookie 自动失效，与 PHP hash 校验等价）。
func recallUser(r *web.Request, users *repo.UserRepository) *model.User {
	parts := strings.Split(cookieValue(r, RememberCookieName), "|")
	if len(parts) != 3 {
		return nil
	}

	var uid int
	if _, err := fmt.Sscan(parts[0], &uid); err != nil || uid <= 0 {
		return nil
	}
	token, mac := parts[1], parts[2]
	if token == "" || mac == "" {
		return nil
	}

	user, err := users.FindByID(uid)
	if err != nil || user == nil {
		return nil
	}
	if user.RememberToken == "" || !hmacEqual(user.RememberToken, token) {
		return nil
	}
	if !hmacEqual(passwordMAC(user.Password), mac) {
		return nil
	}

	return user
}

// Login 对应 Laravel SessionGuard::login：写会话、轮换会话 ID（session
// fixation 防护），并可选建立 remember cookie。
//
// 返回需要附加到响应上的 cookie。会话 cookie 由 StartSession 中间件自行写出，
// 但 remember cookie 必须由调用方挂到最终响应，否则浏览器收不到。
func Login(r *web.Request, users *repo.UserRepository, uid int, remember bool) ([]*http.Cookie, error) {
	session := r.Session()
	if session == nil {
		return nil, ErrNoSession
	}

	session.Put(SessionKey, uid)
	session.Regenerate()

	if !remember {
		return nil, nil
	}

	user, err := users.FindByID(uid)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, nil
	}

	token := user.RememberToken
	// Laravel ensureRememberTokenIsSet：token 为空时先轮换一个新值。
	if token == "" {
		token = randomString(60)
		if err := users.UpdateRememberToken(user.UID, token); err != nil {
			return nil, err
		}
	}
	// Laravel 还会写 session('password_hash_<name>')，保持同键名。
	session.Put(passwordHashKey, passwordMAC(user.Password))

	return []*http.Cookie{
		rememberCookie(rememberCookieValue(uid, token, passwordMAC(user.Password))),
	}, nil
}

// Logout 对应 Laravel SessionGuard::logout：清除会话身份；remember cookie
// 存在时下发过期 cookie；remember_token 非空时轮换（cycleRememberToken），
// 使所有已记住设备失效。
func Logout(r *web.Request, users *repo.UserRepository) ([]*http.Cookie, error) {
	session := r.Session()
	if session == nil {
		return nil, ErrNoSession
	}

	uid := CurrentUID(r)
	session.Forget(SessionKey)

	hasCookie := cookieValue(r, RememberCookieName) != ""
	var cookies []*http.Cookie
	if hasCookie {
		cookies = append(cookies, cookie.Forget(RememberCookieName))
	}

	// 会话已过期但 remember cookie 仍有效时（Laravel 的 user() 也会经
	// recaller 找回用户），同样轮换其 token。
	var user *model.User
	if uid > 0 {
		user, _ = users.FindByID(uid)
	} else if hasCookie {
		user = recallUser(r, users)
	}
	if user != nil && user.RememberToken != "" {
		if err := users.UpdateRememberToken(user.UID, randomString(60)); err != nil {
			return cookies, err
		}
	}

	return cookies, nil
}

// rememberCookieValue 组装 cookie 内容 `uid|token|password-mac`。与 PHP 的
// 偏差：Laravel 会整体加密 cookie 值；Go 版不做加密而是以 NEOSKIN_APP_KEY
// 作为 HMAC key 保证不可伪造，第三段语义与 PHP hash 校验等价。
func rememberCookieValue(uid int, token, mac string) string {
	return fmt.Sprintf("%d|%s|%s", uid, token, mac)
}

func rememberCookie(value string) *http.Cookie {
	return &http.Cookie{
		Name:     RememberCookieName,
		Value:    value,
		Path:     "/",
		Expires:  time.Now().Add(rememberDuration),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

// passwordMAC 对应 Laravel SessionGuard::hashPasswordForCookie：
// hash_hmac('sha256', password, key)。key 优先取 NEOSKIN_APP_KEY。
func passwordMAC(passwordHash string) string {
	key, err := laravel.Key()
	if err != nil || len(key) == 0 {
		key = []byte(passwordMACFallbackKey)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(passwordHash))

	return hex.EncodeToString(mac.Sum(nil))
}

func hmacEqual(a, b string) bool {
	return hmac.Equal([]byte(a), []byte(b))
}

func cookieValue(r *web.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil || c == nil {
		return ""
	}

	return c.Value
}

// AttachCookies 把 cookie 挂到响应上，便于 handler 一行完成。
func AttachCookies(resp *web.Response, cookies []*http.Cookie) *web.Response {
	for _, c := range cookies {
		resp = resp.WithCookie(c)
	}

	return resp
}

// scopeKey 保存 Bearer token 授予的 scope；session 登录时不写入。
type scopeKey struct{}

// WithScopes 返回带上 token scope 的请求副本。
func WithScopes(r *web.Request, scopes []string) *web.Request {
	if scopes == nil {
		scopes = []string{}
	}

	return r.WithContext(context.WithValue(r.Context(), scopeKey{}, scopes))
}

// CurrentTokenScopes 返回 Bearer token 的 scope；session 请求返回 nil。
func CurrentTokenScopes(r *web.Request) []string {
	value := r.Context().Value(scopeKey{})
	if value == nil {
		return nil
	}
	scopes, _ := value.([]string)

	return scopes
}
