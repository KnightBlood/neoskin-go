// Package facades 保留原应用的配置调用形状（`facades.Config()`）。
//
// 缓存已改用框架的 `go.laravel.com/cache`，邮件交给 `internal/mailer`，
// 所以这里只剩「PHP 键名 → 环境变量」的映射。
package facades

import (
	"os"
	"strconv"
	"strings"
)

// Config 返回配置门面。
func Config() *ConfigFacade { return configFacade }

var configFacade = &ConfigFacade{}

// ConfigFacade 读取应用配置。
//
// 键名沿用 Laravel 的点分命名，值与 .env 的对应关系与原 Goravel 配置一致，
// 这样控制器不需要知道配置层已经换掉。
type ConfigFacade struct{}

// GetString 读取字符串配置。
func (c *ConfigFacade) GetString(key string, fallback ...string) string {
	def := ""
	if len(fallback) > 0 {
		def = fallback[0]
	}

	switch key {
	case "app.env":
		return envOr("APP_ENV", "production")
	case "app.debug":
		return envOr("APP_DEBUG", "false")
	case "app.version":
		return envOr("APP_VERSION", "6.0.11_patch")
	case "app.locale":
		return "zh_CN"
	case "app.fallback_locale":
		return "en"
	case "app.update_source":
		return envOr("UPDATE_SOURCE", "https://skin.blessing.dreamcraft.eu.org/update.json")
	case "app.timezone":
		return "Asia/Shanghai"
	case "mail.host":
		return os.Getenv("MAIL_HOST")
	case "mail.from.address":
		return envOr("MAIL_FROM_ADDRESS", "hello@example.com")
	case "session.lifetime":
		return envOr("SESSION_LIFETIME", "120")
	}

	return def
}

// GetInt 读取整数配置。
func (c *ConfigFacade) GetInt(key string, fallback ...int) int {
	def := 0
	if len(fallback) > 0 {
		def = fallback[0]
	}

	value, err := strconv.Atoi(strings.TrimSpace(c.GetString(key)))
	if err != nil {
		return def
	}

	return value
}

// GetBool 读取布尔配置。
func (c *ConfigFacade) GetBool(key string, fallback ...bool) bool {
	def := false
	if len(fallback) > 0 {
		def = fallback[0]
	}

	switch strings.ToLower(strings.TrimSpace(c.GetString(key))) {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off", "":
		return false
	}

	return def
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}
