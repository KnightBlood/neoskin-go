package middleware

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/web"
)

// ThrottleMiddleware 复刻 Laravel 路由注解 `throttle:N,M`
// （Illuminate\Routing\Middleware\ThrottleRequests + 固定窗口限流）：
// 以「方法|路径|IP」为签名计数，decaySeconds 秒内最多 maxAttempts 次，
// 超限返回 429（响应体 "Too Many Attempts."，带 Retry-After 与 X-RateLimit-* 头）。
//
// 计数放在进程内：单实例部署与 Laravel 的默认 cache 驱动语义一致；
// 多实例部署时应换成共享存储（Redis / 数据库）。
type ThrottleMiddleware struct {
	MaxAttempts  int
	DecaySeconds time.Duration
	// OnlyAPI 对应 PHP api 中间件组的全局 throttle:60,1：仅作用于 /api
	// 前缀，且 APP_ENV=testing 时跳过（与 PHP RouteServiceProvider 一致）。
	OnlyAPI bool

	mu      sync.Mutex
	windows map[string]*throttleWindow
}

type throttleWindow struct {
	count int
	reset time.Time
}

// Throttle 复刻单条路由的 `throttle:N,M`（N 次/decaySeconds 秒）。
func Throttle(maxAttempts, decaySeconds int) *ThrottleMiddleware {
	return &ThrottleMiddleware{
		MaxAttempts:  maxAttempts,
		DecaySeconds: time.Duration(decaySeconds) * time.Second,
	}
}

// APIThrottle 对应 api 中间件组的 throttle:60,1（每分钟 60 次/IP）。
func APIThrottle(maxAttempts int) *ThrottleMiddleware {
	return &ThrottleMiddleware{
		MaxAttempts:  maxAttempts,
		DecaySeconds: time.Minute,
		OnlyAPI:      true,
	}
}

// Signature 便于日志与排障。
func (m *ThrottleMiddleware) Signature() string {
	return fmt.Sprintf("neoskin.throttle:%d:%d:%v", m.MaxAttempts, int(m.DecaySeconds.Seconds()), m.OnlyAPI)
}

// Handle 执行限流。
func (m *ThrottleMiddleware) Handle(r *web.Request, next web.Next) *web.Response {
	if m.OnlyAPI {
		if appEnv() == "testing" || !strings.HasPrefix(r.URL.Path, "/api") {
			return next(r)
		}
	}

	key := rateSignatureKey(r.Method, r.URL.Path, r.IP())
	allowed, remaining, reset := m.hit(key)

	if !allowed {
		retryAfter := int(time.Until(reset).Seconds())
		if retryAfter < 0 {
			retryAfter = 0
		}

		return web.Text("Too Many Attempts.").
			WithStatus(http.StatusTooManyRequests).
			WithHeader("Retry-After", strconv.Itoa(retryAfter)).
			WithHeader("X-RateLimit-Limit", strconv.Itoa(m.MaxAttempts)).
			WithHeader("X-RateLimit-Remaining", "0").
			WithHeader("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Duration(retryAfter)*time.Second).Unix(), 10))
	}

	return next(r).
		WithHeader("X-RateLimit-Limit", strconv.Itoa(m.MaxAttempts)).
		WithHeader("X-RateLimit-Remaining", strconv.Itoa(remaining)).
		WithHeader("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
}

// hit 在固定窗口内自增计数并返回是否放行。
func (m *ThrottleMiddleware) hit(key string) (allowed bool, remaining int, reset time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.windows == nil {
		m.windows = map[string]*throttleWindow{}
	}

	now := time.Now()
	window, ok := m.windows[key]
	if !ok || now.After(window.reset) {
		window = &throttleWindow{reset: now.Add(m.DecaySeconds)}
		m.windows[key] = window
	}

	if window.count >= m.MaxAttempts {
		return false, 0, window.reset
	}
	window.count++

	return true, m.MaxAttempts - window.count, window.reset
}

// rateSignatureKey 对应 Laravel Request::fingerprint（路由方法+URI+IP）。
func rateSignatureKey(method, path, ip string) string {
	sum := sha1.Sum([]byte(method + "|" + path + "|" + ip))

	return "throttle:" + hex.EncodeToString(sum[:])
}
