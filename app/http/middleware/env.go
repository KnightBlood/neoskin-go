package middleware

import (
	"os"
	"strings"
)

// appEnv 读取 APP_ENV，同时兼容 .env 未注入进程环境的情况。
func appEnv() string {
	if value := os.Getenv("APP_ENV"); value != "" {
		return strings.ToLower(value)
	}

	return "production"
}
