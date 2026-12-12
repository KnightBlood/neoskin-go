package captcha

import (
	"context"
	"crypto/sha1"
	"fmt"
	"time"

	"go.laravel.com/cache"
)

// loginFailTTL 对应 PHP `Cache::put(key, $loginFails, 3600)`：每次失败都会
// 把过期时间重新刷到「当前时刻 + 1 小时」，即滑动窗口（而非固定窗口）。
const loginFailTTL = time.Hour

// loginFailKey 复刻 PHP 的缓存键 `sha1('login_fails_'.$ip)`。
func loginFailKey(ip string) string {
	return fmt.Sprintf("%x", sha1.Sum([]byte("login_fails_"+ip)))
}

// LoginFailCount 返回该 IP 当前失败次数，等价 PHP `Cache::get($key, 0)`：
// 键缺失或已过期都视为 0。计数交给框架缓存后端（array/file/database/redis），
// 因此重启后仍保留、多实例共享，与 PHP 行为对齐。
func LoginFailCount(ctx context.Context, ip string) int {
	if ip == "" {
		return 0
	}
	count, ok, err := cache.Get[int](ctx, loginFailKey(ip))
	if err != nil || !ok {
		return 0
	}

	return count
}

// LoginFailIncrement 使失败次数加一并刷新 1 小时 TTL。
//
// 采用 `get → +1 → put(1h)` 而不是缓存的 Increment/IncrementOrAdd——后者保留
// 首次写入的 TTL（固定窗口），会把 PHP 的「每次失败滑动 1 小时」改成「首次失败起
// 1 小时」，偏离原版语义。put 每次重新计时，等价 `Cache::put($key, ++$n, 3600)`。
func LoginFailIncrement(ctx context.Context, ip string) int {
	if ip == "" {
		return 0
	}
	key := loginFailKey(ip)
	current, _, _ := cache.Get[int](ctx, key)
	next := current + 1
	if err := cache.Put(ctx, key, next, loginFailTTL); err != nil {
		return current
	}

	return next
}

// LoginFailReset 在登录成功后清零（`Cache::forget($key)`）。
func LoginFailReset(ctx context.Context, ip string) {
	if ip == "" {
		return
	}
	_ = cache.Forget(ctx, loginFailKey(ip))
}
