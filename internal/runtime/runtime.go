// Package runtime 提供与框架无关的运行时辅助（.env 读取、存储根目录）。
//
// 数据库连接不在这里：业务代码统一通过 go.laravel.com/db 的查询构造器 /
// 模型访问，连接由框架按 DATABASE_URL 建立并挂在请求上下文上。
package runtime

import (
	"os"
	"sync"

	"github.com/joho/godotenv"
)

// env 先读进程环境，再回退到项目根目录的 .env。
//
// laravel-go 只把 .env 读进 config.Env，不注入 os 环境，而这里没有 request
// 上下文可用，所以自行读取一份。
func env(key string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return dotenv()[key]
}

var (
	dotenvOnce   sync.Once
	dotenvValues map[string]string
)

func dotenv() map[string]string {
	dotenvOnce.Do(func() {
		dotenvValues = map[string]string{}
		if loaded, err := godotenv.Read(".env"); err == nil {
			dotenvValues = loaded
		}
	})

	return dotenvValues
}

// Env 先读进程环境，再回退到项目根目录的 .env（供没有请求上下文的
// 包使用，例如 mailer 读 MAIL_* 配置）。
func Env(key string) string {
	return env(key)
}

// StorageRoot 返回纹理/上传的存储根目录（NEOSKIN_STORAGE_ROOT，默认 storage）。
func StorageRoot() string {
	if root := env("NEOSKIN_STORAGE_ROOT"); root != "" {
		return root
	}

	return "storage"
}

// Reset 仅测试用：清空 .env 缓存。
func Reset() {
	dotenvOnce = sync.Once{}
	dotenvValues = nil
}
