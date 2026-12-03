package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/web"

	httpctx "neoskin/app/http/httpctx"
	"neoskin/internal/i18n"
)

type localeKey struct{}

// Locale 复刻 DetectLanguagePrefer：lang 参数 → cookie → Accept-Language →
// 默认值，并回写 locale cookie（120 分钟）。
//
// laravel-go 的中间件不可变地传递请求，因此 locale 放进请求 context，
// cookie 挂在返回的响应上，而不是像 Goravel 那样就地修改上下文。
type Locale struct {
	Default string
}

// DetectLocale 构造语言检测中间件。
func DetectLocale(defaultLocale string) Locale {
	return Locale{Default: defaultLocale}
}

// Handle 解析并注入 locale。
func (m Locale) Handle(r *web.Request, next web.Next) *web.Response {
	locale := strings.TrimSpace(queryOrInput(r, "lang"))
	if locale == "" {
		locale = r.CookieValue("locale")
	}
	if locale == "" {
		locale = preferredLanguage(r.Header.Get("Accept-Language"))
	}
	if locale == "" {
		locale = m.Default
	}
	locale = i18n.Canonical(locale)

	r = r.WithContext(context.WithValue(r.Context(), localeKey{}, locale))

	res := next(r)

	return res.WithCookie(&http.Cookie{
		Name: "locale", Value: locale, Path: "/",
		Expires:  time.Now().Add(120 * time.Minute),
		SameSite: http.SameSiteLaxMode,
	})
}

// LocaleOf 返回当前请求的 locale。
func LocaleOf(ctx httpctx.Context) string {
	if locale := LocaleOfRequest(ctx.Raw()); locale != "" {
		return locale
	}

	return "zh_CN"
}

// LocaleOfRequest 从原始请求读取 locale（供不经过 httpctx 的代码使用）。
func LocaleOfRequest(r *web.Request) string {
	if value := r.Context().Value(localeKey{}); value != nil {
		if locale, ok := value.(string); ok && locale != "" {
			return locale
		}
	}

	return ""
}

// queryOrInput 先读查询串，再读表单/JSON 里的 lang。
func queryOrInput(r *web.Request, key string) string {
	if value := r.URL.Query().Get(key); value != "" {
		return value
	}
	if err := r.ParseInput(); err == nil {
		var body map[string]any
		if err := r.BindInto(&body); err == nil {
			if value, ok := body[key]; ok {
				if text, ok := value.(string); ok {
					return text
				}
			}
		}
	}

	return ""
}

func preferredLanguage(header string) string {
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(strings.Split(part, ";")[0])
		if tag == "" {
			continue
		}
		normalized := strings.ReplaceAll(tag, "-", "_")
		switch {
		case strings.HasPrefix(normalized, "zh_Hans"):
			return "zh_CN"
		case strings.HasPrefix(normalized, "zh_Hant"):
			return "zh_TW"
		case strings.HasPrefix(normalized, "zh"):
			return "zh_CN"
		case strings.HasPrefix(normalized, "en"):
			return "en"
		case strings.HasPrefix(normalized, "es"):
			return "es_ES"
		case strings.HasPrefix(normalized, "ru"):
			return "ru_RU"
		case strings.HasPrefix(normalized, "de"):
			return "de_DE"
		}
	}

	return ""
}
